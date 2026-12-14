package gamesscreenshotmanager

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeGameID(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"71C5CA031243C6E610F4DA12353CB73B", "71C5CA031243C6E610F4DA12353CB73B", true},
		{"71c5ca031243c6e610f4da12353cb73b", "71C5CA031243C6E610F4DA12353CB73B", true},
		{"71C5CA031243C6E610F4DA12353CB73BL", "71C5CA031243C6E610F4DA12353CB73B", true},
		{"5b6b09d4c1115282f7a4dd81e1281631l", "5B6B09D4C1115282F7A4DD81E1281631", true},
		{"  4E3C1F870D1997912EA61E1657E1AE11  ", "4E3C1F870D1997912EA61E1657E1AE11", true},
		{"71C5CA031243C6E610F4DA12353CB73", "", false},
		{"71C5CA031243C6E610F4DA12353CB73BX", "", false},
		{"ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ", "", false},
		{"", "", false},
	}

	for _, tc := range cases {
		got, ok := NormalizeGameID(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("NormalizeGameID(%q) = (%q, %t), want (%q, %t)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestParseSwitchCapture(t *testing.T) {
	cases := []struct {
		name     string
		wantOK   bool
		wantKind MediaKind
		wantID   string
		wantSw2  bool
		wantTime string
	}{
		{
			name:     "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4",
			wantOK:   true,
			wantKind: MediaKindClip,
			wantID:   "C7AB5EB5BC593814C18959860F3600AE",
			wantSw2:  true,
			wantTime: "2026111713323000",
		},
		{
			name:     "2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4",
			wantOK:   true,
			wantKind: MediaKindClip,
			wantID:   "71C5CA031243C6E610F4DA12353CB73B",
			wantSw2:  true,
			wantTime: "2026101112010300",
		},
		{
			name:     "2026100220594200-4E3C1F870D1997912EA61E1657E1AE11.mp4",
			wantOK:   true,
			wantKind: MediaKindClip,
			wantID:   "4E3C1F870D1997912EA61E1657E1AE11",
			wantSw2:  false,
			wantTime: "2026100220594200",
		},
		{
			name:     "2025111916181400-52b91dff5b176b89ee8cb146cacd8258l.JPG",
			wantOK:   true,
			wantKind: MediaKindScreenshot,
			wantID:   "52B91DFF5B176B89EE8CB146CACD8258",
			wantSw2:  true,
			wantTime: "2025111916181400",
		},
		{name: "2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg.thumb.jpg", wantOK: false},
		{name: "2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4.metadata.json", wantOK: false},
		{name: "2025060720031600_s.jpg", wantOK: false},
		{name: "cover.png", wantOK: false},
		{name: "index.html", wantOK: false},
		{name: "20261117133230-C7AB5EB5BC593814C18959860F3600AEL.mp4", wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseSwitchCapture(tc.name)
			if ok != tc.wantOK {
				t.Fatalf("ParseSwitchCapture(%q) ok = %t, want %t", tc.name, ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.Kind != tc.wantKind || got.GameID != tc.wantID || got.IsSwitch2 != tc.wantSw2 || got.Timestamp != tc.wantTime || got.OriginalName != tc.name {
				t.Errorf("ParseSwitchCapture(%q) = %+v", tc.name, got)
			}
		})
	}
}

func TestSanitizeFolderName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Xenoblade Chronicles 2", "Xenoblade Chronicles 2"},
		{"Zelda: Tears of the Kingdom", "Zelda - Tears of the Kingdom"},
		{"We should talk.", "We should talk"},
		{"What? / Why* \"Test\" <1> | 2", "What - Why Test 1 - 2"},
		{"Poke\u0301mon Legends: Z-A", "Pok\u00e9mon Legends - Z-A"},
	}

	for _, tc := range cases {
		if got := SanitizeFolderName(tc.in); got != tc.want {
			t.Errorf("SanitizeFolderName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoadGameIDCatalog(t *testing.T) {
	extPath := filepath.Join(t.TempDir(), "custom_ids.json")
	if err := os.WriteFile(extPath, []byte(`{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": "Custom External Game"}`), 0o644); err != nil {
		t.Fatalf("failed to write external json: %v", err)
	}

	cfg := &Config{
		GameIDsPath: extPath,
		Games: map[string]string{
			"71C5CA031243C6E610F4DA12353CB73BL": "Mi Xenoblade 2",
		},
	}

	catalog, err := LoadGameIDCatalog(cfg)
	if err != nil {
		t.Fatalf("LoadGameIDCatalog() returned error: %v", err)
	}

	if title, ok := catalog.LookupOverride("71C5CA031243C6E610F4DA12353CB73B"); !ok || title != "Mi Xenoblade 2" {
		t.Errorf("LookupOverride() = (%q, %t), want (\"Mi Xenoblade 2\", true)", title, ok)
	}

	if title, ok := catalog.LookupDatabase("5B6B09D4C1115282F7A4DD81E1281631"); !ok || title != "Donkey Kong - Bananza" {
		t.Errorf("LookupDatabase(DK Bananza) = (%q, %t), want (\"Donkey Kong - Bananza\", true)", title, ok)
	}

	if title, ok := catalog.LookupDatabase("C7AB5EB5BC593814C18959860F3600AE"); !ok || title != "The Legend of Zelda - Ocarina of Time" {
		t.Errorf("LookupDatabase(OOT) = (%q, %t)", title, ok)
	}

	if title, ok := catalog.LookupDatabase("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"); !ok || title != "Custom External Game" {
		t.Errorf("LookupDatabase(external) = (%q, %t)", title, ok)
	}

	if catalog.TotalKnown() < 680 {
		t.Errorf("TotalKnown() = %d, expected >= 680 entries", catalog.TotalKnown())
	}
}
