package gamesscreenshotmanager

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed game_ids.json
var embeddedGameIDsJSON []byte

// MediaKind identifies whether a Switch capture is a screenshot or a video clip.
type MediaKind string

const (
	MediaKindScreenshot MediaKind = "screenshot"
	MediaKindClip       MediaKind = "clip"

	PhotosFolderName = "Fotos"
	VideosFolderName = "Videos"
)

// SwitchCapture holds the parsed metadata extracted from a Nintendo Switch /
// Nintendo Switch 2 SD card capture filename.
type SwitchCapture struct {
	OriginalName string
	Timestamp    string
	GameID       string
	IsSwitch2    bool
	Kind         MediaKind
}

// MediaSubfolder returns the target folder name ("Fotos" or "Videos") for this capture.
func (c SwitchCapture) MediaSubfolder() string {
	if c.Kind == MediaKindClip {
		return VideosFolderName
	}

	return PhotosFolderName
}

// NormalizeGameID normalizes a 32-character hexadecimal Switch game ID (and
// accepts the 33-character Switch 2 form ending with 'L', stripping the 'L').
func NormalizeGameID(raw string) (string, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) == 33 && strings.HasSuffix(s, "L") {
		s = s[:32]
	}

	if len(s) != 32 {
		return "", false
	}

	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return "", false
		}
	}

	return s, true
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'F')
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// ParseSwitchCapture parses filenames in the Nintendo Switch / Switch 2 SD
// format: YYYYMMDDHHMMSSII-<32-hex-GameID>[L].(jpg|mp4).
func ParseSwitchCapture(filename string) (SwitchCapture, bool) {
	ext := filepath.Ext(filename)
	var kind MediaKind
	switch strings.ToLower(ext) {
	case ".jpg":
		kind = MediaKindScreenshot
	case ".mp4":
		kind = MediaKindClip
	default:
		return SwitchCapture{}, false
	}

	base := strings.TrimSuffix(filename, ext)
	timestamp, rawID, ok := strings.Cut(base, "-")
	if !ok || strings.Contains(rawID, "-") {
		return SwitchCapture{}, false
	}

	if len(timestamp) != 16 {
		return SwitchCapture{}, false
	}
	for i := 0; i < len(timestamp); i++ {
		if !isASCIIDigit(timestamp[i]) {
			return SwitchCapture{}, false
		}
	}

	isSwitch2 := len(rawID) == 33 && (rawID[32] == 'L' || rawID[32] == 'l')
	gameID, ok := NormalizeGameID(rawID)
	if !ok {
		return SwitchCapture{}, false
	}

	return SwitchCapture{
		OriginalName: filename,
		Timestamp:    timestamp,
		GameID:       gameID,
		IsSwitch2:    isSwitch2,
		Kind:         kind,
	}, true
}

// SanitizeFolderName converts a game title into a valid NFC-normalized folder
// name safe for Windows, macOS, and Linux filesystems.
func SanitizeFolderName(name string) string {
	nfc := normalizeName(name)
	var b strings.Builder
	b.Grow(len(nfc))

	prevSpace := false
	writeSpace := func() {
		if !prevSpace {
			b.WriteByte(' ')
			prevSpace = true
		}
	}

	for _, r := range nfc {
		switch {
		case r < 0x20:
			continue
		case r == ':':
			if !prevSpace {
				b.WriteByte(' ')
			}
			b.WriteByte('-')
			prevSpace = false
		case r == '/' || r == '\\' || r == '|':
			b.WriteByte('-')
			prevSpace = false
		case r == '<' || r == '>' || r == '"' || r == '?' || r == '*':
			continue
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			writeSpace()
		default:
			b.WriteRune(r)
			prevSpace = false
		}
	}

	return strings.TrimRight(strings.TrimLeft(b.String(), " "), ". ")
}

// GameIDCatalog resolves 32-hex Switch Game IDs against config overrides,
// optional external JSON, and the embedded game_ids.json database.
type GameIDCatalog struct {
	overrides map[string]string
	external  map[string]string
	embedded  map[string]string
}

// LoadGameIDCatalog parses the embedded game_ids.json, any configured external
// game_ids_path JSON file, and the [games] overrides in config.
func LoadGameIDCatalog(config *Config) (*GameIDCatalog, error) {
	embedded, err := parseGameIDsMap(embeddedGameIDsJSON)
	if err != nil {
		return nil, fmt.Errorf("failed to parse embedded game_ids.json: %w", err)
	}

	external := make(map[string]string)
	if config != nil && strings.TrimSpace(config.GameIDsPath) != "" {
		extPath := expandUser(config.GameIDsPath)
		data, err := os.ReadFile(extPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read game_ids_path %q: %w", extPath, err)
		}
		external, err = parseGameIDsMap(data)
		if err != nil {
			return nil, fmt.Errorf("failed to parse game_ids_path %q: %w", extPath, err)
		}
	}

	overrides := make(map[string]string)
	if config != nil {
		for rawID, title := range config.Games {
			if id, ok := NormalizeGameID(rawID); ok && strings.TrimSpace(title) != "" {
				overrides[id] = strings.TrimSpace(title)
			}
		}
	}

	return &GameIDCatalog{
		overrides: overrides,
		external:  external,
		embedded:  embedded,
	}, nil
}

func parseGameIDsMap(data []byte) (map[string]string, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}

	normalized := make(map[string]string, len(raw))
	for key, title := range raw {
		id, ok := NormalizeGameID(key)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(title)
		if trimmed != "" {
			normalized[id] = trimmed
		}
	}

	return normalized, nil
}

// LookupOverride returns a user-configured title from [games] in config.toml.
func (c *GameIDCatalog) LookupOverride(gameID string) (string, bool) {
	id, ok := NormalizeGameID(gameID)
	if !ok {
		return "", false
	}

	title, found := c.overrides[id]
	return title, found
}

// LookupDatabase returns a title from external game_ids_path (if configured)
// or the embedded game_ids.json database.
func (c *GameIDCatalog) LookupDatabase(gameID string) (string, bool) {
	id, ok := NormalizeGameID(gameID)
	if !ok {
		return "", false
	}

	if title, found := c.external[id]; found {
		return title, true
	}

	title, found := c.embedded[id]
	return title, found
}

// TotalKnown returns the number of unique normalized Game IDs known across all
// catalog sources.
func (c *GameIDCatalog) TotalKnown() int {
	seen := make(map[string]struct{}, len(c.embedded)+len(c.external)+len(c.overrides))
	for id := range c.embedded {
		seen[id] = struct{}{}
	}
	for id := range c.external {
		seen[id] = struct{}{}
	}
	for id := range c.overrides {
		seen[id] = struct{}{}
	}
	return len(seen)
}
