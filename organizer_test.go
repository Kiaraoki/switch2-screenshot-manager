package gamesscreenshotmanager

import (
	"os"
	"path/filepath"
	"testing"
)

func writeDummyFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestOrganizeAlbum_ClassifiesAndPreservesStructure(t *testing.T) {
	album := t.TempDir()

	// 1. User-named folder whose name differs from game_ids.json ("Mario & Sonic at the Olympic Games Tokyo 2020").
	// Should keep "Mario and Sonic Tokyo 2020" and absorb matching file from No Clasificado.
	marioExisting := "2026100220594200-4E3C1F870D1997912EA61E1657E1AE11.mp4"
	marioFromUnclassified := "2026100221050000-4E3C1F870D1997912EA61E1657E1AE11.jpg"
	writeDummyFile(t, filepath.Join(album, "Mario and Sonic Tokyo 2020", "Videos", marioExisting), "m1")
	writeDummyFile(t, filepath.Join(album, "No Clasificado", "Fotos", marioFromUnclassified), "m2")

	// 2. Loose files directly in a named folder (like Zelda Ocarina of Time).
	zeldaClip := "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4"
	writeDummyFile(t, filepath.Join(album, "The Legend of Zelda Ocarina of Time", zeldaClip), "z1")

	// 3. Known Switch 2 game in No Clasificado (Mario Kart World) + Switch 1 style without L (Splatoon 2).
	mkwPhoto := "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg"
	splatoon2Photo := "2025111916500200-397A963DA4660090D65D330174AC6B04.jpg"
	writeDummyFile(t, filepath.Join(album, "No Clasificado", "Fotos", mkwPhoto), "mkw")
	writeDummyFile(t, filepath.Join(album, "No Clasificado", "Fotos", splatoon2Photo), "sp2")

	// 4. Raw SD date folder (YYYY/MM/DD) with Xenoblade 2 clip + legacy stray .thumb.jpg in Fotos.
	xc2Clip := "2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4"
	xc2Photo := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	writeDummyFile(t, filepath.Join(album, "2026", "10", "11", xc2Clip), "xc2v")
	writeDummyFile(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", xc2Photo), "xc2p")
	writeDummyFile(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", xc2Photo+".thumb.jpg"), "thumb")

	// 5. Unknown GameID stays in No Clasificado/Videos.
	unknownClip := "2026120112000000-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA.mp4"
	writeDummyFile(t, filepath.Join(album, "No Clasificado", "Videos", unknownClip), "unk")

	// 6. Duplicate file (same bytes as xc2Photo) in No Clasificado should be deduplicated.
	writeDummyFile(t, filepath.Join(album, "No Clasificado", "Fotos", xc2Photo), "xc2p")

	// 7. Stale index.html in Fotos should be removed.
	writeDummyFile(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", "index.html"), "old")

	cfg := &Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	report, err := OrganizeAlbum(cfg)
	if err != nil {
		t.Fatalf("OrganizeAlbum() returned error: %v", err)
	}

	// Verify learned user folder kept its custom name and absorbed No Clasificado file.
	if _, err := os.Stat(filepath.Join(album, "Mario and Sonic Tokyo 2020", "Fotos", marioFromUnclassified)); err != nil {
		t.Errorf("expected %s in custom folder Fotos: %v", marioFromUnclassified, err)
	}
	if _, err := os.Stat(filepath.Join(album, "Mario & Sonic at the Olympic Games Tokyo 2020")); !os.IsNotExist(err) {
		t.Errorf("duplicate canonical folder should not be created when user folder exists")
	}

	// Verify loose Zelda clip moved into Videos.
	if _, err := os.Stat(filepath.Join(album, "The Legend of Zelda Ocarina of Time", "Videos", zeldaClip)); err != nil {
		t.Errorf("expected zelda clip in Videos: %v", err)
	}

	// Verify known games from game_ids.json moved out of No Clasificado.
	if _, err := os.Stat(filepath.Join(album, "Mario Kart World", "Fotos", mkwPhoto)); err != nil {
		t.Errorf("expected Mario Kart World photo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "Splatoon 2", "Fotos", splatoon2Photo)); err != nil {
		t.Errorf("expected Splatoon 2 photo: %v", err)
	}

	// Verify raw SD date folder moved and empty YYYY folder was pruned.
	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Videos", xc2Clip)); err != nil {
		t.Errorf("expected xc2 clip in Videos: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "2026")); !os.IsNotExist(err) {
		t.Errorf("empty year folder 2026 should have been pruned")
	}

	// Verify legacy .thumb.jpg migrated to Galeria and stale index.html removed.
	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Galeria", xc2Photo+".thumb.jpg")); err != nil {
		t.Errorf("expected migrated thumb in Galeria: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", xc2Photo+".thumb.jpg")); !os.IsNotExist(err) {
		t.Errorf("stray thumb should not remain in Fotos")
	}
	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", "index.html")); !os.IsNotExist(err) {
		t.Errorf("stale index.html should have been removed from Fotos")
	}

	// Verify unknown ID stayed in No Clasificado/Videos and was reported.
	if _, err := os.Stat(filepath.Join(album, "No Clasificado", "Videos", unknownClip)); err != nil {
		t.Errorf("expected unknown clip in No Clasificado/Videos: %v", err)
	}
	if report.UnknownIDs["AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"] != 1 {
		t.Errorf("UnknownIDs = %v, want A...A = 1", report.UnknownIDs)
	}
	if report.DuplicatesRemoved != 1 {
		t.Errorf("DuplicatesRemoved = %d, want 1", report.DuplicatesRemoved)
	}
}

func TestOrganizeAlbum_DryRunAndInspectLeaveDiskUntouched(t *testing.T) {
	album := t.TempDir()
	src := filepath.Join(album, "No Clasificado", "Fotos", "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg")
	writeDummyFile(t, src, "data")

	cfg := &Config{}
	cfg.Defaults()
	cfg.AlbumPath = album
	cfg.DryRun = true

	inspectReport, err := InspectAlbum(cfg)
	if err != nil {
		t.Fatalf("InspectAlbum() error: %v", err)
	}
	if inspectReport.MovedCaptures != 1 {
		t.Errorf("InspectAlbum MovedCaptures = %d, want 1", inspectReport.MovedCaptures)
	}

	dryReport, err := OrganizeAlbum(cfg)
	if err != nil {
		t.Fatalf("OrganizeAlbum(dry-run) error: %v", err)
	}
	if dryReport.MovedCaptures != 1 {
		t.Errorf("DryRun MovedCaptures = %d, want 1", dryReport.MovedCaptures)
	}

	if _, err := os.Stat(src); err != nil {
		t.Errorf("dry-run moved source file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "Mario Kart World")); !os.IsNotExist(err) {
		t.Errorf("dry-run created destination directory")
	}
}

func TestOrganizeAlbum_ConfigOverrideWinsOverLearnedAndDatabase(t *testing.T) {
	album := t.TempDir()
	clip := "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.mp4"
	writeDummyFile(t, filepath.Join(album, "Old Folder", "Videos", clip), "v")

	cfg := &Config{}
	cfg.Defaults()
	cfg.AlbumPath = album
	cfg.Games = map[string]string{
		"F7C842DDF96D6F312ACF26CAB70CC718L": "MKW Custom",
	}

	if _, err := OrganizeAlbum(cfg); err != nil {
		t.Fatalf("OrganizeAlbum() error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(album, "MKW Custom", "Videos", clip)); err != nil {
		t.Errorf("expected clip in override folder MKW Custom: %v", err)
	}
}

func TestOrganizeAlbum_HandlesNestedNintendoAlbumSDDump(t *testing.T) {
	album := t.TempDir()

	// Existing organized photo in user-named folder.
	existingPhoto := "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg"
	writeDummyFile(t, filepath.Join(album, "Xenoblade Chronicles 2", "Fotos", existingPhoto), "same-bytes")

	// User pastes Nintendo/Album/YYYY/MM/DD and Album/YYYY/MM/DD directly into album_path.
	newClip := "2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4"
	newPhoto := "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg"
	writeDummyFile(t, filepath.Join(album, "Nintendo", "Album", "2026", "10", "11", newClip), "clip-bytes")
	writeDummyFile(t, filepath.Join(album, "Nintendo", "Album", "2026", "08", "14", existingPhoto), "same-bytes")
	writeDummyFile(t, filepath.Join(album, "Album", "2025", "11", "19", newPhoto), "mkw-bytes")

	cfg := &Config{}
	cfg.Defaults()
	cfg.AlbumPath = album

	report, err := OrganizeAlbum(cfg)
	if err != nil {
		t.Fatalf("OrganizeAlbum() error: %v", err)
	}

	if report.MovedCaptures != 2 || report.DuplicatesRemoved != 1 {
		t.Errorf("report = %+v, want 2 moved, 1 duplicate removed", report)
	}

	if _, err := os.Stat(filepath.Join(album, "Xenoblade Chronicles 2", "Videos", newClip)); err != nil {
		t.Errorf("expected clip in Xenoblade Chronicles 2/Videos: %v", err)
	}
	if _, err := os.Stat(filepath.Join(album, "Mario Kart World", "Fotos", newPhoto)); err != nil {
		t.Errorf("expected photo in Mario Kart World/Fotos: %v", err)
	}

	// Empty nested Nintendo and Album folders must be pruned.
	if _, err := os.Stat(filepath.Join(album, "Nintendo")); !os.IsNotExist(err) {
		t.Errorf("expected empty Nintendo folder to be pruned")
	}
	if _, err := os.Stat(filepath.Join(album, "Album")); !os.IsNotExist(err) {
		t.Errorf("expected empty nested Album folder to be pruned")
	}
}
