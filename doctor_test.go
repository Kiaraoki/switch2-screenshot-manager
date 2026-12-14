package gamesscreenshotmanager

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func stubLookPath(t *testing.T, present ...string) {
	t.Helper()

	found := make(map[string]bool, len(present))
	for _, binary := range present {
		found[binary] = true
	}

	original := lookPath
	t.Cleanup(func() { lookPath = original })

	lookPath = func(binary string) (string, error) {
		if found[binary] {
			return "/usr/bin/" + binary, nil
		}
		return "", exec.ErrNotFound
	}
}

func newDoctorConfig(t *testing.T) *Config {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())

	config := &Config{}
	config.Defaults()
	config.AlbumPath = t.TempDir()
	return config
}

func findCheck(results []CheckResult, scope, name string) (CheckResult, bool) {
	for _, result := range results {
		if result.Scope == scope && result.Name == name {
			return result, true
		}
	}
	return CheckResult{}, false
}

func TestRunDoctor_ReportsMissingAlbumPathAsFailure(t *testing.T) {
	stubLookPath(t, "ffmpeg", "ffprobe")

	cfg := newDoctorConfig(t)
	cfg.AlbumPath = filepath.Join(t.TempDir(), "missing")

	results := RunDoctor(cfg, "config.toml")

	res, found := findCheck(results, scopeConfig, "album_path")
	if !found {
		t.Fatal("missing album_path check")
	}
	if res.Status != CheckFail {
		t.Errorf("album_path status = %q, want %q", res.Status, CheckFail)
	}
	if !HasFailure(results) {
		t.Error("HasFailure() = false, want true")
	}
}

func TestRunDoctor_TreatsMissingGalleryToolsAsWarnings(t *testing.T) {
	stubLookPath(t)

	cfg := newDoctorConfig(t)
	cfg.Gallery.Create = true

	results := RunDoctor(cfg, "config.toml")

	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		res, found := findCheck(results, scopeDependencies, bin)
		if !found {
			t.Fatalf("missing %s check", bin)
		}
		if res.Status != CheckWarn {
			t.Errorf("%s status = %q, want %q", bin, res.Status, CheckWarn)
		}
	}

	if HasFailure(results) {
		t.Error("HasFailure() = true, want false when only optional gallery tools are missing")
	}
}

func TestRunDoctor_ReportsUnknownGameIDsAndPendingMovesReadOnly(t *testing.T) {
	stubLookPath(t, "ffmpeg", "ffprobe")

	cfg := newDoctorConfig(t)
	knownFile := filepath.Join(cfg.AlbumPath, "No Clasificado", "Fotos", "2025111916433000-F7C842DDF96D6F312ACF26CAB70CC718L.jpg")
	unknownFile := filepath.Join(cfg.AlbumPath, "No Clasificado", "Videos", "2026120112000000-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA.mp4")
	writeDummyFile(t, knownFile, "a")
	writeDummyFile(t, unknownFile, "b")

	results := RunDoctor(cfg, "config.toml")

	capRes, found := findCheck(results, scopeAlbum, "captures")
	if !found || capRes.Status != CheckOK {
		t.Fatalf("captures check = (%+v, %t), want ok", capRes, found)
	}
	if !strings.Contains(capRes.Detail, "2 total") || !strings.Contains(capRes.Detail, "1 organized, 1 pending move") {
		t.Errorf("captures detail = %q", capRes.Detail)
	}

	unkRes, found := findCheck(results, scopeAlbum, "unclassified")
	if !found || unkRes.Status != CheckWarn {
		t.Fatalf("unclassified check = (%+v, %t), want warn", unkRes, found)
	}
	if !strings.Contains(unkRes.Detail, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA") {
		t.Errorf("unclassified detail = %q, want unknown GameID", unkRes.Detail)
	}

	// Ensure doctor made zero changes to disk.
	if _, err := os.Stat(knownFile); err != nil {
		t.Errorf("doctor moved knownFile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.AlbumPath, "Galeria")); !os.IsNotExist(err) {
		t.Errorf("doctor created Galeria folder")
	}
}

func TestRunDoctor_ValidatesDefaultCoverAndCoversPath(t *testing.T) {
	stubLookPath(t, "ffmpeg", "ffprobe")

	cfg := newDoctorConfig(t)
	cfg.Gallery.CoversPath = filepath.Join(t.TempDir(), "missing-covers")
	cfg.Gallery.DefaultCover = filepath.Join(t.TempDir(), "missing.png")

	results := RunDoctor(cfg, "config.toml")

	for _, name := range []string{"covers_path", "default_cover"} {
		res, found := findCheck(results, scopeGallery, name)
		if !found || res.Status != CheckFail {
			t.Errorf("%s check = (%+v, %t), want fail", name, res, found)
		}
	}
}

func TestPrintChecks_FormattingAndColors(t *testing.T) {
	results := []CheckResult{
		{Scope: scopeConfig, Name: "config file", Status: CheckOK, Detail: "config.toml"},
		{Scope: scopeAlbum, Name: "unclassified", Status: CheckWarn, Detail: "1 unknown"},
		{Scope: scopeDependencies, Name: "ffmpeg", Status: CheckFail, Detail: "not found in PATH"},
	}

	plain := &bytes.Buffer{}
	PrintChecks(plain, results)
	if strings.Contains(plain.String(), "\x1b[") {
		t.Errorf("plain buffer should not contain ANSI codes")
	}
	if !strings.Contains(plain.String(), "2 problems found.") {
		t.Errorf("plain report missing summary: %s", plain.String())
	}

	colored := &bytes.Buffer{}
	printChecks(colored, results, painter(true))
	for _, want := range []string{
		ansiBold + "Configuration" + ansiReset,
		ansiBold + ansiGreen + "ok  " + ansiReset,
		ansiBold + ansiYellow + "warn" + ansiReset,
		ansiBold + ansiRed + "fail" + ansiReset,
	} {
		if !strings.Contains(colored.String(), want) {
			t.Errorf("colored report missing %q", want)
		}
	}
}

func TestTakesColor_ObeysNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if takesColor(os.Stdout) {
		t.Error("takesColor() = true with NO_COLOR set, want false")
	}
}
