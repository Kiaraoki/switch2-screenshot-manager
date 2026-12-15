package gamesscreenshotmanager

import (
	"path/filepath"
	"testing"
)

func TestGalleryNode_RelativeLinks(t *testing.T) {
	albumRoot := filepath.Join(string(filepath.Separator), "Album")
	rootGallery := filepath.Join(albumRoot, "Galeria")
	gameDir := filepath.Join(albumRoot, "Pok\u00e9mon Legends #1?")
	gameGallery := filepath.Join(gameDir, "Galeria")

	rootNode := &GalleryNode{
		Title:   "Nintendo Switch 2",
		Path:    albumRoot,
		HTMLDir: rootGallery,
	}

	gameNode := &GalleryNode{
		Title:         "Pok\u00e9mon Legends #1?",
		Path:          gameDir,
		HTMLDir:       gameGallery,
		CoverDiskPath: filepath.Join(gameGallery, "cover.png"),
		Parent:        rootNode,
	}

	photoNode := &GalleryNode{
		Title:         "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.jpg",
		Path:          filepath.Join(gameDir, "Fotos", "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.jpg"),
		ThumbDiskPath: filepath.Join(gameGallery, "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.jpg.thumb.jpg"),
		Parent:        gameNode,
	}

	videoNode := &GalleryNode{
		Title:         "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4",
		Path:          filepath.Join(gameDir, "Videos", "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4"),
		ThumbDiskPath: filepath.Join(gameGallery, "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4.thumb.jpg"),
		Parent:        gameNode,
	}

	if got, want := gameNode.LinkFrom(rootGallery), "../Pok%C3%A9mon%20Legends%20%231%3F/Galeria/index.html"; got != want {
		t.Errorf("gameNode.LinkFrom(rootGallery) = %q, want %q", got, want)
	}

	if got, want := rootNode.LinkFrom(gameGallery), "../../Galeria/index.html"; got != want {
		t.Errorf("rootNode.LinkFrom(gameGallery) = %q, want %q", got, want)
	}

	if got, want := gameNode.LinkFrom(gameGallery), "index.html"; got != want {
		t.Errorf("gameNode.LinkFrom(gameGallery) = %q, want %q", got, want)
	}

	if got, want := gameNode.CoverFrom(rootGallery), "../Pok%C3%A9mon%20Legends%20%231%3F/Galeria/cover.png"; got != want {
		t.Errorf("gameNode.CoverFrom(rootGallery) = %q, want %q", got, want)
	}

	if got, want := photoNode.MediaFrom(gameGallery), "../Fotos/2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.jpg"; got != want {
		t.Errorf("photoNode.MediaFrom(gameGallery) = %q, want %q", got, want)
	}

	if got, want := photoNode.ThumbFrom(gameGallery), "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.jpg.thumb.jpg"; got != want {
		t.Errorf("photoNode.ThumbFrom(gameGallery) = %q, want %q", got, want)
	}

	if got, want := videoNode.MediaFrom(gameGallery), "../Videos/2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4"; got != want {
		t.Errorf("videoNode.MediaFrom(gameGallery) = %q, want %q", got, want)
	}

	emptyCoverNode := &GalleryNode{Title: "No Cover", Path: gameDir, HTMLDir: gameGallery}
	if got := emptyCoverNode.CoverFrom(rootGallery); got != "" {
		t.Errorf("emptyCoverNode.CoverFrom() = %q, want empty", got)
	}
}

func TestGetFormattedVideoDuration(t *testing.T) {
	cases := []struct {
		dur  float64
		want string
	}{
		{0, ""},
		{15.4, "15s"},
		{65, "1:05"},
		{130, "2:10"},
	}

	for _, tc := range cases {
		if got := GetFormattedVideoDuration(tc.dur); got != tc.want {
			t.Errorf("GetFormattedVideoDuration(%v) = %q, want %q", tc.dur, got, tc.want)
		}
	}
}

func TestGalleryNode_GetFormattedCaptureDate(t *testing.T) {
	switchNode := &GalleryNode{
		Title: "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4",
		Path:  filepath.Join("album", "Game", "Videos", "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4"),
	}
	if got := switchNode.GetFormattedCaptureDate(); got != "17 November 2026 at 13:32" {
		t.Errorf("GetFormattedCaptureDate() = %q, want %q", got, "17 November 2026 at 13:32")
	}

	emptyNode := &GalleryNode{
		Title: "unknown.jpg",
	}
	if got := emptyNode.GetFormattedCaptureDate(); got != "" {
		t.Errorf("emptyNode.GetFormattedCaptureDate() = %q, want empty", got)
	}
}
