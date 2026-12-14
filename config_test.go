package gamesscreenshotmanager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/require"
)

func TestConfigLoad(t *testing.T) {
	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "test_config.toml")

	testConfig := `
album_path = "E:/Consolas/Nintendo Switch 2/Album"
unclassified_folder = "Sin Clasificar"
game_ids_path = "custom_ids.json"
ignored_folders = ["Backup"]

[games]
"A119678D05321755894AC7E1CF232539L" = "Mi Juego"

[gallery]
create = true
folder_name = "Galeria"
site_title = "Mi Album"
show_video_duration = false
covers_path = "C:/Covers"
default_cover = "C:/default.png"
auto_cover = true

[gallery.covers]
"Xenoblade Chronicles 2" = "C:/xc2.png"

[gallery.context]
Title = "Mi Album"
FooterText = "Switch 2"
`

	err := os.WriteFile(testConfigPath, []byte(testConfig), 0o644)
	require.NoError(t, err)

	config, err := NewConfig(testConfigPath)
	require.NoError(t, err)

	require.Equal(t, "E:/Consolas/Nintendo Switch 2/Album", config.AlbumPath)
	require.Equal(t, "Sin Clasificar", config.UnclassifiedFolder)
	require.Equal(t, "custom_ids.json", config.GameIDsPath)
	require.Equal(t, []string{"Backup"}, config.IgnoredFolders)
	require.Equal(t, "Mi Juego", config.Games["A119678D05321755894AC7E1CF232539L"])
	require.False(t, config.DryRun)

	require.True(t, config.Gallery.Create)
	require.Equal(t, "Galeria", config.Gallery.FolderName)
	require.Equal(t, "Mi Album", config.Gallery.SiteTitle)
	require.False(t, config.Gallery.ShowVideoDuration)
	require.Equal(t, "C:/Covers", config.Gallery.CoversPath)
	require.Equal(t, "C:/default.png", config.Gallery.DefaultCover)
	require.True(t, config.Gallery.AutoCover)
	require.Equal(t, "C:/xc2.png", config.Gallery.Covers["Xenoblade Chronicles 2"])
	require.Equal(t, "Mi Album", config.Gallery.Context["Title"])
}

func TestConfigDefaultsAndFallback(t *testing.T) {
	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "minimal.toml")

	err := os.WriteFile(testConfigPath, []byte(`album_path = "/tmp/album"`), 0o644)
	require.NoError(t, err)

	config, err := NewConfig(testConfigPath)
	require.NoError(t, err)

	require.Equal(t, "/tmp/album", config.AlbumPath)
	require.Equal(t, "No Clasificado", config.UnclassifiedFolder)
	require.True(t, config.Gallery.Create)
	require.Equal(t, "Galeria", config.Gallery.FolderName)
	require.True(t, config.Gallery.ShowVideoDuration)
	require.False(t, config.Gallery.AutoCover)
	require.NotNil(t, config.Games)
	require.NotNil(t, config.Gallery.Covers)
	require.NotNil(t, config.Gallery.Context)
}

func TestConfigSave(t *testing.T) {
	config := &Config{}
	config.Defaults()
	config.AlbumPath = "test_album"
	config.Games["71C5CA031243C6E610F4DA12353CB73B"] = "Xenoblade Chronicles 2"
	config.Gallery.AutoCover = true

	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "test_config.toml")

	err := config.Save(testConfigPath)
	require.NoError(t, err)

	savedData, err := os.ReadFile(testConfigPath)
	require.NoError(t, err)

	newConfig := &Config{}
	err = toml.Unmarshal(savedData, newConfig)
	require.NoError(t, err)

	require.Equal(t, config.AlbumPath, newConfig.AlbumPath)
	require.Equal(t, config.Gallery.FolderName, newConfig.Gallery.FolderName)
	require.Equal(t, config.Gallery.AutoCover, newConfig.Gallery.AutoCover)
	require.Equal(t, config.Games["71C5CA031243C6E610F4DA12353CB73B"], newConfig.Games["71C5CA031243C6E610F4DA12353CB73B"])
}
