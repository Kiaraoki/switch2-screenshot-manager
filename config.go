package gamesscreenshotmanager

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

func Ptr[T any](v T) *T {
	return &v
}

// Config represents the root configuration structure for organizing a Nintendo
// Switch 2 SD card album and generating its separated HTML gallery.
type Config struct {
	AlbumPath          string            `toml:"album_path"`
	UnclassifiedFolder string            `toml:"unclassified_folder"`
	GameIDsPath        string            `toml:"game_ids_path"`
	IgnoredFolders     []string          `toml:"ignored_folders"`
	Games              map[string]string `toml:"games"`
	Gallery            GalleryConfig     `toml:"gallery"`

	// DryRun is provided via -dry-run CLI flag.
	DryRun bool `toml:"-"`
}

func (c *Config) Defaults() {
	c.AlbumPath = "Album"
	c.UnclassifiedFolder = "No Clasificado"
	c.IgnoredFolders = []string{}
	c.Games = map[string]string{}
	c.Gallery.Defaults()
}

// GalleryConfig represents the separated web gallery configuration.
type GalleryConfig struct {
	Create            bool              `toml:"create"`
	FolderName        string            `toml:"folder_name"`
	SiteTitle         string            `toml:"site_title"`
	ShowVideoDuration bool              `toml:"show_video_duration"`
	CoversPath        string            `toml:"covers_path"`
	DefaultCover      string            `toml:"default_cover"`
	AutoCover         bool              `toml:"auto_cover"`
	Covers            map[string]string `toml:"covers"`
	Context           map[string]string `toml:"context"`
}

func (c *GalleryConfig) Defaults() {
	c.Create = true
	c.FolderName = "Galeria"
	c.SiteTitle = "Nintendo Switch 2 Gallery"
	c.ShowVideoDuration = true
	c.AutoCover = false

	if c.Covers == nil {
		c.Covers = map[string]string{}
	}
	if c.Context == nil {
		c.Context = map[string]string{}
	}
}

// NewConfig creates a new Config instance from a TOML file.
func NewConfig(path string) (*Config, error) {
	config := &Config{}
	config.Defaults()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("error reading config file: %w", err)
	}

	if err := toml.Unmarshal(data, config); err != nil {
		return nil, fmt.Errorf("error decoding config file: %w", err)
	}

	if strings.TrimSpace(config.UnclassifiedFolder) == "" {
		config.UnclassifiedFolder = "No Clasificado"
	}
	if strings.TrimSpace(config.Gallery.FolderName) == "" {
		config.Gallery.FolderName = "Galeria"
	}
	if config.Games == nil {
		config.Games = map[string]string{}
	}
	if config.Gallery.Covers == nil {
		config.Gallery.Covers = map[string]string{}
	}
	if config.Gallery.Context == nil {
		config.Gallery.Context = map[string]string{}
	}

	return config, nil
}

// Save saves the configuration back to a TOML file.
func (c *Config) Save(path string) error {
	data, err := toml.Marshal(c)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}
