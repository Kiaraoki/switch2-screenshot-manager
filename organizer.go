package gamesscreenshotmanager

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// OrganizeReport summarizes what an inspection or organization run found or changed.
type OrganizeReport struct {
	GamesCount        int
	TotalCaptures     int
	MovedCaptures     int
	AlreadyOrganized  int
	DuplicatesRemoved int
	SidecarsMigrated  int
	UnknownIDs        map[string]int
	LearnedFolders    map[string]string
}

type captureTask struct {
	srcPath string
	capture SwitchCapture
}

type legacyFileKind int

const (
	legacySidecar legacyFileKind = iota
	legacyCover
	legacyIndexHTML
)

type legacyTask struct {
	srcPath   string
	topFolder string
	kind      legacyFileKind
}

// InspectAlbum scans config.AlbumPath read-only and returns what OrganizeAlbum
// would do, without modifying any file or directory.
func InspectAlbum(config *Config) (*OrganizeReport, error) {
	return runAlbumOrganizer(config, true)
}

// OrganizeAlbum organizes Nintendo Switch / Switch 2 captures in-place inside
// config.AlbumPath into <Game>/Fotos and <Game>/Videos, keeping original names
// and migrating any legacy gallery artifacts into <Game>/<GalleryFolderName>.
func OrganizeAlbum(config *Config) (*OrganizeReport, error) {
	return runAlbumOrganizer(config, false)
}

func runAlbumOrganizer(config *Config, inspectOnly bool) (*OrganizeReport, error) {
	if config == nil {
		return nil, fmt.Errorf("config is nil")
	}

	albumRoot := filepath.Clean(expandUser(config.AlbumPath))
	info, err := os.Stat(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("album_path %q cannot be read: %w", albumRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("album_path %q is not a directory", albumRoot)
	}

	catalog, err := LoadGameIDCatalog(config)
	if err != nil {
		return nil, err
	}

	log := slog.Default().With("component", "organizer")
	ignored := buildIgnoredFolderSet(config.IgnoredFolders)

	learned, err := learnExistingGameFolders(albumRoot, config, ignored)
	if err != nil {
		return nil, err
	}

	captures, legacyFiles, err := collectAlbumTasks(albumRoot, config, ignored)
	if err != nil {
		return nil, err
	}

	report := &OrganizeReport{
		TotalCaptures:  len(captures),
		UnknownIDs:     make(map[string]int),
		LearnedFolders: learned,
	}

	fm := NewFileManager(*config)
	gamesSeen := make(map[string]struct{})
	handledSidecars := make(map[string]struct{})
	movedFromTo := make(map[string]map[string]int)
	galleryFolder := normalizeName(config.Gallery.FolderName)

	for _, task := range captures {
		targetFolder, known := resolveGameFolderName(task.capture.GameID, config, catalog, learned)
		if !known {
			report.UnknownIDs[task.capture.GameID]++
		}
		gamesSeen[targetFolder] = struct{}{}

		srcTopFolder := ""
		if rel, relErr := filepath.Rel(albumRoot, task.srcPath); relErr == nil {
			if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) > 1 {
				srcTopFolder = parts[0]
			}
		}

		gameDir := filepath.Join(albumRoot, targetFolder)
		if !inspectOnly {
			gameDir = fm.adoptExistingDir(albumRoot, gameDir)
		}

		mediaDir := filepath.Join(gameDir, task.capture.MediaSubfolder())
		if !inspectOnly {
			mediaDir = fm.adoptExistingDir(albumRoot, mediaDir)
		}

		destName := normalizeName(task.capture.OriginalName)
		destPath := filepath.Join(mediaDir, destName)
		gameGalleryDir := filepath.Join(gameDir, galleryFolder)

		// Migrate adjacent legacy sidecars (.thumb.jpg / .metadata.json) and any
		// existing gallery sidecars from the source game folder.
		for _, suffix := range []string{".thumb.jpg", ".metadata.json"} {
			candidates := []string{task.srcPath + suffix}
			if srcTopFolder != "" {
				candidates = append(candidates, filepath.Join(albumRoot, srcTopFolder, galleryFolder, filepath.Base(task.srcPath)+suffix))
			}

			sidecarDst := filepath.Join(gameGalleryDir, destName+suffix)
			for _, sidecarSrc := range candidates {
				if _, statErr := os.Stat(sidecarSrc); statErr != nil {
					continue
				}
				if _, seen := handledSidecars[filepath.Clean(sidecarSrc)]; seen {
					continue
				}
				handledSidecars[filepath.Clean(sidecarSrc)] = struct{}{}
				if samePathOrFile(sidecarSrc, sidecarDst) {
					continue
				}

				report.SidecarsMigrated++
				if !inspectOnly {
					if err := migrateOrDiscardFile(fm, sidecarSrc, sidecarDst, config.DryRun, log); err != nil {
						log.Warn("failed to migrate sidecar", slog.String("src", sidecarSrc), slog.String("dst", sidecarDst), slog.Any("error", err))
					}
				}
			}
		}

		if samePathOrFile(task.srcPath, destPath) {
			report.AlreadyOrganized++
			continue
		}

		if srcTopFolder != "" && !strings.EqualFold(normalizeName(srcTopFolder), targetFolder) {
			if movedFromTo[srcTopFolder] == nil {
				movedFromTo[srcTopFolder] = make(map[string]int)
			}
			movedFromTo[srcTopFolder][filepath.Base(gameDir)]++
		}

		if fm.FileExists(destPath) {
			equal, cmpErr := filesEqualSHA1(task.srcPath, destPath)
			if cmpErr == nil && equal {
				report.DuplicatesRemoved++
				if !inspectOnly {
					if config.DryRun {
						log.Info("remove duplicate capture", slog.String("src", task.srcPath), slog.String("existing", destPath))
					} else if err := os.Remove(task.srcPath); err != nil {
						return report, fmt.Errorf("failed to remove duplicate %s: %w", task.srcPath, err)
					}
				}
				continue
			}

			hashedName, hashErr := hashedCaptureName(task.srcPath, destName)
			if hashErr != nil {
				return report, hashErr
			}
			destPath = filepath.Join(mediaDir, hashedName)
			if fm.FileExists(destPath) {
				if eq2, err2 := filesEqualSHA1(task.srcPath, destPath); err2 == nil && eq2 {
					report.DuplicatesRemoved++
					if !inspectOnly && !config.DryRun {
						_ = os.Remove(task.srcPath)
					}
					continue
				}
			}
		}

		report.MovedCaptures++
		if !inspectOnly {
			if config.DryRun {
				log.Info("move capture", slog.String("src", task.srcPath), slog.String("dst", destPath))
			} else {
				if err := fm.moveFile(task.srcPath, destPath); err != nil {
					return report, fmt.Errorf("failed to move %s -> %s: %w", task.srcPath, destPath, err)
				}
			}
		}
	}

	report.GamesCount = len(gamesSeen)

	if !inspectOnly {
		for _, legacy := range legacyFiles {
			if _, already := handledSidecars[filepath.Clean(legacy.srcPath)]; already {
				continue
			}

			switch legacy.kind {
			case legacyIndexHTML:
				if config.DryRun {
					log.Info("remove stale index.html", slog.String("path", legacy.srcPath))
				} else if err := os.Remove(legacy.srcPath); err != nil && !os.IsNotExist(err) {
					log.Warn("failed to remove stale index.html", slog.String("path", legacy.srcPath), slog.Any("error", err))
				}
			case legacyCover:
				reserved, _ := isReservedTopFolder(legacy.topFolder, config, ignored)
				if legacy.topFolder == "" || reserved {
					continue
				}
				gameGalleryDir := filepath.Join(albumRoot, legacy.topFolder, galleryFolder)
				if FindExistingCover(gameGalleryDir) != "" {
					continue
				}
				dst := filepath.Join(gameGalleryDir, strings.ToLower(filepath.Base(legacy.srcPath)))
				report.SidecarsMigrated++
				if err := migrateOrDiscardFile(fm, legacy.srcPath, dst, config.DryRun, log); err != nil {
					log.Warn("failed to migrate cover", slog.String("src", legacy.srcPath), slog.String("dst", dst), slog.Any("error", err))
				}
			case legacySidecar:
				reserved, _ := isReservedTopFolder(legacy.topFolder, config, ignored)
				if legacy.topFolder == "" || reserved {
					continue
				}
				dst := filepath.Join(albumRoot, legacy.topFolder, galleryFolder, normalizeName(filepath.Base(legacy.srcPath)))
				report.SidecarsMigrated++
				if err := migrateOrDiscardFile(fm, legacy.srcPath, dst, config.DryRun, log); err != nil {
					log.Warn("failed to migrate orphan sidecar", slog.String("src", legacy.srcPath), slog.String("dst", dst), slog.Any("error", err))
				}
			}
		}

		cleanupEmptiedSourceGalleries(albumRoot, galleryFolder, movedFromTo, config, ignored, fm, log)

		if !config.DryRun {
			pruneEmptyDirs(albumRoot, log)
		}
	}

	return report, nil
}

func cleanupEmptiedSourceGalleries(
	albumRoot, galleryFolder string,
	movedFromTo map[string]map[string]int,
	config *Config,
	ignored map[string]struct{},
	fm *FileManager,
	log *slog.Logger,
) {
	galleryLower := strings.ToLower(normalizeName(galleryFolder))

	for oldTopFolder, targets := range movedFromTo {
		reserved, _ := isReservedTopFolder(oldTopFolder, config, ignored)
		if reserved {
			continue
		}

		oldGameDir := filepath.Join(albumRoot, oldTopFolder)
		hasMedia, _ := inspectGameFolderForCovers(oldGameDir, galleryLower)
		if hasMedia {
			continue
		}

		oldGalleryDir := filepath.Join(oldGameDir, galleryFolder)
		if _, err := os.Stat(oldGalleryDir); err != nil {
			continue
		}

		// Pick primary destination folder for migrating cover.*.
		bestTarget := ""
		bestCount := 0
		for target, count := range targets {
			if count > bestCount {
				bestTarget = target
				bestCount = count
			}
		}

		if bestTarget != "" {
			if oldCover := FindExistingCover(oldGalleryDir); oldCover != "" {
				newGalleryDir := filepath.Join(albumRoot, bestTarget, galleryFolder)
				if FindExistingCover(newGalleryDir) == "" {
					dstCover := filepath.Join(newGalleryDir, filepath.Base(oldCover))
					if err := migrateOrDiscardFile(fm, oldCover, dstCover, config.DryRun, log); err != nil {
						log.Warn("failed to migrate cover from emptied folder", slog.String("src", oldCover), slog.String("dst", dstCover), slog.Any("error", err))
					}
				}
			}
		}

		entries, err := os.ReadDir(oldGalleryDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if lower == "index.html" || strings.HasSuffix(lower, ".thumb.jpg") || strings.HasSuffix(lower, ".metadata.json") {
				p := filepath.Join(oldGalleryDir, entry.Name())
				if config.DryRun {
					log.Info("remove stale gallery artifact", slog.String("path", p))
				} else if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
					log.Warn("failed to remove stale gallery artifact", slog.String("path", p), slog.Any("error", err))
				}
			}
		}
	}
}

func migrateOrDiscardFile(fm *FileManager, src, dst string, dryRun bool, log *slog.Logger) error {
	if fm.FileExists(dst) {
		if dryRun {
			log.Info("remove duplicate legacy file", slog.String("src", src), slog.String("existing", dst))
			return nil
		}
		return os.Remove(src)
	}

	if dryRun {
		log.Info("migrate legacy file", slog.String("src", src), slog.String("dst", dst))
		return nil
	}

	return fm.moveFile(src, dst)
}

func hashedCaptureName(srcPath, baseName string) (string, error) {
	digest, err := sha1File(srcPath)
	if err != nil {
		return "", err
	}

	sum := hex.EncodeToString(digest)[:8]
	ext := filepath.Ext(baseName)
	stem := strings.TrimSuffix(baseName, ext)
	return fmt.Sprintf("%s_%s%s", stem, sum, ext), nil
}

func samePathOrFile(a, b string) bool {
	cleanA := filepath.Clean(a)
	cleanB := filepath.Clean(b)
	if cleanA == cleanB {
		return true
	}

	// On case-insensitive filesystems (Windows/macOS), avoid treating a file
	// as a duplicate of itself when only casing differs.
	infoA, errA := os.Stat(cleanA)
	infoB, errB := os.Stat(cleanB)
	if errA == nil && errB == nil && os.SameFile(infoA, infoB) {
		return filepath.Base(cleanA) == filepath.Base(cleanB)
	}

	return false
}

func buildIgnoredFolderSet(ignored []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ignored))
	for _, name := range ignored {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			set[strings.ToLower(normalizeName(trimmed))] = struct{}{}
		}
	}
	return set
}

func isYearFolder(name string) bool {
	if len(name) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if !isASCIIDigit(name[i]) {
			return false
		}
	}
	return true
}

func isReservedTopFolder(name string, config *Config, ignored map[string]struct{}) (reserved bool, skipEntirely bool) {
	nfc := normalizeName(name)
	lower := strings.ToLower(nfc)

	if strings.HasPrefix(name, ".") {
		return true, true
	}
	if _, skip := ignored[lower]; skip {
		return true, true
	}
	if strings.EqualFold(nfc, normalizeName(config.Gallery.FolderName)) {
		return true, true
	}
	if strings.EqualFold(nfc, normalizeName(config.UnclassifiedFolder)) {
		return true, false
	}
	if isYearFolder(name) {
		return true, false
	}
	if strings.EqualFold(nfc, "Album") || strings.EqualFold(nfc, "Nintendo") {
		return true, false
	}
	if _, isRawID := NormalizeGameID(name); isRawID {
		return true, false
	}

	return false, false
}

// learnExistingGameFolders inspects existing user-named folders in albumRoot
// and associates each GameID found inside them with that folder name.
func learnExistingGameFolders(albumRoot string, config *Config, ignored map[string]struct{}) (map[string]string, error) {
	entries, err := os.ReadDir(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to read album_path %q: %w", albumRoot, err)
	}

	counts := make(map[string]map[string]int)
	galleryLower := strings.ToLower(normalizeName(config.Gallery.FolderName))

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		reserved, _ := isReservedTopFolder(entry.Name(), config, ignored)
		if reserved {
			continue
		}

		folderName := normalizeName(entry.Name())
		folderPath := filepath.Join(albumRoot, entry.Name())

		err := filepath.WalkDir(folderPath, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if strings.ToLower(normalizeName(d.Name())) == galleryLower || isYearFolder(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}

			capture, ok := ParseSwitchCapture(d.Name())
			if !ok {
				return nil
			}

			if counts[capture.GameID] == nil {
				counts[capture.GameID] = make(map[string]int)
			}
			counts[capture.GameID][folderName]++
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to scan game folder %q: %w", folderPath, err)
		}
	}

	learned := make(map[string]string, len(counts))
	for gameID, byFolder := range counts {
		bestFolder := ""
		bestCount := 0
		for folder, count := range byFolder {
			if count > bestCount || (count == bestCount && (bestFolder == "" || folder < bestFolder)) {
				bestFolder = folder
				bestCount = count
			}
		}
		if bestFolder != "" {
			learned[gameID] = bestFolder
		}
	}

	return learned, nil
}

func resolveGameFolderName(gameID string, config *Config, catalog *GameIDCatalog, learned map[string]string) (string, bool) {
	if title, ok := catalog.LookupOverride(gameID); ok {
		if clean := SanitizeFolderName(title); clean != "" {
			return clean, true
		}
	}

	if folder, ok := learned[gameID]; ok {
		if clean := SanitizeFolderName(folder); clean != "" {
			return clean, true
		}
	}

	if title, ok := catalog.LookupDatabase(gameID); ok {
		if clean := SanitizeFolderName(title); clean != "" {
			return clean, true
		}
	}

	unclassified := SanitizeFolderName(config.UnclassifiedFolder)
	if unclassified == "" {
		unclassified = "No Clasificado"
	}
	return unclassified, false
}

func collectAlbumTasks(albumRoot string, config *Config, ignored map[string]struct{}) ([]captureTask, []legacyTask, error) {
	var captures []captureTask
	var legacy []legacyTask

	galleryLower := strings.ToLower(normalizeName(config.Gallery.FolderName))

	err := filepath.WalkDir(albumRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == albumRoot {
			return nil
		}

		rel, err := filepath.Rel(albumRoot, path)
		if err != nil {
			return err
		}

		parts := strings.Split(filepath.ToSlash(rel), "/")
		topFolder := parts[0]

		if d.IsDir() {
			if len(parts) == 1 {
				if _, skip := isReservedTopFolder(d.Name(), config, ignored); skip {
					return filepath.SkipDir
				}
			}
			if strings.ToLower(normalizeName(d.Name())) == galleryLower {
				return filepath.SkipDir
			}
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}

		name := d.Name()
		lower := strings.ToLower(name)

		if capture, ok := ParseSwitchCapture(name); ok {
			captures = append(captures, captureTask{srcPath: path, capture: capture})
			return nil
		}

		switch {
		case strings.HasSuffix(lower, ".thumb.jpg"), strings.HasSuffix(lower, ".metadata.json"):
			legacy = append(legacy, legacyTask{srcPath: path, topFolder: topFolder, kind: legacySidecar})
		case lower == "index.html":
			legacy = append(legacy, legacyTask{srcPath: path, topFolder: topFolder, kind: legacyIndexHTML})
		case len(parts) == 2 && isCoverFilename(lower):
			legacy = append(legacy, legacyTask{srcPath: path, topFolder: topFolder, kind: legacyCover})
		}

		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to walk album_path %q: %w", albumRoot, err)
	}

	sort.Slice(captures, func(i, j int) bool {
		return captures[i].srcPath < captures[j].srcPath
	})

	return captures, legacy, nil
}

func pruneEmptyDirs(albumRoot string, log *slog.Logger) {
	var dirs []string

	_ = filepath.WalkDir(albumRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == albumRoot {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})

	// Sort deepest paths first so nested empty trees (YYYY/MM/DD) collapse cleanly.
	sort.Slice(dirs, func(i, j int) bool {
		di := strings.Count(filepath.ToSlash(dirs[i]), "/")
		dj := strings.Count(filepath.ToSlash(dirs[j]), "/")
		if di != dj {
			return di > dj
		}
		return dirs[i] > dirs[j]
	})

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			continue
		}
		if err := os.Remove(dir); err == nil {
			log.Debug("removed empty directory", slog.String("path", dir))
		}
	}
}
