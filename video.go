package gamesscreenshotmanager

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// VideoMetadata represents cached metadata for video files.
type VideoMetadata struct {
	FFmpegMetadata string  `json:"ffmpeg_metadata"`
	Duration       float64 `json:"duration"`
	VideoSize      int64   `json:"video_size,omitempty"`
	Timestamp      string  `json:"timestamp"` // ISO8601/RFC3339
}

// GetVideoMetadataCachePath returns the default sibling metadata cache path for a video file.
func GetVideoMetadataCachePath(videoPath string) string {
	return videoPath + ".metadata.json"
}

// GetVideoDuration extracts the duration of a video file in seconds using the
// default sibling cache path.
func GetVideoDuration(videoPath string) float64 {
	return GetVideoDurationWithCache(videoPath, GetVideoMetadataCachePath(videoPath))
}

// GetVideoDurationWithCache extracts the duration of a video file in seconds,
// reading and storing its metadata cache at cachePath (e.g. inside <Game>/Galeria).
func GetVideoDurationWithCache(videoPath, cachePath string) float64 {
	if cachePath == "" {
		cachePath = GetVideoMetadataCachePath(videoPath)
	}

	videoInfo, err := os.Stat(videoPath)
	if err != nil {
		slog.Error("failed to stat video file", slog.String("path", videoPath), slog.String("err", err.Error()))
		return 0
	}

	// Try to read from cache first. Captures are immutable, so matching VideoSize
	// (or a positive legacy Duration when VideoSize is 0) is trusted even if
	// the capture has a future ModTime from console time-traveling.
	if cacheData, err := os.ReadFile(cachePath); err == nil {
		var metadata VideoMetadata
		if err := json.Unmarshal(cacheData, &metadata); err == nil {
			if (metadata.VideoSize > 0 && metadata.VideoSize == videoInfo.Size()) ||
				(metadata.VideoSize == 0 && metadata.Duration > 0) {
				return metadata.Duration
			}
		}
	}

	// No valid cache - run ffprobe and cache the result.
	cmd := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", videoPath)
	output, err := cmd.Output()
	if err != nil {
		slog.Error("failed to get video duration", slog.String("path", videoPath), slog.String("err", err.Error()))
		return 0
	}

	ffmpegOutput := strings.TrimSpace(string(output))
	duration, err := strconv.ParseFloat(ffmpegOutput, 64)
	if err != nil {
		slog.Error("failed to parse video duration", slog.String("path", videoPath), slog.String("err", err.Error()))
		return 0
	}

	metadata := VideoMetadata{
		FFmpegMetadata: ffmpegOutput,
		Duration:       duration,
		VideoSize:      videoInfo.Size(),
		Timestamp:      time.Now().Format(time.RFC3339),
	}

	cacheData, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		slog.Error("failed to marshal metadata", slog.String("path", videoPath), slog.String("err", err.Error()))
		return duration
	}

	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		slog.Error("failed to create metadata cache directory", slog.String("path", cachePath), slog.String("err", err.Error()))
		return duration
	}

	if err := os.WriteFile(cachePath, cacheData, 0o644); err != nil {
		slog.Error("failed to write metadata cache", slog.String("path", cachePath), slog.String("err", err.Error()))
	}

	return duration
}

// GetFormattedVideoDuration returns the duration of a video file formatted as:
// - "MM:SS" if the duration is 1 minute or longer
// - "XXs" if the duration is less than 1 minute
func GetFormattedVideoDuration(duration float64) string {
	if duration <= 0 {
		return ""
	}

	if duration < 60 {
		return fmt.Sprintf("%ds", int(duration))
	}

	totalSeconds := int(duration)
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
