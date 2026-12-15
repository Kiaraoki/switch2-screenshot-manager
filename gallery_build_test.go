package gamesscreenshotmanager

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func createTestJPEG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 200, B: 80, A: 255})
		}
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		f.Close()
		t.Fatalf("encode jpeg: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close jpeg: %v", err)
	}
}

func createTestPNG(t *testing.T, path string, r uint8) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: r, G: 50, B: 200, A: 255})
		}
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
}

func TestGalleryBuilder_BuildsSeparatedGaleriaWithRelativeURLs(t *testing.T) {
	album := t.TempDir()
	photoName := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	photoPath := filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoName)
	createTestJPEG(t, photoPath)

	// Run from a different cwd to ensure absolute AlbumPath doesn't rely on cwd.
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album
	cfg.Gallery.AutoCover = true

	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}

	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	// Root gallery index exists inside Album/Galeria/index.html, NOT Album/index.html.
	rootIndex := filepath.Join(album, "Galeria", "index.html")
	rootHTML, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("missing root Galeria/index.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "index.html")); !os.IsNotExist(err) {
		t.Errorf("Album/index.html should not be created")
	}

	// Game gallery files exist inside Game/Galeria/.
	gameGallery := filepath.Join(album, "Xenoblade Chronicles 2", "Galeria")
	gameHTML, err := os.ReadFile(filepath.Join(gameGallery, "index.html"))
	if err != nil {
		t.Fatalf("missing game Galeria/index.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameGallery, photoName+".thumb.jpg")); err != nil {
		t.Fatalf("missing thumb inside Galeria: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameGallery, "cover.jpg")); err != nil {
		t.Fatalf("missing auto_cover cover.jpg inside Galeria: %v", err)
	}

	// Fotos directory must remain completely clean.
	fotosEntries, err := os.ReadDir(filepath.Join(album, "Xenoblade Chronicles 2", "Fotos"))
	if err != nil {
		t.Fatalf("read Fotos: %v", err)
	}
	if len(fotosEntries) != 1 || fotosEntries[0].Name() != photoName {
		t.Errorf("Fotos should only contain %q, got %v", photoName, fotosEntries)
	}

	// Verify relative links in root and game HTML.
	if !strings.Contains(string(rootHTML), "../Xenoblade%20Chronicles%202/Galeria/index.html") {
		t.Errorf("root index.html missing relative link to game Galeria")
	}
	if !strings.Contains(string(rootHTML), "../Xenoblade%20Chronicles%202/Galeria/cover.jpg") {
		t.Errorf("root index.html missing relative cover link")
	}
	if !strings.Contains(string(gameHTML), "../../Galeria/index.html") {
		t.Errorf("game index.html missing relative breadcrumb to root Galeria")
	}
	if !strings.Contains(string(gameHTML), "../Fotos/"+photoName) {
		t.Errorf("game index.html missing relative link to ../Fotos/%s", photoName)
	}
	if !strings.Contains(string(gameHTML), photoName+".thumb.jpg") {
		t.Errorf("game index.html missing relative thumb link")
	}
}

func TestCovers_ExistingCoverIsNeverOverwrittenAndSetGameCoverWorks(t *testing.T) {
	album := t.TempDir()
	photoName := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoName))

	newCoverSrc := filepath.Join(t.TempDir(), "custom.png")
	createTestPNG(t, newCoverSrc, 250)

	altCoverSrc := filepath.Join(t.TempDir(), "replacement.png")
	createTestPNG(t, altCoverSrc, 10)

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album
	cfg.Gallery.DefaultCover = altCoverSrc
	cfg.Gallery.AutoCover = true

	// 1. Add cover via SetGameCover using GameID when none exists.
	destPath, skipped, err := SetGameCover(cfg, "71C5CA031243C6E610F4DA12353CB73BL", newCoverSrc, false)
	if err != nil {
		t.Fatalf("SetGameCover() error: %v", err)
	}
	if skipped {
		t.Fatalf("SetGameCover() unexpectedly skipped")
	}
	wantDest := filepath.Join(album, "Xenoblade Chronicles 2", "Galeria", "cover.png")
	if destPath != wantDest {
		t.Errorf("destPath = %q, want %q", destPath, wantDest)
	}

	origBytes, err := os.ReadFile(wantDest)
	if err != nil {
		t.Fatalf("read cover.png: %v", err)
	}

	// 2. Calling SetGameCover again without overwrite must skip and preserve existing cover.
	_, skipped2, err := SetGameCover(cfg, "Xenoblade Chronicles 2", altCoverSrc, false)
	if err != nil {
		t.Fatalf("second SetGameCover() error: %v", err)
	}
	if !skipped2 {
		t.Errorf("expected second SetGameCover(overwrite=false) to skip existing cover")
	}

	// 3. Running GalleryBuilder with DefaultCover + AutoCover must preserve cover.png.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	afterBuildBytes, err := os.ReadFile(wantDest)
	if err != nil {
		t.Fatalf("read cover.png after build: %v", err)
	}
	if string(afterBuildBytes) != string(origBytes) {
		t.Errorf("GalleryBuilder overwrote existing cover.png")
	}

	// 4. Calling SetGameCover with overwrite=true replaces cover.png.
	_, skipped3, err := SetGameCover(cfg, "Xenoblade Chronicles 2", altCoverSrc, true)
	if err != nil {
		t.Fatalf("SetGameCover(overwrite=true) error: %v", err)
	}
	if skipped3 {
		t.Errorf("expected overwrite=true not to skip")
	}

	replacedBytes, err := os.ReadFile(wantDest)
	if err != nil {
		t.Fatalf("read replaced cover.png: %v", err)
	}
	if string(replacedBytes) == string(origBytes) {
		t.Errorf("overwrite=true did not replace cover.png")
	}
}

func TestReloadAllCovers_PicksUpNewCoverPNGAndUpdatesHTML(t *testing.T) {
	album := t.TempDir()
	xc2Photo := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	mkwPhoto := "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg"
	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", xc2Photo))
	createTestJPEG(t, filepath.Join(album, "Mario Kart World", "Fotos", mkwPhoto))

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	// 1. Initial build without covers: root HTML falls back to thumbnail previews.
	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	rootIndex := filepath.Join(album, "Galeria", "index.html")
	initialHTML, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("read initial index.html: %v", err)
	}
	if !strings.Contains(string(initialHTML), xc2Photo+".thumb.jpg") {
		t.Fatalf("expected initial root index to use fallback thumb preview")
	}

	// 2. User manually places cover.png inside Xenoblade's Galeria and Mario Kart's game root.
	createTestPNG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Galeria", "cover.png"), 200)
	createTestPNG(t, filepath.Join(album, "Mario Kart World", "cover.png"), 100)

	// 3. ReloadAllCovers detects both, adopts Mario Kart's into Galeria/cover.png, and refreshes HTML.
	report, err := ReloadAllCovers(cfg, false)
	if err != nil {
		t.Fatalf("ReloadAllCovers() error: %v", err)
	}

	if report.GamesScanned != 2 {
		t.Errorf("GamesScanned = %d, want 2", report.GamesScanned)
	}
	if report.CoversFound != 2 {
		t.Errorf("CoversFound = %d, want 2", report.CoversFound)
	}
	if report.CoversAdopted != 1 {
		t.Errorf("CoversAdopted = %d, want 1", report.CoversAdopted)
	}
	if len(report.WithoutCover) != 0 {
		t.Errorf("WithoutCover = %v, want empty", report.WithoutCover)
	}

	if _, err := os.Stat(filepath.Join(album, "Mario Kart World", "Galeria", "cover.png")); err != nil {
		t.Errorf("expected adopted cover.png in Mario Kart World/Galeria: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "Mario Kart World", "cover.png")); !os.IsNotExist(err) {
		t.Errorf("expected root cover.png to be moved into Galeria")
	}

	updatedHTML, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("read updated index.html: %v", err)
	}
	if !strings.Contains(string(updatedHTML), "../Xenoblade%20Chronicles%202/Galeria/cover.png?v=") {
		t.Errorf("updated index.html missing cache-busted Xenoblade cover.png link:\n%s", string(updatedHTML))
	}
	if !strings.Contains(string(updatedHTML), "../Mario%20Kart%20World/Galeria/cover.png?v=") {
		t.Errorf("updated index.html missing cache-busted Mario Kart World cover.png link")
	}
}

func TestIncrementalGalleryUpdate_AddDeleteAndRename(t *testing.T) {
	album := t.TempDir()
	photoA1 := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	photoA2 := "2026081421251200-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	photoA3 := "2026081421264800-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	photoB1 := "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg"

	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoA1))
	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoA2))
	createTestJPEG(t, filepath.Join(album, "Mario Kart World", "Fotos", photoB1))
	createTestPNG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Galeria", "cover.png"), 180)

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	// 1. Initial organize + build.
	if _, err := OrganizeAlbum(&cfg); err != nil {
		t.Fatalf("OrganizeAlbum() error: %v", err)
	}
	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}
	if _, err := builder.Build(); err != nil {
		t.Fatalf("initial Build() error: %v", err)
	}
	if builder.Stats.ThumbnailsGenerated != 3 || builder.Stats.PagesUpdated != 3 {
		t.Fatalf("initial Stats = %+v, want 3 generated, 3 updated", builder.Stats)
	}

	// 2. No-op update: zero thumbnails generated, zero pages rewritten.
	if _, err := builder.Build(); err != nil {
		t.Fatalf("no-op Build() error: %v", err)
	}
	if builder.Stats.ThumbnailsGenerated != 0 || builder.Stats.ThumbnailsCached != 3 ||
		builder.Stats.PagesUpdated != 0 || builder.Stats.PagesUnchanged != 3 {
		t.Fatalf("no-op Stats = %+v, want 0 gen, 3 cached, 0 updated, 3 unchanged", builder.Stats)
	}

	// 3. Delete photoA1, delete entire Mario Kart World folder, and add photoA3.
	if err := os.Remove(filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoA1)); err != nil {
		t.Fatalf("remove photoA1: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(album, "Mario Kart World")); err != nil {
		t.Fatalf("remove Mario Kart World: %v", err)
	}
	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photoA3))

	if _, err := builder.Build(); err != nil {
		t.Fatalf("delta Build() error: %v", err)
	}
	if builder.Stats.OrphanSidecarsRemoved != 1 {
		t.Errorf("OrphanSidecarsRemoved = %d, want 1", builder.Stats.OrphanSidecarsRemoved)
	}
	if builder.Stats.ThumbnailsGenerated != 1 || builder.Stats.ThumbnailsCached != 1 {
		t.Errorf("delta thumbnails = (gen=%d, cached=%d), want (1, 1)", builder.Stats.ThumbnailsGenerated, builder.Stats.ThumbnailsCached)
	}
	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Galeria", photoA1+".thumb.jpg")); !os.IsNotExist(err) {
		t.Errorf("orphan thumb for deleted photoA1 still exists")
	}
	rootHTML, err := os.ReadFile(filepath.Join(album, "Galeria", "index.html"))
	if err != nil {
		t.Fatalf("read root index.html: %v", err)
	}
	if strings.Contains(string(rootHTML), "Mario Kart World") {
		t.Errorf("deleted game Mario Kart World still present in root index.html")
	}

	// 4. Rename game folder on disk and run OrganizeAlbum + Build(): preserves new name and reuses all thumbs.
	oldDir := filepath.Join(album, "Xenoblade Chronicles 2")
	renamedDir := filepath.Join(album, "XC2 Custom Name")
	if err := os.Rename(oldDir, renamedDir); err != nil {
		t.Fatalf("rename game folder: %v", err)
	}

	if _, err := OrganizeAlbum(&cfg); err != nil {
		t.Fatalf("OrganizeAlbum() after rename error: %v", err)
	}
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() after rename error: %v", err)
	}
	if builder.Stats.ThumbnailsGenerated != 0 || builder.Stats.ThumbnailsCached != 2 {
		t.Errorf("after rename thumbnails = (gen=%d, cached=%d), want (0, 2)", builder.Stats.ThumbnailsGenerated, builder.Stats.ThumbnailsCached)
	}
	renamedHTML, err := os.ReadFile(filepath.Join(renamedDir, "Galeria", "index.html"))
	if err != nil {
		t.Fatalf("read renamed game index.html: %v", err)
	}
	if !strings.Contains(string(renamedHTML), "<h2>XC2 Custom Name</h2>") {
		t.Errorf("renamed game index.html did not update heading to XC2 Custom Name")
	}
	rootHTMLAfterRename, err := os.ReadFile(filepath.Join(album, "Galeria", "index.html"))
	if err != nil {
		t.Fatalf("read root index.html after rename: %v", err)
	}
	if strings.Contains(string(rootHTMLAfterRename), "Xenoblade%20Chronicles%202") {
		t.Errorf("old folder link still present in root index.html after rename")
	}
	if !strings.Contains(string(rootHTMLAfterRename), "../XC2%20Custom%20Name/Galeria/index.html") {
		t.Errorf("new renamed folder link missing from root index.html")
	}

	// 5. Delete remaining photos in XC2 Custom Name so only Galeria remains -> cleans empty gallery.
	_ = os.Remove(filepath.Join(renamedDir, "Fotos", photoA2))
	_ = os.Remove(filepath.Join(renamedDir, "Fotos", photoA3))
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() after emptying game error: %v", err)
	}
	if builder.Stats.EmptyGalleriesCleaned != 1 {
		t.Errorf("EmptyGalleriesCleaned = %d, want 1", builder.Stats.EmptyGalleriesCleaned)
	}
	if _, err := os.Stat(filepath.Join(renamedDir, "Galeria", "index.html")); !os.IsNotExist(err) {
		t.Errorf("stale index.html in emptied game was not removed")
	}
}

func TestGetVideoDurationWithCache_IgnoresFutureModTimeWhenSizeOrLegacyValid(t *testing.T) {
	dir := t.TempDir()
	videoPath := filepath.Join(dir, "clip.mp4")
	cachePath := filepath.Join(dir, "clip.mp4.metadata.json")

	if err := os.WriteFile(videoPath, []byte("1234567890"), 0o644); err != nil {
		t.Fatalf("write video: %v", err)
	}

	// Set video ModTime in the future (like a time-traveled Switch capture).
	future := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(videoPath, future, future); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	// Legacy cache entry (video_size == 0, duration > 0) must still hit.
	if err := os.WriteFile(cachePath, []byte(`{"ffmpeg_metadata":"29.5","duration":29.5}`), 0o644); err != nil {
		t.Fatalf("write legacy cache: %v", err)
	}
	if got := GetVideoDurationWithCache(videoPath, cachePath); got != 29.5 {
		t.Errorf("legacy cache hit = %v, want 29.5", got)
	}

	// Matching video_size cache entry must also hit.
	if err := os.WriteFile(cachePath, []byte(`{"ffmpeg_metadata":"12.0","duration":12.0,"video_size":10}`), 0o644); err != nil {
		t.Fatalf("write sized cache: %v", err)
	}
	if got := GetVideoDurationWithCache(videoPath, cachePath); got != 12.0 {
		t.Errorf("sized cache hit = %v, want 12.0", got)
	}
}

func TestGalleryBuilder_ConfigurableFooterRepoLink(t *testing.T) {
	album := t.TempDir()
	photo := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	createTestJPEG(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", photo))

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	// 1. Default footer repo link points to switch2-screenshot-manager.
	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}
	builder.SkipThumbnails = true
	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	rootIndex := filepath.Join(album, "Galeria", "index.html")
	htmlDefault, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	if !strings.Contains(string(htmlDefault), `href="https://github.com/kiaraoki/switch2-screenshot-manager">Switch 2 Screenshot Manager</a>`) {
		t.Errorf("default footer missing expected repo link")
	}

	// 2. Custom RepoURL and RepoName override the footer link on HTML refresh.
	cfg.Gallery.Context["RepoURL"] = "https://example.com/custom-repo"
	cfg.Gallery.Context["RepoName"] = "Custom Manager"
	builderCustom, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder(custom) error: %v", err)
	}
	builderCustom.SkipThumbnails = true
	if _, err := builderCustom.Build(); err != nil {
		t.Fatalf("Build(custom) error: %v", err)
	}

	htmlCustom, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("read custom index.html: %v", err)
	}
	if !strings.Contains(string(htmlCustom), `href="https://example.com/custom-repo">Custom Manager</a>`) {
		t.Errorf("custom footer missing expected repo link")
	}
}

func TestRebuildGalleryHTML_DeletesAndRegeneratesOnlyHTMLPreservingSidecars(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Album")
	gameDir := filepath.Join(album, "Xenoblade Chronicles 2")
	fotosDir := filepath.Join(gameDir, "Fotos")
	gameGaleria := filepath.Join(gameDir, "Galeria")
	rootGaleria := filepath.Join(album, "Galeria")
	hiddenDir := filepath.Join(album, ".hidden")

	for _, d := range []string{fotosDir, gameGaleria, rootGaleria, hiddenDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	photoName := "2026111713323000-C7AB5EB5BC593814C18959860F3600AE.jpg"
	createTestJPEG(t, filepath.Join(fotosDir, photoName))

	thumbPath := filepath.Join(gameGaleria, photoName+".thumb.jpg")
	metaPath := filepath.Join(gameGaleria, photoName+".metadata.json")
	coverPath := filepath.Join(gameGaleria, "cover.png")
	rootIndex := filepath.Join(rootGaleria, "index.html")
	gameIndex := filepath.Join(gameGaleria, "index.html")
	hiddenIndex := filepath.Join(hiddenDir, "index.html")

	if err := os.WriteFile(thumbPath, []byte("keep-thumb"), 0o644); err != nil {
		t.Fatalf("write thumb: %v", err)
	}
	if err := os.WriteFile(metaPath, []byte(`{"keep":true}`), 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}
	if err := os.WriteFile(coverPath, []byte("keep-cover"), 0o644); err != nil {
		t.Fatalf("write cover: %v", err)
	}
	if err := os.WriteFile(rootIndex, []byte("stale-root-html"), 0o644); err != nil {
		t.Fatalf("write root index: %v", err)
	}
	if err := os.WriteFile(gameIndex, []byte("stale-game-html"), 0o644); err != nil {
		t.Fatalf("write game index: %v", err)
	}
	if err := os.WriteFile(hiddenIndex, []byte("keep-hidden"), 0o644); err != nil {
		t.Fatalf("write hidden index: %v", err)
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	report, err := RebuildGalleryHTML(cfg)
	if err != nil {
		t.Fatalf("RebuildGalleryHTML() error: %v", err)
	}
	if report.DeletedFiles != 2 {
		t.Errorf("DeletedFiles = %d, want 2", report.DeletedFiles)
	}
	if report.PagesUpdated != 2 {
		t.Errorf("PagesUpdated = %d, want 2", report.PagesUpdated)
	}

	for path, want := range map[string]string{
		thumbPath:   "keep-thumb",
		metaPath:    `{"keep":true}`,
		coverPath:   "keep-cover",
		hiddenIndex: "keep-hidden",
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read preserved file %s: %v", path, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", path, string(got), want)
		}
	}

	rootHTMLBytes, err := os.ReadFile(rootIndex)
	if err != nil {
		t.Fatalf("read regenerated root index.html: %v", err)
	}
	rootHTML := string(rootHTMLBytes)
	for _, needle := range []string{"folder-caption", "<time datetime=", `href="https://github.com/kiaraoki/switch2-screenshot-manager">Switch 2 Screenshot Manager</a>`} {
		if !strings.Contains(rootHTML, needle) {
			t.Errorf("regenerated root index.html missing %q", needle)
		}
	}

	gameHTMLBytes, err := os.ReadFile(gameIndex)
	if err != nil {
		t.Fatalf("read regenerated game index.html: %v", err)
	}
	gameHTML := string(gameHTMLBytes)
	for _, needle := range []string{`<h2>Xenoblade Chronicles 2</h2>`, `data-date="17 November 2026 at 13:32"`, "lightbox-caption"} {
		if !strings.Contains(gameHTML, needle) {
			t.Errorf("regenerated game index.html missing %q", needle)
		}
	}
}

func TestGalleryTemplate_VideoMarkupAndPerformanceDefaults(t *testing.T) {
	album := t.TempDir()
	gameDir := filepath.Join(album, "Xenoblade Chronicles 2")
	photoName := "2026111713323000-C7AB5EB5BC593814C18959860F3600AE.jpg"
	videoName := "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4"

	createTestJPEG(t, filepath.Join(gameDir, "Fotos", photoName))
	if err := os.MkdirAll(filepath.Join(gameDir, "Videos"), 0o755); err != nil {
		t.Fatalf("mkdir Videos: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, "Videos", videoName), []byte("stub-mp4"), 0o644); err != nil {
		t.Fatalf("write video: %v", err)
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	cfg := Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	builder, err := NewGalleryBuilder(cfg)
	if err != nil {
		t.Fatalf("NewGalleryBuilder() error: %v", err)
	}
	builder.SkipThumbnails = true

	if _, err := builder.Build(); err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	gameHTMLBytes, err := os.ReadFile(filepath.Join(gameDir, "Galeria", "index.html"))
	if err != nil {
		t.Fatalf("read game index.html: %v", err)
	}
	gameHTML := string(gameHTMLBytes)

	if strings.Contains(gameHTML, "backdrop-filter") {
		t.Errorf("game index.html should not contain backdrop-filter")
	}
	for _, needle := range []string{
		`data-kind="video"`,
		`class="preview video"`,
		`data-kind="image"`,
		`class="preview"`,
		`content-visibility: auto`,
		`decoding="async"`,
	} {
		if !strings.Contains(gameHTML, needle) {
			t.Errorf("game index.html missing %q", needle)
		}
	}
}
