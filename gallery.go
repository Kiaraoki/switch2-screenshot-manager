package gamesscreenshotmanager

import (
	"bytes"
	"fmt"
	"html/template"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fmartingr/games-screenshot-manager/templates"
	"golang.org/x/image/draw"
)

// GalleryStats tracks incremental work done during a gallery build or update.
type GalleryStats struct {
	GamesTotal            int
	ThumbnailsGenerated   int
	ThumbnailsCached      int
	OrphanSidecarsRemoved int
	EmptyGalleriesCleaned int
	PagesUpdated          int
	PagesUnchanged        int
}

type GalleryBuilder struct {
	Config         Config
	Root           *GalleryNode
	IgnoreNames    []string
	SkipThumbnails bool
	Stats          GalleryStats
	templates      *template.Template
	log            *slog.Logger
	fileManager    *FileManager
}

func NewGalleryBuilder(config Config) (*GalleryBuilder, error) {
	var templateFS fs.FS

	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get user config directory: %w", err)
	}
	configPath := filepath.Join(userConfigDir, "games-screenshot-manager", "templates")

	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		root, err := os.OpenRoot(configPath)
		if err != nil {
			return nil, fmt.Errorf("failed to open templates directory: %w", err)
		}

		templateFS = root.FS()
	} else {
		templateFS = templates.Templates
	}

	parsed, err := template.ParseFS(templateFS, "*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to parse templates: %w", err)
	}

	return &GalleryBuilder{
		Config:    config,
		templates: parsed,
		IgnoreNames: []string{
			"cover.*",
			".DS_Store",
			"index.html",
			"*.thumb.jpg",
			"*.metadata.json",
		},
		fileManager: NewFileManager(config),
		log:         slog.Default().With("component", "gallery"),
	}, nil
}

// Build scans Config.AlbumPath, generates thumbnails, metadata caches, optional
// covers, and HTML gallery pages exclusively inside <Album>/<Galeria> and
// <Album>/<Game>/<Galeria>, leaving Fotos and Videos clean.
func (b *GalleryBuilder) Build() (*GalleryNode, error) {
	albumRoot := filepath.Clean(expandUser(b.Config.AlbumPath))
	b.log.Info("building gallery", slog.String("album_path", albumRoot), slog.String("gallery_folder", b.Config.Gallery.FolderName))

	info, err := os.Stat(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("album_path %q cannot be read: %w", albumRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("album_path %q is not a directory", albumRoot)
	}

	galleryFolder := normalizeName(b.Config.Gallery.FolderName)
	if galleryFolder == "" {
		galleryFolder = "Galeria"
	}

	b.Stats = GalleryStats{}
	b.Root = &GalleryNode{
		Title:   b.Config.Gallery.SiteTitle,
		Path:    albumRoot,
		HTMLDir: filepath.Join(albumRoot, galleryFolder),
	}

	topEntries, err := b.normalizeFolder(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to read album_path %q: %w", albumRoot, err)
	}

	ignored := buildIgnoredFolderSet(b.Config.IgnoredFolders)
	galleryLower := strings.ToLower(galleryFolder)
	unclassifiedLower := strings.ToLower(normalizeName(b.Config.UnclassifiedFolder))

	var gameEntries []folderEntry
	for _, entry := range topEntries {
		if !entry.dirEntry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.name, ".") {
			continue
		}
		lower := strings.ToLower(entry.name)
		if lower == galleryLower {
			continue
		}
		if _, skip := ignored[lower]; skip {
			continue
		}
		gameEntries = append(gameEntries, entry)
	}

	// Sort games alphabetically (case-insensitive), placing UnclassifiedFolder last.
	sort.Slice(gameEntries, func(i, j int) bool {
		li := strings.ToLower(gameEntries[i].name)
		lj := strings.ToLower(gameEntries[j].name)
		ui := li == unclassifiedLower
		uj := lj == unclassifiedLower
		if ui != uj {
			return !ui
		}
		return li < lj
	})

	for _, entry := range gameEntries {
		gameDir := filepath.Join(albumRoot, entry.name)
		gameGalleryDir := filepath.Join(gameDir, galleryFolder)

		gameNode := &GalleryNode{
			Title:   entry.name,
			Path:    gameDir,
			HTMLDir: gameGalleryDir,
			Parent:  b.Root,
		}

		gameIDs := b.collectGameMedia(gameNode, gameDir, gameGalleryDir, galleryLower)
		if len(gameNode.Files) == 0 {
			b.cleanEmptyGameGallery(gameDir, gameGalleryDir)
			continue
		}

		b.Stats.GamesTotal++

		// Sort newest first by filename (YYYYMMDDHHMMSSII-...).
		sort.Slice(gameNode.Files, func(i, j int) bool {
			return gameNode.Files[i].Title > gameNode.Files[j].Title
		})

		b.pruneOrphanSidecars(gameGalleryDir, gameNode.Files)

		if !b.Config.DryRun {
			if err := os.MkdirAll(gameGalleryDir, 0o755); err != nil {
				b.log.Error("failed to create gallery directory", slog.String("path", gameGalleryDir), slog.Any("error", err))
			} else if !b.SkipThumbnails {
				b.ensureThumbnails(gameNode.Files)
			} else {
				for _, node := range gameNode.Files {
					if node.HasThumb() {
						b.Stats.ThumbnailsCached++
					}
				}
			}
		} else {
			for _, node := range gameNode.Files {
				if node.HasThumb() {
					b.Stats.ThumbnailsCached++
				}
			}
		}

		coverPath := b.ensureGameCover(gameGalleryDir, entry.name, gameIDs, gameNode.Files)
		if coverPath != "" {
			gameNode.CoverDiskPath = coverPath
		} else {
			gameNode.CoverDiskPath = b.fallbackPreviewThumb(gameNode.Files)
		}

		b.Root.AddFolder(gameNode)
	}

	b.buildSite(b.Root)

	return b.Root, nil
}

func (b *GalleryBuilder) collectGameMedia(gameNode *GalleryNode, gameDir, gameGalleryDir, galleryLower string) []string {
	subdirs := []string{gameDir}

	topItems, err := b.normalizeFolder(gameDir)
	if err != nil {
		b.log.Error("failed to read game directory", slog.String("path", gameDir), slog.Any("error", err))
		return nil
	}

	for _, item := range topItems {
		if !item.dirEntry.IsDir() {
			continue
		}
		if strings.HasPrefix(item.name, ".") || strings.ToLower(item.name) == galleryLower {
			continue
		}
		subdirs = append(subdirs, filepath.Join(gameDir, item.name))
	}

	idSet := make(map[string]struct{})
	var gameIDs []string

	for _, dir := range subdirs {
		var items []folderEntry
		if dir == gameDir {
			items = topItems
		} else {
			var readErr error
			items, readErr = b.normalizeFolder(dir)
			if readErr != nil {
				b.log.Error("failed to read media subdirectory", slog.String("path", dir), slog.Any("error", readErr))
				continue
			}
		}

		for _, item := range items {
			if item.dirEntry.IsDir() {
				continue
			}
			if b.isIgnoredFile(item.name) {
				continue
			}

			mediaPath := filepath.Join(dir, item.name)
			node := &GalleryNode{
				Title:         item.name,
				Path:          mediaPath,
				ThumbDiskPath: filepath.Join(gameGalleryDir, item.name+".thumb.jpg"),
				MetaDiskPath:  filepath.Join(gameGalleryDir, item.name+".metadata.json"),
				Parent:        gameNode,
			}
			if fileInfo, infoErr := item.dirEntry.Info(); infoErr == nil {
				node.ModTime = fileInfo.ModTime()
			}

			if node.Kind() == GalleryNodeKindFolder {
				continue
			}

			if capture, ok := ParseSwitchCapture(item.name); ok {
				if _, seen := idSet[capture.GameID]; !seen {
					idSet[capture.GameID] = struct{}{}
					gameIDs = append(gameIDs, capture.GameID)
				}
			}

			gameNode.AddFile(node)
		}
	}

	return gameIDs
}

func (b *GalleryBuilder) isIgnoredFile(name string) bool {
	lower := strings.ToLower(name)
	for _, pattern := range b.IgnoreNames {
		if matches, err := filepath.Match(pattern, lower); err == nil && matches {
			return true
		}
	}
	return false
}

func (b *GalleryBuilder) pruneOrphanSidecars(gameGalleryDir string, files []*GalleryNode) {
	entries, err := os.ReadDir(gameGalleryDir)
	if err != nil {
		return
	}

	active := make(map[string]struct{}, len(files))
	for _, f := range files {
		active[strings.ToLower(f.Title)] = struct{}{}
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)

		var base string
		switch {
		case strings.HasSuffix(lower, ".thumb.jpg"):
			base = name[:len(name)-len(".thumb.jpg")]
		case strings.HasSuffix(lower, ".metadata.json"):
			base = name[:len(name)-len(".metadata.json")]
		default:
			continue
		}

		if _, keep := active[strings.ToLower(base)]; keep {
			continue
		}

		orphanPath := filepath.Join(gameGalleryDir, name)
		b.Stats.OrphanSidecarsRemoved++
		if b.Config.DryRun {
			b.log.Info("remove orphan sidecar", slog.String("path", orphanPath))
			continue
		}
		if err := os.Remove(orphanPath); err != nil && !os.IsNotExist(err) {
			b.log.Warn("failed to remove orphan sidecar", slog.String("path", orphanPath), slog.Any("error", err))
		}
	}
}

func (b *GalleryBuilder) cleanEmptyGameGallery(gameDir, gameGalleryDir string) {
	entries, err := os.ReadDir(gameGalleryDir)
	if err != nil {
		return
	}

	b.Stats.EmptyGalleriesCleaned++
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if lower != "index.html" && !strings.HasSuffix(lower, ".thumb.jpg") && !strings.HasSuffix(lower, ".metadata.json") {
			continue
		}
		p := filepath.Join(gameGalleryDir, entry.Name())
		if b.Config.DryRun {
			b.log.Info("remove empty game gallery artifact", slog.String("path", p))
		} else if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			b.log.Warn("failed to remove empty game gallery artifact", slog.String("path", p), slog.Any("error", err))
		}
	}

	if b.Config.DryRun {
		return
	}

	for _, sub := range []string{gameGalleryDir, filepath.Join(gameDir, PhotosFolderName), filepath.Join(gameDir, VideosFolderName), gameDir} {
		if items, err := os.ReadDir(sub); err == nil && len(items) == 0 {
			_ = os.Remove(sub)
		}
	}
}

func (b *GalleryBuilder) ensureThumbnails(files []*GalleryNode) {
	for _, node := range files {
		if node.HasThumb() {
			b.Stats.ThumbnailsCached++
			continue
		}

		switch node.Kind() {
		case GalleryNodeKindImage:
			if err := b.generateThumbnail(node.Path, node.ThumbDiskPath); err != nil {
				b.log.Error("failed to generate thumbnail", slog.String("path", node.Path), slog.Any("error", err))
			} else {
				b.Stats.ThumbnailsGenerated++
			}
		case GalleryNodeKindVideo:
			cmd := exec.Command("ffmpeg", "-y", "-i", node.Path, "-vf", `select=eq(n\,0)`, "-q:v", "3", "-update", "1", "-frames:v", "1", node.ThumbDiskPath)
			output, err := cmd.CombinedOutput()
			if err != nil {
				b.log.Error("failed to generate video thumbnail", slog.String("path", node.Path), slog.Any("error", err), slog.String("output", string(output)))
			} else {
				b.Stats.ThumbnailsGenerated++
			}
		}
	}
}

func (b *GalleryBuilder) ensureGameCover(gameGalleryDir, gameTitle string, gameIDs []string, mediaFiles []*GalleryNode) string {
	if existing := FindExistingCover(gameGalleryDir); existing != "" {
		return existing
	}

	if src := resolveConfiguredCoverSource(&b.Config, gameTitle, gameIDs); src != "" {
		dst := filepath.Join(gameGalleryDir, "cover"+strings.ToLower(filepath.Ext(src)))
		if b.Config.DryRun {
			b.log.Info("add configured cover", slog.String("game", gameTitle), slog.String("src", src), slog.String("dst", dst))
			return dst
		}
		if err := b.fileManager.copyFileAtomic(src, dst); err != nil {
			b.log.Warn("failed to copy configured cover", slog.String("game", gameTitle), slog.String("src", src), slog.Any("error", err))
		} else {
			return dst
		}
	}

	if b.Config.Gallery.AutoCover && len(mediaFiles) > 0 {
		dst := filepath.Join(gameGalleryDir, "cover.jpg")
		var srcImage string
		for _, f := range mediaFiles {
			if f.Kind() == GalleryNodeKindImage {
				srcImage = f.Path
				break
			}
		}
		if srcImage == "" {
			for _, f := range mediaFiles {
				if f.HasThumb() {
					srcImage = f.ThumbDiskPath
					break
				}
			}
		}
		if srcImage != "" {
			if b.Config.DryRun {
				b.log.Info("auto-create cover", slog.String("game", gameTitle), slog.String("src", srcImage), slog.String("dst", dst))
				return dst
			}
			if err := b.generateThumbnail(srcImage, dst); err != nil {
				b.log.Warn("failed to generate auto_cover", slog.String("game", gameTitle), slog.Any("error", err))
			} else {
				return dst
			}
		}
	}

	return ""
}

func (b *GalleryBuilder) fallbackPreviewThumb(files []*GalleryNode) string {
	for _, f := range files {
		if f.HasThumb() {
			return f.ThumbDiskPath
		}
	}
	if b.Config.DryRun && len(files) > 0 {
		return files[0].ThumbDiskPath
	}
	return ""
}

// generateThumbnail creates a JPEG thumbnail at thumbPath (max 360x360) for sourcePath.
func (b *GalleryBuilder) generateThumbnail(sourcePath, thumbPath string) error {
	file, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("failed to open source image: %w", err)
	}
	defer file.Close()

	var img image.Image
	ext := strings.ToLower(filepath.Ext(sourcePath))

	switch ext {
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(file)
	case ".png":
		img, err = png.Decode(file)
	default:
		return fmt.Errorf("unsupported image format: %s", ext)
	}

	if err != nil {
		return fmt.Errorf("failed to decode image: %w", err)
	}

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	maxSize := 360
	var newWidth, newHeight int

	if width > height {
		if width > maxSize {
			newWidth = maxSize
			newHeight = height * maxSize / width
		} else {
			newWidth, newHeight = width, height
		}
	} else {
		if height > maxSize {
			newHeight = maxSize
			newWidth = width * maxSize / height
		} else {
			newWidth, newHeight = width, height
		}
	}

	if newWidth < 1 {
		newWidth = 1
	}
	if newHeight < 1 {
		newHeight = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	draw.CatmullRom.Scale(dst, dst.Rect, img, bounds, draw.Over, nil)

	if err := os.MkdirAll(filepath.Dir(thumbPath), 0o755); err != nil {
		return fmt.Errorf("failed to create thumbnail directory: %w", err)
	}

	outFile, err := os.Create(thumbPath)
	if err != nil {
		return fmt.Errorf("failed to create thumbnail file: %w", err)
	}

	encodeErr := jpeg.Encode(outFile, dst, &jpeg.Options{Quality: 85})
	closeErr := outFile.Close()
	if encodeErr != nil {
		_ = os.Remove(thumbPath)
		return fmt.Errorf("failed to encode jpeg: %w", encodeErr)
	}
	if closeErr != nil {
		_ = os.Remove(thumbPath)
		return fmt.Errorf("failed to close thumbnail file: %w", closeErr)
	}

	return nil
}

type folderEntry struct {
	dirEntry os.DirEntry
	name     string
}

func (b *GalleryBuilder) normalizeFolder(path string) ([]folderEntry, error) {
	items, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	existing := make(map[string]struct{}, len(items))
	for _, item := range items {
		existing[item.Name()] = struct{}{}
	}

	kept := make(map[string]struct{})
	entries := make([]folderEntry, 0, len(items))
	for _, item := range items {
		entries = append(entries, folderEntry{
			dirEntry: item,
			name:     b.normalizeEntry(path, item.Name(), existing, kept),
		})
	}

	return entries, nil
}

func (b *GalleryBuilder) normalizeEntry(path, name string, existing, kept map[string]struct{}) string {
	normalized := normalizeName(name)
	if normalized == name {
		return name
	}

	oldPath := filepath.Join(path, name)

	for base := range kept {
		if strings.HasPrefix(name, base+".") {
			b.log.Warn(
				"skipped rename to NFC form, the media file it belongs to kept its name",
				slog.String("path", oldPath),
				slog.String("media_file", filepath.Join(path, base)),
			)
			kept[name] = struct{}{}
			return name
		}
	}

	if _, collides := existing[normalized]; collides {
		b.log.Warn(
			"skipped rename to NFC form, destination exists",
			slog.String("old_path", oldPath),
			slog.String("new_path", filepath.Join(path, normalized)),
		)
		kept[name] = struct{}{}
		return name
	}

	if b.Config.DryRun {
		b.log.Info("rename to NFC form", slog.String("old_path", oldPath), slog.String("new_path", filepath.Join(path, normalized)))
		kept[name] = struct{}{}
		return name
	}

	if err := renameToNFC(path, name, normalized); err != nil {
		b.log.Error("failed to rename to NFC form", slog.String("path", oldPath), slog.String("err", err.Error()))
		kept[name] = struct{}{}
		return name
	}

	delete(existing, name)
	existing[normalized] = struct{}{}

	b.log.Info("renamed to NFC form", slog.String("old_path", oldPath), slog.String("new_path", filepath.Join(path, normalized)))

	return normalized
}

func (b *GalleryBuilder) buildSite(node *GalleryNode) {
	if node == nil || node.Kind() != GalleryNodeKindFolder {
		return
	}

	htmlDir := node.HTMLDir
	if htmlDir == "" {
		htmlDir = node.Path
	}

	if b.Config.DryRun {
		b.log.Info("write gallery page", slog.String("path", filepath.Join(htmlDir, "index.html")))
	} else {
		lastUpdated := node.GetLastUpdated()

		var result bytes.Buffer
		if err := b.templates.ExecuteTemplate(&result, "album.html", map[string]any{
			"Node":                 node,
			"LastUpdated":          lastUpdated,
			"LastUpdatedFormatted": node.GetLastUpdatedFormatted(),
			"Title":                node.Title,
			"SiteTitle":            b.Config.Gallery.SiteTitle,
			"Context":              b.Config.Gallery.Context,
			"Config":               &b.Config,
		}); err != nil {
			b.log.Error("failed to render template", slog.String("path", htmlDir), slog.String("err", err.Error()))
		} else if written, err := b.fileManager.WriteFileIfModifiedWithStatus(filepath.Join(htmlDir, "index.html"), result.Bytes()); err != nil {
			b.log.Error("failed to write template", slog.String("path", htmlDir), slog.String("err", err.Error()))
		} else if written {
			b.Stats.PagesUpdated++
		} else {
			b.Stats.PagesUnchanged++
		}
	}

	for _, folder := range node.Folders {
		b.buildSite(folder)
	}
}

// RebuildHTMLReport summarizes a delete-and-regenerate pass for gallery HTML files.
type RebuildHTMLReport struct {
	DeletedFiles   int
	GamesTotal     int
	PagesUpdated   int
	PagesUnchanged int
}

// RebuildGalleryHTML removes every index.html under the configured album path without
// touching .thumb.jpg, .metadata.json, cover.*, or media files, then regenerates all HTML pages.
func RebuildGalleryHTML(config Config) (*RebuildHTMLReport, error) {
	if strings.TrimSpace(config.Gallery.FolderName) == "" {
		config.Gallery.FolderName = "Galeria"
	}
	albumRoot := filepath.Clean(expandUser(config.AlbumPath))
	info, err := os.Stat(albumRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to access album path %s: %w", albumRoot, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("album_path %q is not a directory", albumRoot)
	}

	report := &RebuildHTMLReport{}
	ignored := buildIgnoredFolderSet(config.IgnoredFolders)

	if err := filepath.WalkDir(albumRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path != albumRoot {
			name := d.Name()
			if d.IsDir() {
				if strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				if filepath.Dir(path) == albumRoot {
					if _, skip := ignored[strings.ToLower(normalizeName(name))]; skip {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if strings.EqualFold(name, "index.html") {
				if config.DryRun {
					slog.Info("delete gallery html", slog.String("path", path))
					report.DeletedFiles++
					return nil
				}
				if err := os.Remove(path); err != nil {
					return fmt.Errorf("failed to delete gallery html %s: %w", path, err)
				}
				report.DeletedFiles++
			}
		}
		return nil
	}); err != nil {
		return report, fmt.Errorf("failed to clean existing html files: %w", err)
	}

	builder, err := NewGalleryBuilder(config)
	if err != nil {
		return report, err
	}
	builder.SkipThumbnails = true

	if _, err := builder.Build(); err != nil {
		return report, err
	}

	report.GamesTotal = builder.Stats.GamesTotal
	report.PagesUpdated = builder.Stats.PagesUpdated
	report.PagesUnchanged = builder.Stats.PagesUnchanged
	return report, nil
}

// Requirements reports the external programs the gallery needs.
func (b *GalleryBuilder) Requirements() []Requirement {
	requirements := []Requirement{{
		Binary:      "ffmpeg",
		Package:     "ffmpeg",
		Reason:      "makes the thumbnail for a video",
		Optional:    true,
		Degradation: "videos get no thumbnail",
	}}

	if b.Config.Gallery.ShowVideoDuration {
		requirements = append(requirements, Requirement{
			Binary:      "ffprobe",
			Package:     "ffmpeg",
			Reason:      "reads the length of a video, to show it on the thumbnail",
			Optional:    true,
			Degradation: "video thumbnails show no duration",
		})
	}

	return requirements
}
