package gamesscreenshotmanager

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lmittmann/tint"
)

var levelMap = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// cliArgs is what one command line asks for.
type cliArgs struct {
	doctor           bool
	cover            bool
	reloadCovers     bool
	update           bool
	onlyOrganize     bool
	onlyHTML         bool
	rebuildHTML      bool
	coverGame        string
	coverPath        string
	overwriteCover   bool
	configPath       string
	onlyBuildGallery bool
	dryRun           bool
	logLevel         string
}

// parseArgs reads one command line.
//
// Subcommands ("doctor", "cover", "reload-covers", "update", "sort", "organize",
// "refresh-html", "rebuild-html") are accepted either before the flags or after
// them, while preserving flag values like "-config doctor".
func parseArgs(args []string) (cliArgs, error) {
	parsed := cliArgs{}

	if len(args) > 0 {
		switch args[0] {
		case "doctor":
			parsed.doctor = true
			args = args[1:]
		case "cover":
			parsed.cover = true
			args = args[1:]
		case "reload-covers":
			parsed.reloadCovers = true
			args = args[1:]
		case "update":
			parsed.update = true
			args = args[1:]
		case "sort", "organize":
			parsed.onlyOrganize = true
			args = args[1:]
		case "refresh-html":
			parsed.onlyHTML = true
			args = args[1:]
		case "rebuild-html":
			parsed.rebuildHTML = true
			args = args[1:]
		}
	}

	flags := flag.NewFlagSet("games-screenshot-manager", flag.ContinueOnError)
	flags.StringVar(&parsed.configPath, "config", "", "Path to the configuration file")
	flags.BoolVar(&parsed.onlyBuildGallery, "only-build-gallery", false, "Only build the gallery without organizing files")
	flags.BoolVar(&parsed.onlyOrganize, "only-organize", parsed.onlyOrganize, "Only sort/organize captures without building or updating the gallery")
	flags.BoolVar(&parsed.onlyHTML, "only-html", parsed.onlyHTML, "Rewrite only the index.html pages without organizing files or generating thumbnails")
	flags.BoolVar(&parsed.rebuildHTML, "rebuild-html", parsed.rebuildHTML, "Delete all existing index.html files and regenerate gallery HTML without recreating thumbnails or JSON sidecars")
	flags.BoolVar(&parsed.reloadCovers, "reload-covers", parsed.reloadCovers, "Scan every Galeria folder for cover.* files and refresh gallery HTML")
	flags.BoolVar(&parsed.update, "update", parsed.update, "Incrementally update organized files, thumbnails, and gallery pages")
	flags.BoolVar(&parsed.dryRun, "dry-run", false, "Dry run mode")
	flags.BoolVar(&parsed.overwriteCover, "overwrite", false, "Overwrite existing cover when running cover or reload-covers")
	flags.StringVar(&parsed.logLevel, "log", "info", "Log level")

	if err := flags.Parse(args); err != nil {
		return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
	}

	remaining := flags.Args()
	if !parsed.doctor && !parsed.cover && !parsed.reloadCovers && !parsed.update && !parsed.onlyOrganize && !parsed.onlyHTML && !parsed.rebuildHTML && len(remaining) > 0 {
		switch remaining[0] {
		case "doctor":
			parsed.doctor = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "cover":
			parsed.cover = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "reload-covers":
			parsed.reloadCovers = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "update":
			parsed.update = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "sort", "organize":
			parsed.onlyOrganize = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "refresh-html":
			parsed.onlyHTML = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		case "rebuild-html":
			parsed.rebuildHTML = true
			if err := flags.Parse(remaining[1:]); err != nil {
				return parsed, fmt.Errorf("failed to parse the arguments: %w", err)
			}
			remaining = flags.Args()
		}
	}

	switch {
	case parsed.doctor, parsed.reloadCovers, parsed.update, parsed.onlyOrganize, parsed.onlyHTML, parsed.rebuildHTML:
		if len(remaining) > 0 {
			return parsed, fmt.Errorf("unknown argument: %s", strings.Join(remaining, " "))
		}
	case parsed.cover:
		if len(remaining) < 2 {
			return parsed, fmt.Errorf("cover subcommand requires <game> and <image_path>")
		}
		if len(remaining) > 2 {
			return parsed, fmt.Errorf("unknown argument: %s", strings.Join(remaining[2:], " "))
		}
		parsed.coverGame = remaining[0]
		parsed.coverPath = remaining[1]
	default:
		if len(remaining) > 0 {
			return parsed, fmt.Errorf("unknown argument: %s", strings.Join(remaining, " "))
		}
	}

	if parsed.onlyOrganize && parsed.onlyBuildGallery {
		return parsed, fmt.Errorf("cannot combine -only-organize/sort with -only-build-gallery")
	}
	if parsed.onlyOrganize && parsed.onlyHTML {
		return parsed, fmt.Errorf("cannot combine -only-organize/sort with -only-html/refresh-html")
	}
	if parsed.onlyOrganize && parsed.rebuildHTML {
		return parsed, fmt.Errorf("cannot combine -only-organize/sort with -rebuild-html/rebuild-html")
	}
	if parsed.onlyHTML && parsed.rebuildHTML {
		return parsed, fmt.Errorf("cannot combine -only-html/refresh-html with -rebuild-html/rebuild-html")
	}

	if _, ok := levelMap[parsed.logLevel]; !ok {
		return parsed, fmt.Errorf("invalid log level: %s", parsed.logLevel)
	}

	return parsed, nil
}

// resolveDefaultConfigPath returns the config.toml path to use when -config is
// omitted: current working directory first, then next to the executable, then
// the user's OS config directory.
func resolveDefaultConfigPath() (string, error) {
	if info, err := os.Stat("config.toml"); err == nil && info.Mode().IsRegular() {
		return "config.toml", nil
	}

	if exePath, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exePath), "config.toml")
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}

	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get user config directory: %w", err)
	}

	return filepath.Join(userConfigDir, "games-screenshot-manager", "config.toml"), nil
}

// RunCLI starts the command line interface.
func RunCLI() error {
	args, err := parseArgs(os.Args[1:])
	if err != nil {
		return err
	}

	configPath := args.configPath
	if configPath == "" {
		var resolveErr error
		configPath, resolveErr = resolveDefaultConfigPath()
		if resolveErr != nil {
			return resolveErr
		}
	}

	slog.SetDefault(slog.New(
		tint.NewHandler(os.Stdout, &tint.Options{
			Level:      levelMap[args.logLevel],
			TimeFormat: time.Kitchen,
			NoColor:    !takesColor(os.Stdout),
		}),
	))

	config, err := NewConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	config.DryRun = args.dryRun

	if args.doctor {
		results := RunDoctor(config, configPath)
		PrintChecks(os.Stdout, results)

		if HasFailure(results) {
			return fmt.Errorf("the doctor found %d failed checks", CountFailures(results))
		}

		return nil
	}

	if args.dryRun {
		slog.Info("dry run is enabled, no changes will be made to the files in the system")
	}

	if args.cover {
		destPath, skipped, err := SetGameCover(*config, args.coverGame, args.coverPath, args.overwriteCover)
		if err != nil {
			return err
		}
		if skipped {
			slog.Info("cover already exists, skipping (use -overwrite to replace)", slog.String("path", destPath))
			return nil
		}

		slog.Info("cover added", slog.String("path", destPath))
		if config.Gallery.Create && !config.DryRun {
			builder, err := NewGalleryBuilder(*config)
			if err != nil {
				return fmt.Errorf("failed to create gallery builder: %w", err)
			}
			builder.SkipThumbnails = true
			if _, err := builder.Build(); err != nil {
				return fmt.Errorf("failed to rebuild gallery: %w", err)
			}
		}
		slog.Info("done")
		return nil
	}

	if args.reloadCovers {
		report, err := ReloadAllCovers(*config, args.overwriteCover)
		if err != nil {
			return err
		}

		slog.Info(
			"covers reloaded",
			slog.Int("games_scanned", report.GamesScanned),
			slog.Int("covers_active", report.CoversFound),
			slog.Int("covers_adopted", report.CoversAdopted),
			slog.Int("covers_copied_from_config", report.CoversCopied),
			slog.Int("without_custom_cover", len(report.WithoutCover)),
		)
		if len(report.WithoutCover) > 0 {
			slog.Info("games using thumbnail preview (no custom cover.*)", slog.String("games", strings.Join(report.WithoutCover, ", ")))
		}
		slog.Info("done")
		return nil
	}

	if args.onlyHTML {
		builder, err := NewGalleryBuilder(*config)
		if err != nil {
			return fmt.Errorf("failed to create gallery builder: %w", err)
		}
		builder.SkipThumbnails = true

		if _, err := builder.Build(); err != nil {
			return fmt.Errorf("failed to refresh gallery html: %w", err)
		}

		slog.Info(
			"gallery html refreshed",
			slog.Int("games", builder.Stats.GamesTotal),
			slog.Int("pages_updated", builder.Stats.PagesUpdated),
			slog.Int("pages_unchanged", builder.Stats.PagesUnchanged),
		)
		slog.Info("done")
		return nil
	}

	if args.rebuildHTML {
		report, err := RebuildGalleryHTML(*config)
		if err != nil {
			return fmt.Errorf("failed to rebuild gallery html: %w", err)
		}

		slog.Info(
			"gallery html rebuilt",
			slog.Int("deleted_files", report.DeletedFiles),
			slog.Int("games", report.GamesTotal),
			slog.Int("pages_updated", report.PagesUpdated),
			slog.Int("pages_unchanged", report.PagesUnchanged),
		)
		slog.Info("done")
		return nil
	}

	if !args.onlyBuildGallery {
		report, err := OrganizeAlbum(config)
		if err != nil {
			return fmt.Errorf("failed to organize album: %w", err)
		}

		slog.Info(
			"album organized",
			slog.Int("games", report.GamesCount),
			slog.Int("captures", report.TotalCaptures),
			slog.Int("moved", report.MovedCaptures),
			slog.Int("already_organized", report.AlreadyOrganized),
			slog.Int("duplicates_removed", report.DuplicatesRemoved),
			slog.Int("sidecars_migrated", report.SidecarsMigrated),
			slog.Int("unknown_game_ids", len(report.UnknownIDs)),
		)

		if len(report.UnknownIDs) > 0 {
			ids := make([]string, 0, len(report.UnknownIDs))
			for id := range report.UnknownIDs {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				slog.Warn("unclassified game ID (add under [games] in config.toml)", slog.String("game_id", id), slog.Int("captures", report.UnknownIDs[id]))
			}
		}
	}

	if !args.onlyOrganize && (config.Gallery.Create || args.onlyBuildGallery || args.update) {
		builder, err := NewGalleryBuilder(*config)
		if err != nil {
			return fmt.Errorf("failed to create gallery builder: %w", err)
		}

		if _, err := builder.Build(); err != nil {
			return fmt.Errorf("failed to build gallery: %w", err)
		}

		slog.Info(
			"gallery updated",
			slog.Int("games", builder.Stats.GamesTotal),
			slog.Int("thumbnails_generated", builder.Stats.ThumbnailsGenerated),
			slog.Int("thumbnails_cached", builder.Stats.ThumbnailsCached),
			slog.Int("orphan_sidecars_removed", builder.Stats.OrphanSidecarsRemoved),
			slog.Int("empty_galleries_cleaned", builder.Stats.EmptyGalleriesCleaned),
			slog.Int("pages_updated", builder.Stats.PagesUpdated),
			slog.Int("pages_unchanged", builder.Stats.PagesUnchanged),
		)
	}

	slog.Info("done")

	return nil
}
