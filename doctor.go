package gamesscreenshotmanager

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Requirement describes an optional or required external program.
type Requirement struct {
	Binary      string
	Package     string
	Reason      string
	Optional    bool
	Degradation string
}

// CheckStatus is the outcome of one check.
type CheckStatus string

const (
	CheckOK   CheckStatus = "ok"
	CheckWarn CheckStatus = "warn"
	CheckFail CheckStatus = "fail"
)

const (
	scopeConfig       = "config"
	scopeAlbum        = "album"
	scopeGallery      = "gallery"
	scopeDependencies = "dependencies"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
)

type painter bool

func (p painter) paint(text string, codes ...string) string {
	if !p || len(codes) == 0 {
		return text
	}

	return strings.Join(codes, "") + text + ansiReset
}

func statusColor(status CheckStatus) string {
	switch status {
	case CheckOK:
		return ansiGreen
	case CheckWarn:
		return ansiYellow
	default:
		return ansiRed
	}
}

func takesColor(w io.Writer) bool {
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}

	file, ok := w.(*os.File)
	if !ok {
		return false
	}

	info, err := file.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

// CheckResult is one line of the doctor report.
type CheckResult struct {
	Scope  string
	Name   string
	Status CheckStatus
	Detail string
	Remedy string
}

// lookPath finds a program on the system. It is a var so tests can stub it.
var lookPath = exec.LookPath

// RunDoctor checks the configuration, album directory, GameID catalog, gallery
// settings, and external dependencies without modifying anything on disk.
func RunDoctor(config *Config, configPath string) []CheckResult {
	results := []CheckResult{{
		Scope:  scopeConfig,
		Name:   "config file",
		Status: CheckOK,
		Detail: configPath,
	}}

	albumCheck, albumOK := checkAlbumPath(config)
	results = append(results, albumCheck)

	if strings.TrimSpace(config.GameIDsPath) != "" {
		results = append(results, checkGameIDsPath(config))
	}

	results = append(results, checkAlbum(config, albumOK)...)
	results = append(results, checkGallery(config)...)

	if config.Gallery.Create {
		builder, err := NewGalleryBuilder(*config)
		if err != nil {
			results = append(results, CheckResult{
				Scope:  scopeGallery,
				Name:   "gallery",
				Status: CheckFail,
				Detail: err.Error(),
			})
		} else {
			results = append(results, checkRequirements(builder.Requirements())...)
		}
	}

	return results
}

func checkAlbumPath(config *Config) (CheckResult, bool) {
	raw := strings.TrimSpace(config.AlbumPath)
	if raw == "" {
		return CheckResult{
			Scope:  scopeConfig,
			Name:   "album_path",
			Status: CheckFail,
			Detail: "not configured",
			Remedy: "Set album_path in config.toml to your Nintendo Switch 2 Album folder.",
		}, false
	}

	path := filepath.Clean(expandUser(raw))
	info, err := os.Stat(path)
	if err != nil {
		return CheckResult{
			Scope:  scopeConfig,
			Name:   "album_path",
			Status: CheckFail,
			Detail: "missing: " + path,
			Remedy: "Copy your Nintendo Switch 2 Album folder there or update album_path.",
		}, false
	}

	if !info.IsDir() {
		return CheckResult{
			Scope:  scopeConfig,
			Name:   "album_path",
			Status: CheckFail,
			Detail: path + " is a file, not a folder",
			Remedy: "Point album_path at a directory.",
		}, false
	}

	return CheckResult{
		Scope:  scopeConfig,
		Name:   "album_path",
		Status: CheckOK,
		Detail: path,
	}, true
}

func checkGameIDsPath(config *Config) CheckResult {
	path := filepath.Clean(expandUser(config.GameIDsPath))
	data, err := os.ReadFile(path)
	if err != nil {
		return CheckResult{
			Scope:  scopeConfig,
			Name:   "game_ids_path",
			Status: CheckFail,
			Detail: "cannot read " + path,
			Remedy: "Check game_ids_path or remove it to use the embedded database only.",
		}
	}

	parsed, err := parseGameIDsMap(data)
	if err != nil {
		return CheckResult{
			Scope:  scopeConfig,
			Name:   "game_ids_path",
			Status: CheckFail,
			Detail: "invalid JSON in " + path,
			Remedy: "Provide a valid JSON object mapping 32-hex GameIDs to game titles.",
		}
	}

	return CheckResult{
		Scope:  scopeConfig,
		Name:   "game_ids_path",
		Status: CheckOK,
		Detail: fmt.Sprintf("%s (%d entries)", path, len(parsed)),
	}
}

func checkAlbum(config *Config, albumOK bool) []CheckResult {
	var results []CheckResult

	catalog, err := LoadGameIDCatalog(config)
	if err != nil {
		results = append(results, CheckResult{
			Scope:  scopeAlbum,
			Name:   "game_ids",
			Status: CheckFail,
			Detail: err.Error(),
		})
		return results
	}

	results = append(results, CheckResult{
		Scope:  scopeAlbum,
		Name:   "game_ids",
		Status: CheckOK,
		Detail: fmt.Sprintf("%d known Game IDs loaded", catalog.TotalKnown()),
	})

	if !albumOK {
		return results
	}

	report, err := InspectAlbum(config)
	if err != nil {
		results = append(results, CheckResult{
			Scope:  scopeAlbum,
			Name:   "captures",
			Status: CheckFail,
			Detail: err.Error(),
		})
		return results
	}

	results = append(results, CheckResult{
		Scope:  scopeAlbum,
		Name:   "captures",
		Status: CheckOK,
		Detail: fmt.Sprintf("%d total (%d organized, %d pending move)", report.TotalCaptures, report.AlreadyOrganized, report.MovedCaptures),
	})

	if len(report.UnknownIDs) > 0 {
		ids := make([]string, 0, len(report.UnknownIDs))
		unknownTotal := 0
		for id, count := range report.UnknownIDs {
			ids = append(ids, id)
			unknownTotal += count
		}
		sort.Slice(ids, func(i, j int) bool {
			if report.UnknownIDs[ids[i]] != report.UnknownIDs[ids[j]] {
				return report.UnknownIDs[ids[i]] > report.UnknownIDs[ids[j]]
			}
			return ids[i] < ids[j]
		})

		limit := min(len(ids), 10)
		preview := make([]string, 0, limit)
		for _, id := range ids[:limit] {
			preview = append(preview, fmt.Sprintf("%s (%d)", id, report.UnknownIDs[id]))
		}
		extra := ""
		if len(ids) > limit {
			extra = fmt.Sprintf(" +%d more", len(ids)-limit)
		}

		results = append(results, CheckResult{
			Scope:  scopeAlbum,
			Name:   "unclassified",
			Status: CheckWarn,
			Detail: fmt.Sprintf("%d captures across %d unknown Game IDs: %s%s", unknownTotal, len(ids), strings.Join(preview, ", "), extra),
			Remedy: "Add unknown Game IDs under [games] in config.toml or update game_ids.json.",
		})
	}

	return results
}

func checkGallery(config *Config) []CheckResult {
	if !config.Gallery.Create {
		return []CheckResult{{
			Scope:  scopeGallery,
			Name:   "create",
			Status: CheckOK,
			Detail: "off, so no page is written",
		}}
	}

	results := []CheckResult{{
		Scope:  scopeGallery,
		Name:   "create",
		Status: CheckOK,
		Detail: "on, folder " + config.Gallery.FolderName,
	}}

	if strings.TrimSpace(config.Gallery.CoversPath) != "" {
		path := filepath.Clean(expandUser(config.Gallery.CoversPath))
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			results = append(results, CheckResult{
				Scope:  scopeGallery,
				Name:   "covers_path",
				Status: CheckFail,
				Detail: "missing or not a folder: " + path,
				Remedy: "Point gallery.covers_path at an existing folder or leave it empty.",
			})
		} else {
			results = append(results, CheckResult{
				Scope:  scopeGallery,
				Name:   "covers_path",
				Status: CheckOK,
				Detail: path,
			})
		}
	}

	if strings.TrimSpace(config.Gallery.DefaultCover) != "" {
		path := filepath.Clean(expandUser(config.Gallery.DefaultCover))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || !isValidCoverExt(filepath.Ext(path)) {
			results = append(results, CheckResult{
				Scope:  scopeGallery,
				Name:   "default_cover",
				Status: CheckFail,
				Detail: "missing or invalid image file: " + path,
				Remedy: "Point gallery.default_cover at a .png/.jpg/.jpeg/.webp file or leave it empty.",
			})
		} else {
			results = append(results, CheckResult{
				Scope:  scopeGallery,
				Name:   "default_cover",
				Status: CheckOK,
				Detail: path,
			})
		}
	}

	return results
}

func checkRequirements(reqs []Requirement) []CheckResult {
	sort.Slice(reqs, func(i, j int) bool {
		return reqs[i].Binary < reqs[j].Binary
	})

	results := make([]CheckResult, 0, len(reqs))
	for _, req := range reqs {
		result := CheckResult{
			Scope:  scopeDependencies,
			Name:   req.Binary,
			Status: CheckOK,
			Remedy: "wanted by gallery (" + req.Reason + ")",
		}

		path, err := lookPath(req.Binary)
		if err == nil {
			result.Detail = path
			results = append(results, result)
			continue
		}

		result.Status = CheckFail
		if req.Optional {
			result.Status = CheckWarn
		}
		result.Detail = "not found in PATH"
		result.Remedy = fmt.Sprintf("Install the %s package. It is wanted by gallery (%s).", req.Package, req.Reason)
		if req.Optional && req.Degradation != "" {
			result.Remedy += " Without it, " + req.Degradation + "."
		}
		results = append(results, result)
	}

	return results
}

// PrintChecks writes the doctor report to w.
func PrintChecks(w io.Writer, results []CheckResult) {
	printChecks(w, results, painter(takesColor(w)))
}

func printChecks(w io.Writer, results []CheckResult, colors painter) {
	sections := []struct {
		scope string
		title string
	}{
		{scopeConfig, "Configuration"},
		{scopeAlbum, "Album"},
		{scopeGallery, "Gallery"},
		{scopeDependencies, "Dependencies"},
	}

	for _, section := range sections {
		lines := resultsFor(results, section.scope)
		if len(lines) == 0 {
			continue
		}

		fmt.Fprintf(w, "%s\n", colors.paint(section.title, ansiBold))

		for _, line := range lines {
			status := colors.paint(fmt.Sprintf("%-4s", line.Status), ansiBold, statusColor(line.Status))
			name := colors.paint(fmt.Sprintf("%-18s", line.Name), ansiBold)

			fmt.Fprintf(w, "  %s  %s %s\n", status, name, line.Detail)

			if line.Remedy != "" {
				fmt.Fprintf(w, "  %-4s  %-18s %s\n", "", "", line.Remedy)
			}
		}

		fmt.Fprintln(w)
	}

	problems := CountProblems(results)
	if problems == 0 {
		fmt.Fprintln(w, colors.paint("No problems found.", ansiBold, ansiGreen))
		return
	}

	summary := fmt.Sprintf("%d problems found.", problems)
	if problems == 1 {
		summary = "1 problem found."
	}

	color := ansiYellow
	if HasFailure(results) {
		color = ansiRed
	}

	fmt.Fprintln(w, colors.paint(summary, ansiBold, color))
}

func resultsFor(results []CheckResult, scope string) []CheckResult {
	var lines []CheckResult
	for _, result := range results {
		if result.Scope == scope {
			lines = append(lines, result)
		}
	}
	return lines
}

func CountProblems(results []CheckResult) int {
	problems := 0
	for _, result := range results {
		if result.Status != CheckOK {
			problems++
		}
	}
	return problems
}

func CountFailures(results []CheckResult) int {
	failures := 0
	for _, result := range results {
		if result.Status == CheckFail {
			failures++
		}
	}
	return failures
}

func HasFailure(results []CheckResult) bool {
	return CountFailures(results) > 0
}
