package gamesscreenshotmanager

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileManager_adoptExistingDir(t *testing.T) {
	nfdGame := "Poke\u0301mon Rojo Fuego"
	nfcGame := "Pok\u00e9mon Rojo Fuego"

	base := t.TempDir()
	requireNormalizationSensitiveFS(t, base)

	existing := filepath.Join(base, nfdGame)
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatalf("failed to create the NFD directory: %v", err)
	}

	if err := os.WriteFile(filepath.Join(existing, "shot.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatalf("failed to create the screenshot: %v", err)
	}

	manager := NewFileManager(Config{AlbumPath: base})
	wanted := filepath.Join(base, nfcGame)

	if result := manager.adoptExistingDir(base, wanted); result != wanted {
		t.Errorf("adoptExistingDir() = %q, want %q", result, wanted)
	}

	if _, err := os.Stat(filepath.Join(wanted, "shot.jpg")); err != nil {
		t.Errorf("the existing directory was not adopted: %v", err)
	}

	if _, err := os.Stat(filepath.Join(base, nfdGame)); !os.IsNotExist(err) {
		t.Errorf("the NFD directory %q is still on disk", nfdGame)
	}
}

func TestFileManager_adoptExistingDirDryRun(t *testing.T) {
	nfdGame := "Poke\u0301mon"
	nfcGame := "Pok\u00e9mon"

	base := t.TempDir()
	requireNormalizationSensitiveFS(t, base)

	existing := filepath.Join(base, nfdGame)
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("failed to create the NFD directory: %v", err)
	}

	manager := NewFileManager(Config{AlbumPath: base, DryRun: true})

	if result := manager.adoptExistingDir(base, filepath.Join(base, nfcGame)); result != existing {
		t.Errorf("adoptExistingDir() = %q, want %q", result, existing)
	}

	if _, err := os.Stat(existing); err != nil {
		t.Errorf("a dry run renamed the directory: %v", err)
	}
}

func TestFileManager_adoptExistingDirLeavesANewPathAlone(t *testing.T) {
	base := t.TempDir()

	manager := NewFileManager(Config{AlbumPath: base})
	wanted := filepath.Join(base, "Xenoblade Chronicles 2", "Fotos")

	if result := manager.adoptExistingDir(base, wanted); result != wanted {
		t.Errorf("adoptExistingDir() = %q, want %q", result, wanted)
	}
}

func TestFileManager_adoptExistingDirWithAnUncleanAlbumPath(t *testing.T) {
	nfdGame := "Poke\u0301mon Rojo Fuego"
	nfcGame := "Pok\u00e9mon Rojo Fuego"

	for _, shape := range []string{"Album", "./Album", "Album/", "./Album/"} {
		t.Run(shape, func(t *testing.T) {
			root := t.TempDir()
			requireNormalizationSensitiveFS(t, root)
			t.Chdir(root)

			existing := filepath.Join("Album", nfdGame)
			if err := os.MkdirAll(existing, 0o755); err != nil {
				t.Fatalf("failed to create the NFD directory: %v", err)
			}

			manager := NewFileManager(Config{AlbumPath: shape})
			result := manager.adoptExistingDir(expandUser(shape), filepath.Join(expandUser(shape), nfcGame))

			if _, err := os.Stat(result); err != nil {
				t.Fatalf("adoptExistingDir() = %q, which is not on disk: %v", result, err)
			}

			entries, err := os.ReadDir("Album")
			if err != nil {
				t.Fatalf("failed to read Album: %v", err)
			}
			if len(entries) != 1 || entries[0].Name() != nfcGame {
				t.Fatalf("entries = %v, want single NFC directory %q", entries, nfcGame)
			}
		})
	}
}

func TestFileManager_moveFile(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src", "capture.jpg")
	dst := filepath.Join(base, "dst", "Fotos", "capture.jpg")

	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.WriteFile(src, []byte("switch2-capture"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	manager := NewFileManager(Config{})
	if err := manager.moveFile(src, dst); err != nil {
		t.Fatalf("moveFile() error: %v", err)
	}

	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source file still exists after move")
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != "switch2-capture" {
		t.Errorf("dst content = %q, want %q", got, "switch2-capture")
	}
}

func TestFilesEqualSHA1(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.bin")
	b := filepath.Join(dir, "b.bin")
	c := filepath.Join(dir, "c.bin")
	d := filepath.Join(dir, "d.bin")

	_ = os.WriteFile(a, []byte("hello"), 0o644)
	_ = os.WriteFile(b, []byte("hello"), 0o644)
	_ = os.WriteFile(c, []byte("world"), 0o644)
	_ = os.WriteFile(d, []byte("longer"), 0o644)

	if eq, err := filesEqualSHA1(a, b); err != nil || !eq {
		t.Errorf("filesEqualSHA1(a, b) = (%t, %v), want (true, nil)", eq, err)
	}
	if eq, err := filesEqualSHA1(a, c); err != nil || eq {
		t.Errorf("filesEqualSHA1(a, c) = (%t, %v), want (false, nil)", eq, err)
	}
	if eq, err := filesEqualSHA1(a, d); err != nil || eq {
		t.Errorf("filesEqualSHA1(a, d) = (%t, %v), want (false, nil)", eq, err)
	}
}
