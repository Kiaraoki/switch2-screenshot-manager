package gamesscreenshotmanager

import (
	"strings"
	"testing"
)

func TestParseArgs_FindsTheDoctorSubcommand(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"on its own", []string{"doctor"}},
		{"before the flags", []string{"doctor", "-config", "./config.toml"}},
		{"after the flags", []string{"-config", "./config.toml", "doctor"}},
		{"after a boolean flag", []string{"-dry-run", "doctor"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			parsed, err := parseArgs(testCase.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) returned an error: %v", testCase.args, err)
			}

			if !parsed.doctor {
				t.Errorf("parseArgs(%q) did not find the doctor subcommand", testCase.args)
			}
		})
	}
}

func TestParseArgs_FindsTheCoverSubcommand(t *testing.T) {
	cases := []struct {
		name          string
		args          []string
		wantOverwrite bool
	}{
		{"basic", []string{"cover", "Xenoblade Chronicles 2", "xc2.png"}, false},
		{"with flags before and after", []string{"-config", "c.toml", "cover", "-overwrite", "Xenoblade Chronicles 2", "xc2.png"}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) returned error: %v", tc.args, err)
			}
			if !parsed.cover {
				t.Fatalf("expected parsed.cover = true")
			}
			if parsed.coverGame != "Xenoblade Chronicles 2" || parsed.coverPath != "xc2.png" {
				t.Errorf("cover args = (%q, %q)", parsed.coverGame, parsed.coverPath)
			}
			if parsed.overwriteCover != tc.wantOverwrite {
				t.Errorf("overwriteCover = %t, want %t", parsed.overwriteCover, tc.wantOverwrite)
			}
		})
	}
}

func TestParseArgs_CoverRequiresTwoArguments(t *testing.T) {
	if _, err := parseArgs([]string{"cover", "Xenoblade Chronicles 2"}); err == nil {
		t.Fatalf("expected error when image path is missing")
	}
	if _, err := parseArgs([]string{"cover", "a", "b", "c"}); err == nil {
		t.Fatalf("expected error when extra argument is provided")
	}
}

func TestParseArgs_DefaultsToARun(t *testing.T) {
	parsed, err := parseArgs([]string{"-config", "./config.toml", "-dry-run"})
	if err != nil {
		t.Fatalf("parseArgs() returned an error: %v", err)
	}

	if parsed.doctor || parsed.cover || parsed.reloadCovers {
		t.Error("parseArgs() selected a subcommand without one")
	}

	if parsed.configPath != "./config.toml" {
		t.Errorf("configPath = %q, want %q", parsed.configPath, "./config.toml")
	}

	if !parsed.dryRun {
		t.Error("dryRun = false, want true")
	}
}

func TestParseArgs_FindsReloadCovers(t *testing.T) {
	cases := []struct {
		name          string
		args          []string
		wantOverwrite bool
	}{
		{"subcommand", []string{"reload-covers"}, false},
		{"subcommand after config with overwrite", []string{"-config", "c.toml", "reload-covers", "-overwrite"}, true},
		{"flag form", []string{"-config", "c.toml", "-reload-covers"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) error: %v", tc.args, err)
			}
			if !parsed.reloadCovers {
				t.Errorf("expected parsed.reloadCovers = true")
			}
			if parsed.overwriteCover != tc.wantOverwrite {
				t.Errorf("overwriteCover = %t, want %t", parsed.overwriteCover, tc.wantOverwrite)
			}
		})
	}

	if _, err := parseArgs([]string{"reload-covers", "extra"}); err == nil {
		t.Errorf("expected error for unexpected positional argument on reload-covers")
	}
}

func TestParseArgs_RefusesAnUnknownArgument(t *testing.T) {
	for _, args := range [][]string{
		{"doktor"},
		{"-config", "./config.toml", "doktor"},
		{"doctor", "extra"},
	} {
		_, err := parseArgs(args)
		if err == nil {
			t.Errorf("parseArgs(%q) returned no error, want the argument refused", args)
			continue
		}

		if !strings.Contains(err.Error(), "unknown argument") {
			t.Errorf("parseArgs(%q) error = %v, want it to name the unknown argument", args, err)
		}
	}
}

func TestParseArgs_KeepsDoctorAsAFlagValue(t *testing.T) {
	parsed, err := parseArgs([]string{"-config", "doctor"})
	if err != nil {
		t.Fatalf("parseArgs() returned an error: %v", err)
	}

	if parsed.doctor {
		t.Error("parseArgs() took a flag value as the subcommand")
	}

	if parsed.configPath != "doctor" {
		t.Errorf("configPath = %q, want %q", parsed.configPath, "doctor")
	}
}

func TestParseArgs_RefusesAnUnknownLogLevel(t *testing.T) {
	_, err := parseArgs([]string{"-log", "chatty"})
	if err == nil {
		t.Fatal("parseArgs() returned no error, want the log level refused")
	}

	if !strings.Contains(err.Error(), "invalid log level") {
		t.Errorf("parseArgs() error = %v, want it to report the log level", err)
	}
}

func TestParseArgs_Defaults(t *testing.T) {
	parsed, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("parseArgs() returned an error: %v", err)
	}

	want := cliArgs{logLevel: "info"}
	if parsed != want {
		t.Errorf("parseArgs(nil) = %+v, want %+v", parsed, want)
	}
}

func TestParseArgs_FindsUpdate(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantDryRun bool
	}{
		{"subcommand alone", []string{"update"}, false},
		{"subcommand with flags", []string{"-config", "c.toml", "update", "-dry-run"}, true},
		{"flag form", []string{"-config", "c.toml", "-update"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) error: %v", tc.args, err)
			}
			if !parsed.update {
				t.Errorf("expected parsed.update = true")
			}
			if parsed.dryRun != tc.wantDryRun {
				t.Errorf("dryRun = %t, want %t", parsed.dryRun, tc.wantDryRun)
			}
		})
	}

	if _, err := parseArgs([]string{"update", "extra"}); err == nil {
		t.Errorf("expected error for unexpected positional argument on update")
	}
}

func TestParseArgs_FindsSortAndOnlyOrganize(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantDryRun bool
	}{
		{"sort subcommand", []string{"sort"}, false},
		{"organize subcommand with flags", []string{"-config", "c.toml", "organize", "-dry-run"}, true},
		{"only-organize flag", []string{"-config", "c.toml", "-only-organize"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) error: %v", tc.args, err)
			}
			if !parsed.onlyOrganize {
				t.Errorf("expected parsed.onlyOrganize = true")
			}
			if parsed.dryRun != tc.wantDryRun {
				t.Errorf("dryRun = %t, want %t", parsed.dryRun, tc.wantDryRun)
			}
		})
	}

	if _, err := parseArgs([]string{"sort", "extra"}); err == nil {
		t.Errorf("expected error for unexpected positional argument on sort")
	}
	if _, err := parseArgs([]string{"-only-organize", "-only-build-gallery"}); err == nil {
		t.Errorf("expected error when combining -only-organize and -only-build-gallery")
	}
}

func TestParseArgs_FindsRefreshHTML(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantDryRun bool
	}{
		{"subcommand alone", []string{"refresh-html"}, false},
		{"subcommand with flags", []string{"-config", "c.toml", "refresh-html", "-dry-run"}, true},
		{"only-html flag", []string{"-config", "c.toml", "-only-html"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) error: %v", tc.args, err)
			}
			if !parsed.onlyHTML {
				t.Errorf("expected parsed.onlyHTML = true")
			}
			if parsed.dryRun != tc.wantDryRun {
				t.Errorf("dryRun = %t, want %t", parsed.dryRun, tc.wantDryRun)
			}
		})
	}

	if _, err := parseArgs([]string{"refresh-html", "extra"}); err == nil {
		t.Errorf("expected error for unexpected positional argument on refresh-html")
	}
	if _, err := parseArgs([]string{"-only-organize", "-only-html"}); err == nil {
		t.Errorf("expected error when combining -only-organize and -only-html")
	}
}

func TestParseArgs_FindsRebuildHTML(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantDryRun bool
	}{
		{"subcommand alone", []string{"rebuild-html"}, false},
		{"subcommand with flags", []string{"-config", "c.toml", "rebuild-html", "-dry-run"}, true},
		{"rebuild-html flag", []string{"-config", "c.toml", "-rebuild-html"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%q) error: %v", tc.args, err)
			}
			if !parsed.rebuildHTML {
				t.Errorf("expected parsed.rebuildHTML = true")
			}
			if parsed.dryRun != tc.wantDryRun {
				t.Errorf("dryRun = %t, want %t", parsed.dryRun, tc.wantDryRun)
			}
		})
	}

	if _, err := parseArgs([]string{"rebuild-html", "extra"}); err == nil {
		t.Errorf("expected error for unexpected positional argument on rebuild-html")
	}
	if _, err := parseArgs([]string{"-only-organize", "-rebuild-html"}); err == nil {
		t.Errorf("expected error when combining -only-organize and -rebuild-html")
	}
	if _, err := parseArgs([]string{"-only-html", "-rebuild-html"}); err == nil {
		t.Errorf("expected error when combining -only-html and -rebuild-html")
	}
}
