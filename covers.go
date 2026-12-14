package gamesscreenshotmanager

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var supportedCoverExtensions = []string{".png", ".jpg", ".jpeg", ".webp"}

func isValidCoverExt(ext string) bool {
	lower := strings.ToLower(ext)
	for _, supported := range supportedCoverExtensions {
		if lower == supported {
			return true
		}
	}
	return false
}

func isCoverFilename(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range supportedCoverExtensions {
		if lower == "cover"+ext {
			return true
		}
	}
	return false
}

// FindExistingCover returns the path to an existing cover.(png|jpg|jpeg|webp)
// inside galleryDir, or an empty string if none exists.
func FindExistingCover(galleryDir string) string {
	entries, err := os.ReadDir(galleryDir)
	if err != nil {
		return ""
	}

	byLower := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		byLower[strings.ToLower(entry.Name())] = entry.Name()
	}

	for _, ext := range supportedCoverExtensions {
		if actual, ok := byLower["cover"+ext]; ok {
			return filepath.Join(galleryDir, actual)
		}
	}

	return ""
}

// ReloadCoversReport summarizes a bulk cover scan and HTML refresh across
// every game folder in album_path.
type ReloadCoversReport struct {
	GamesScanned  int
	CoversFound   int
	CoversAdopted int
	CoversCopied  int
	WithoutCover  []string
}

// ReloadAllCovers scans every game directory under config.AlbumPath for cover
// files in <Game>/Galeria/cover.* (also adopting <Game>/cover.* and applying
// configured covers), and regenerates the gallery HTML without re-generating
// media thumbnails.
func ReloadAllCovers(config Config, overwriteFromConfig bool) (*ReloadCoversReport, error) {
	albumRoot := filepath.Clean(expandUser(config.AlbumPath))
	albumInfo, err := os.Stat(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("album_path %q cannot be read: %w", albumRoot, err)
	}
	if !albumInfo.IsDir() {
		return nil, fmt.Errorf("album_path %q is not a directory", albumRoot)
	}

	entries, err := os.ReadDir(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to read album_path %q: %w", albumRoot, err)
	}

	galleryFolder := normalizeName(config.Gallery.FolderName)
	if galleryFolder == "" {
		galleryFolder = "Galeria"
	}
	galleryLower := strings.ToLower(galleryFolder)
	ignored := buildIgnoredFolderSet(config.IgnoredFolders)
	fm := NewFileManager(config)
	log := slog.Default().With("component", "covers")

	report := &ReloadCoversReport{}

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(normalizeName(entry.Name()))
		if lower == galleryLower {
			continue
		}
		if _, skip := ignored[lower]; skip {
			continue
		}

		gameDir := filepath.Join(albumRoot, entry.Name())
		gameGalleryDir := filepath.Join(gameDir, galleryFolder)

		hasMedia, gameIDs := inspectGameFolderForCovers(gameDir, galleryLower)
		if !hasMedia {
			if _, statErr := os.Stat(gameGalleryDir); statErr != nil {
				continue
			}
		}

		report.GamesScanned++

		existing := FindExistingCover(gameGalleryDir)

		// Adopt any cover.* placed directly in <Game>/ into <Game>/Galeria/.
		if rootCover := FindExistingCover(gameDir); rootCover != "" {
			shouldAdopt := existing == "" || overwriteFromConfig
			if !shouldAdopt {
				rootStat, err1 := os.Stat(rootCover)
				galStat, err2 := os.Stat(existing)
				if err1 == nil && err2 == nil && rootStat.ModTime().After(galStat.ModTime()) {
					shouldAdopt = true
				}
			}

			if shouldAdopt {
				dst := filepath.Join(gameGalleryDir, "cover"+strings.ToLower(filepath.Ext(rootCover)))
				if config.DryRun {
					log.Info("adopt cover into gallery folder", slog.String("src", rootCover), slog.String("dst", dst))
				} else {
					if existing != "" && !samePathOrFile(existing, dst) {
						_ = os.Remove(existing)
					}
					if err := fm.moveFile(rootCover, dst); err != nil {
						log.Warn("failed to adopt root cover", slog.String("src", rootCover), slog.String("dst", dst), slog.Any("error", err))
					} else {
						existing = dst
						report.CoversAdopted++
					}
				}
				if config.DryRun {
					existing = dst
					report.CoversAdopted++
				}
			}
		}

		// Apply configured cover sources when missing (or when -overwrite is requested).
		if existing == "" || overwriteFromConfig {
			if src := resolveConfiguredCoverSource(&config, entry.Name(), gameIDs); src != "" {
				dst := filepath.Join(gameGalleryDir, "cover"+strings.ToLower(filepath.Ext(src)))
				if config.DryRun {
					log.Info("copy configured cover", slog.String("game", entry.Name()), slog.String("src", src), slog.String("dst", dst))
					existing = dst
					report.CoversCopied++
				} else {
					if existing != "" && !samePathOrFile(existing, dst) {
						_ = os.Remove(existing)
					}
					if err := fm.copyFileAtomic(src, dst); err != nil {
						log.Warn("failed to copy configured cover", slog.String("game", entry.Name()), slog.String("src", src), slog.Any("error", err))
					} else {
						existing = dst
						report.CoversCopied++
					}
				}
			}
		}

		if existing != "" {
			report.CoversFound++
		} else {
			report.WithoutCover = append(report.WithoutCover, normalizeName(entry.Name()))
		}
	}

	sort.Strings(report.WithoutCover)

	builder, err := NewGalleryBuilder(config)
	if err != nil {
		return report, fmt.Errorf("failed to create gallery builder: %w", err)
	}
	builder.SkipThumbnails = true

	if _, err := builder.Build(); err != nil {
		return report, fmt.Errorf("failed to rebuild gallery HTML: %w", err)
	}

	return report, nil
}

func inspectGameFolderForCovers(gameDir, galleryLower string) (bool, []string) {
	hasMedia := false
	idSet := make(map[string]struct{})
	var gameIDs []string

	_ = filepath.WalkDir(gameDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != gameDir && (strings.HasPrefix(d.Name(), ".") || strings.ToLower(normalizeName(d.Name())) == galleryLower) {
				return filepath.SkipDir
			}
			return nil
		}

		node := GalleryNode{Title: d.Name()}
		if node.Kind() == GalleryNodeKindImage || node.Kind() == GalleryNodeKindVideo {
			if !isCoverFilename(d.Name()) && !strings.HasSuffix(strings.ToLower(d.Name()), ".thumb.jpg") {
				hasMedia = true
			}
		}

		if capture, ok := ParseSwitchCapture(d.Name()); ok {
			if _, seen := idSet[capture.GameID]; !seen {
				idSet[capture.GameID] = struct{}{}
				gameIDs = append(gameIDs, capture.GameID)
			}
		}
		return nil
	})

	return hasMedia, gameIDs
}

// SetGameCover copies coverSourcePath to <albumRoot>/<Game>/<GalleryFolder>/cover.<ext>.
// When overwrite is false and a cover already exists, it returns skipped=true
// without modifying the existing cover.
func SetGameCover(config Config, gameQuery, coverSourcePath string, overwrite bool) (destPath string, skipped bool, err error) {
	query := strings.TrimSpace(gameQuery)
	if query == "" {
		return "", false, fmt.Errorf("game name or ID cannot be empty")
	}

	srcPath := filepath.Clean(expandUser(coverSourcePath))
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return "", false, fmt.Errorf("cover file %q cannot be read: %w", srcPath, err)
	}
	if !srcInfo.Mode().IsRegular() {
		return "", false, fmt.Errorf("cover path %q is not a regular file", srcPath)
	}

	ext := strings.ToLower(filepath.Ext(srcPath))
	if !isValidCoverExt(ext) {
		return "", false, fmt.Errorf("unsupported cover extension %q (supported: .png, .jpg, .jpeg, .webp)", ext)
	}

	albumRoot := filepath.Clean(expandUser(config.AlbumPath))
	albumInfo, err := os.Stat(albumRoot)
	if err != nil || !albumInfo.IsDir() {
		return "", false, fmt.Errorf("album_path %q is not a readable directory", albumRoot)
	}

	gameDir, err := resolveExistingGameDir(albumRoot, &config, query)
	if err != nil {
		return "", false, err
	}

	galleryDir := filepath.Join(gameDir, normalizeName(config.Gallery.FolderName))
	if existing := FindExistingCover(galleryDir); existing != "" {
		if !overwrite {
			return existing, true, nil
		}
		if !config.DryRun {
			if err := os.Remove(existing); err != nil {
				return "", false, fmt.Errorf("failed to remove existing cover %q: %w", existing, err)
			}
		}
	}

	destPath = filepath.Join(galleryDir, "cover"+ext)
	if config.DryRun {
		return destPath, false, nil
	}

	fm := NewFileManager(config)
	if err := fm.copyFileAtomic(srcPath, destPath); err != nil {
		return "", false, fmt.Errorf("failed to copy cover to %q: %w", destPath, err)
	}

	return destPath, false, nil
}

func resolveExistingGameDir(albumRoot string, config *Config, query string) (string, error) {
	entries, err := os.ReadDir(albumRoot)
	if err != nil {
		return "", fmt.Errorf("failed to read album_path %q: %w", albumRoot, err)
	}

	candidates := []string{
		normalizeName(query),
		SanitizeFolderName(query),
	}

	if id, ok := NormalizeGameID(query); ok {
		ignored := buildIgnoredFolderSet(config.IgnoredFolders)
		if learned, learnErr := learnExistingGameFolders(albumRoot, config, ignored); learnErr == nil {
			if folder, found := learned[id]; found {
				candidates = append(candidates, folder)
			}
		}
		if catalog, catErr := LoadGameIDCatalog(config); catErr == nil {
			if title, found := catalog.LookupOverride(id); found {
				candidates = append(candidates, SanitizeFolderName(title), title)
			}
			if title, found := catalog.LookupDatabase(id); found {
				candidates = append(candidates, SanitizeFolderName(title), title)
			}
		}
	}

	galleryLower := strings.ToLower(normalizeName(config.Gallery.FolderName))
	for _, candidate := range candidates {
		cNorm := strings.ToLower(normalizeName(candidate))
		if cNorm == "" || cNorm == galleryLower {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			if strings.ToLower(normalizeName(entry.Name())) == cNorm {
				return filepath.Join(albumRoot, entry.Name()), nil
			}
		}
	}

	return "", fmt.Errorf("no game folder matching %q was found in %q", query, albumRoot)
}

// resolveConfiguredCoverSource finds the first matching cover image file from
// gallery.covers, gallery.covers_path, or gallery.default_cover.
func resolveConfiguredCoverSource(config *Config, gameTitle string, gameIDs []string) string {
	// 1. Explicit [gallery.covers] entries (by game title or GameID).
	if len(config.Gallery.Covers) > 0 {
		normalizedCovers := make(map[string]string, len(config.Gallery.Covers))
		for k, v := range config.Gallery.Covers {
			normalizedCovers[strings.ToLower(normalizeName(strings.TrimSpace(k)))] = v
			if id, ok := NormalizeGameID(k); ok {
				normalizedCovers[strings.ToLower(id)] = v
			}
		}

		keys := []string{strings.ToLower(normalizeName(gameTitle))}
		for _, id := range gameIDs {
			keys = append(keys, strings.ToLower(id))
		}

		for _, key := range keys {
			if rawPath, ok := normalizedCovers[key]; ok && strings.TrimSpace(rawPath) != "" {
				candidate := expandUser(rawPath)
				if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && isValidCoverExt(filepath.Ext(candidate)) {
					return candidate
				}
			}
		}
	}

	// 2. Directory [gallery.covers_path] with <GameTitle>.<ext> or <GameID>.<ext>.
	if strings.TrimSpace(config.Gallery.CoversPath) != "" {
		coversDir := expandUser(config.Gallery.CoversPath)
		stems := []string{normalizeName(gameTitle)}
		stems = append(stems, gameIDs...)
		if entries, err := os.ReadDir(coversDir); err == nil {
			byLower := make(map[string]string, len(entries))
			for _, e := range entries {
				if !e.IsDir() {
					byLower[strings.ToLower(e.Name())] = e.Name()
				}
			}
			for _, stem := range stems {
				lowerStem := strings.ToLower(stem)
				for _, ext := range supportedCoverExtensions {
					if actual, ok := byLower[lowerStem+ext]; ok {
						return filepath.Join(coversDir, actual)
					}
				}
			}
		}
	}

	// 3. Global [gallery.default_cover].
	if strings.TrimSpace(config.Gallery.DefaultCover) != "" {
		candidate := expandUser(config.Gallery.DefaultCover)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && isValidCoverExt(filepath.Ext(candidate)) {
			return candidate
		}
	}

	return ""
}
