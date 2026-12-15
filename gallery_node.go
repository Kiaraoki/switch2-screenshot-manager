package gamesscreenshotmanager

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type GalleryNodeKind string

const (
	GalleryNodeKindFolder GalleryNodeKind = "folder"
	GalleryNodeKindImage  GalleryNodeKind = "image"
	GalleryNodeKindVideo  GalleryNodeKind = "video"
)

type GalleryNode struct {
	Title         string
	Path          string    // Filesystem path of the media file or folder
	HTMLDir       string    // Directory where this folder node's index.html lives
	ThumbDiskPath string    // Filesystem path of .thumb.jpg (inside <Game>/Galeria/)
	MetaDiskPath  string    // Filesystem path of .metadata.json (inside <Game>/Galeria/)
	CoverDiskPath string    // Filesystem path of cover.* or fallback .thumb.jpg for cards
	ModTime       time.Time `json:"-"`
	Parent        *GalleryNode
	Folders       []*GalleryNode `json:",omitempty"`
	Files         []*GalleryNode `json:",omitempty"`
}

func (n *GalleryNode) AddFolder(child *GalleryNode) {
	n.Folders = append(n.Folders, child)
}

func (n *GalleryNode) AddFile(child *GalleryNode) {
	n.Files = append(n.Files, child)
}

func (n *GalleryNode) Kind() GalleryNodeKind {
	extension := strings.ToLower(filepath.Ext(n.Title))
	switch extension {
	case ".jpg", ".jpeg", ".png", ".webp":
		return GalleryNodeKindImage
	case ".mp4", ".avi", ".mkv", ".webm":
		return GalleryNodeKindVideo
	default:
		return GalleryNodeKindFolder
	}
}

// relativeWebURL returns a relative, URL-escaped path from fromDir to targetPath.
func relativeWebURL(fromDir, targetPath string) string {
	if fromDir == "" || targetPath == "" {
		return ""
	}

	rel, err := filepath.Rel(filepath.Clean(fromDir), filepath.Clean(targetPath))
	if err != nil {
		return ""
	}

	slash := filepath.ToSlash(rel)
	segments := strings.Split(slash, "/")
	encoded := make([]string, 0, len(segments))

	for _, seg := range segments {
		switch seg {
		case "", ".":
			continue
		case "..":
			encoded = append(encoded, "..")
		default:
			encoded = append(encoded, url.PathEscape(seg))
		}
	}

	if len(encoded) == 0 {
		return "."
	}

	return strings.Join(encoded, "/")
}

// LinkFrom returns the relative URL from viewerDir to this folder's index.html.
func (n *GalleryNode) LinkFrom(viewerDir string) string {
	targetDir := n.HTMLDir
	if targetDir == "" {
		targetDir = n.Path
	}
	return relativeWebURL(viewerDir, filepath.Join(targetDir, "index.html"))
}

// CoverFrom returns the relative URL from viewerDir to this folder's cover or
// fallback thumbnail image. Real cover.* files on disk carry a ?v=<mtime>
// cache-buster so replacing cover.png refreshes immediately in browsers.
func (n *GalleryNode) CoverFrom(viewerDir string) string {
	if n.CoverDiskPath == "" {
		return ""
	}
	relURL := relativeWebURL(viewerDir, n.CoverDiskPath)
	if relURL != "" && isCoverFilename(filepath.Base(n.CoverDiskPath)) {
		if info, err := os.Stat(n.CoverDiskPath); err == nil {
			return fmt.Sprintf("%s?v=%d", relURL, info.ModTime().Unix())
		}
	}
	return relURL
}

// MediaFrom returns the relative URL from viewerDir to the original photo or video file.
func (n *GalleryNode) MediaFrom(viewerDir string) string {
	return relativeWebURL(viewerDir, n.Path)
}

// ThumbFrom returns the relative URL from viewerDir to this media file's thumbnail.
func (n *GalleryNode) ThumbFrom(viewerDir string) string {
	if n.ThumbDiskPath != "" {
		return relativeWebURL(viewerDir, n.ThumbDiskPath)
	}
	return relativeWebURL(viewerDir, n.Path+".thumb.jpg")
}

func (n *GalleryNode) Empty() bool {
	return len(n.Folders) == 0 && len(n.Files) == 0
}

func (n *GalleryNode) HasThumb() bool {
	thumbPath := n.ThumbDiskPath
	if thumbPath == "" {
		thumbPath = n.Path + ".thumb.jpg"
	}
	_, err := os.Stat(thumbPath)
	return err == nil
}

func (n *GalleryNode) GetImageCount() int {
	count := 0
	for _, file := range n.Files {
		if file.Kind() == GalleryNodeKindImage {
			count++
		}
	}
	return count
}

func (n *GalleryNode) GetVideoCount() int {
	count := 0
	for _, file := range n.Files {
		if file.Kind() == GalleryNodeKindVideo {
			count++
		}
	}
	return count
}

func (n *GalleryNode) GetVideoDuration() float64 {
	if n.Kind() != GalleryNodeKindVideo {
		return 0
	}
	return GetVideoDurationWithCache(n.Path, n.MetaDiskPath)
}

func (n *GalleryNode) GetFormattedVideoDuration(config *Config) string {
	if config != nil && !config.Gallery.ShowVideoDuration {
		return ""
	}

	duration := n.GetVideoDuration()
	if duration <= 0 {
		return ""
	}

	return GetFormattedVideoDuration(duration)
}

func (n *GalleryNode) GetFolderCount() int {
	return len(n.Folders)
}

func (n *GalleryNode) GetBreadcrumbs() []*GalleryNode {
	var crumbs []*GalleryNode
	for current := n; current != nil; current = current.Parent {
		crumbs = append([]*GalleryNode{current}, crumbs...)
	}
	return crumbs
}

// GetLastUpdated returns the most recent modification time of original image and video files
// in this folder or its subfolders recursively, formatted as RFC3339.
func (n *GalleryNode) GetLastUpdated() string {
	var latestTime time.Time

	for _, file := range n.Files {
		if file.Kind() == GalleryNodeKindImage || file.Kind() == GalleryNodeKindVideo {
			modTime := file.ModTime
			if modTime.IsZero() {
				fileInfo, err := os.Stat(file.Path)
				if err != nil {
					slog.Error("failed to stat file", slog.String("path", file.Path), slog.String("err", err.Error()))
					continue
				}
				modTime = fileInfo.ModTime()
			}
			if modTime.After(latestTime) {
				latestTime = modTime
			}
		}
	}

	for _, folder := range n.Folders {
		folderLastUpdated, err := time.Parse(time.RFC3339, folder.GetLastUpdated())
		if err != nil {
			slog.Error("failed to parse folder last updated time", slog.String("path", folder.Path), slog.String("err", err.Error()))
			continue
		}

		if folderLastUpdated.After(latestTime) {
			latestTime = folderLastUpdated
		}
	}

	if latestTime.IsZero() {
		return time.Now().Format(time.RFC3339)
	}

	return latestTime.Format(time.RFC3339)
}

const displayDateTimeLayout = "2 January 2006 at 15:04"

// GetCaptureTime returns the capture timestamp parsed from a Nintendo Switch filename
// when available, falling back to the file modification time.
func (n *GalleryNode) GetCaptureTime() time.Time {
	if capture, ok := ParseSwitchCapture(filepath.Base(n.Path)); ok && len(capture.Timestamp) >= 14 {
		if parsed, err := time.ParseInLocation("20060102150405", capture.Timestamp[:14], time.Local); err == nil {
			return parsed
		}
	}

	if !n.ModTime.IsZero() {
		return n.ModTime
	}

	if n.Path != "" {
		if info, err := os.Stat(n.Path); err == nil {
			return info.ModTime()
		}
	}

	return time.Time{}
}

// GetFormattedCaptureDate returns the node's capture or modification timestamp formatted
// for display in captions and lightbox metadata.
func (n *GalleryNode) GetFormattedCaptureDate() string {
	t := n.GetCaptureTime()
	if t.IsZero() {
		return ""
	}
	return t.Format(displayDateTimeLayout)
}

// GetLastUpdatedFormatted returns GetLastUpdated formatted for human display.
func (n *GalleryNode) GetLastUpdatedFormatted() string {
	raw := n.GetLastUpdated()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return parsed.Format(displayDateTimeLayout)
}
