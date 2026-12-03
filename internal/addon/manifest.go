package addon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

var (
	// ErrInvalidManifest indicates that a manifest file is structurally invalid
	// or missing required fields.
	ErrInvalidManifest = errors.New("invalid manifest")

	// ErrInvalidScriptEntry indicates that a manifest's script module entry is
	// duplicated, empty, or resolves outside the pack root.
	ErrInvalidScriptEntry = errors.New("invalid script entry")
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// LoadManifest reads, parses, and validates a Minecraft Bedrock manifest.json
// file (format_version 1, 2, or 3). It strips a leading UTF-8 BOM and JSONC
// comments before unmarshaling.
func LoadManifest(manifestPath string) (Manifest, error) {
	if strings.TrimSpace(manifestPath) == "" {
		return Manifest{}, fmt.Errorf("manifest path must not be empty")
	}

	fullPath, err := filepath.Abs(manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("failed to resolve manifest path %q: %w", manifestPath, err)
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("failed to stat manifest file %q: %w", fullPath, err)
	}
	if info.IsDir() {
		return Manifest{}, fmt.Errorf("manifest path %q is a directory", fullPath)
	}

	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("failed to read manifest file %q: %w", fullPath, err)
	}

	cleaned := stripJSONComments(bytes.TrimPrefix(raw, utf8BOM))
	trimmed := bytes.TrimSpace(cleaned)
	if len(trimmed) == 0 {
		return Manifest{}, fmt.Errorf("failed to parse manifest file %q: %w: empty file", fullPath, ErrInvalidManifest)
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return Manifest{}, fmt.Errorf("failed to parse manifest file %q: %w: root value is null", fullPath, ErrInvalidManifest)
	}

	var manifest Manifest
	if err := json.Unmarshal(trimmed, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("failed to parse manifest file %q: %w", fullPath, err)
	}

	if err := manifest.Validate(); err != nil {
		return Manifest{}, fmt.Errorf("invalid manifest file %q: %w", fullPath, err)
	}

	return manifest, nil
}

// stripJSONComments removes JSONC single-line (//) and block (/* ... */)
// comments while preserving string literals and escape sequences. An unclosed
// block comment is left intact so json.Unmarshal reports a syntax error.
func stripJSONComments(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false

	for i := 0; i < len(data); {
		if inString {
			c := data[i]
			out = append(out, c)
			if c == '\\' && i+1 < len(data) {
				out = append(out, data[i+1])
				i += 2
				continue
			}
			if c == '"' {
				inString = false
			}
			i++
			continue
		}

		c := data[i]
		if c == '"' {
			inString = true
			out = append(out, c)
			i++
			continue
		}

		if c == '/' && i+1 < len(data) {
			next := data[i+1]
			if next == '/' {
				i += 2
				for i < len(data) && data[i] != '\n' && data[i] != '\r' {
					i++
				}
				continue
			}
			if next == '*' {
				closed := false
				j := i + 2
				for j+1 < len(data) {
					if data[j] == '*' && data[j+1] == '/' {
						i = j + 2
						closed = true
						break
					}
					j++
				}
				if closed {
					// Emit a space to avoid merging adjacent tokens (e.g. 1/*c*/2).
					out = append(out, ' ')
					continue
				}
				// Leave unclosed block comment intact so JSON parsing fails cleanly.
				out = append(out, data[i:]...)
				break
			}
		}

		out = append(out, c)
		i++
	}

	return out
}

// Manifest represents the root of a Minecraft Bedrock manifest.json file
// (format_version 1, 2, or 3).
type Manifest struct {
	// FormatVersion is the manifest schema version (1, 2, or 3).
	FormatVersion int `json:"format_version"`
	// Header holds pack-level metadata such as name, UUID, and version.
	Header Header `json:"header"`
	// Modules describes the content modules contained in the pack.
	Modules []Module `json:"modules,omitempty"`
	// Dependencies describes external pack or script module dependencies.
	Dependencies []Dependency `json:"dependencies,omitempty"`
	// Capabilities lists optional pack capabilities
	// (e.g. "chemistry", "editorExtension", "script_eval", "raytraced", "pbr").
	Capabilities []string `json:"capabilities,omitempty"`
	// Metadata holds optional pack metadata such as authors, license, and URL.
	Metadata *Metadata `json:"metadata,omitempty"`
	// Subpacks lists resource pack sub-packs that can be toggled individually.
	Subpacks []Subpack `json:"subpacks,omitempty"`
	// Settings lists player-configurable UI settings in display order.
	Settings []Setting `json:"settings,omitempty"`
}

// Validate checks that the manifest has a supported format_version and all
// required header and module fields. Failures wrap ErrInvalidManifest.
func (m Manifest) Validate() error {
	switch m.FormatVersion {
	case 1, 2, 3:
	default:
		return fmt.Errorf("%w: unsupported format_version %d (expected 1, 2, or 3)", ErrInvalidManifest, m.FormatVersion)
	}

	if strings.TrimSpace(m.Header.Name) == "" {
		return fmt.Errorf("%w: header.name is required", ErrInvalidManifest)
	}
	if strings.TrimSpace(m.Header.UUID) == "" {
		return fmt.Errorf("%w: header.uuid is required", ErrInvalidManifest)
	}
	if m.Header.Version.IsZero() {
		return fmt.Errorf("%w: header.version is required", ErrInvalidManifest)
	}

	if len(m.Modules) == 0 {
		return fmt.Errorf("%w: modules must not be empty", ErrInvalidManifest)
	}

	for i, mod := range m.Modules {
		if strings.TrimSpace(mod.Type) == "" {
			return fmt.Errorf("%w: modules[%d].type is required", ErrInvalidManifest, i)
		}
		if strings.TrimSpace(mod.UUID) == "" {
			return fmt.Errorf("%w: modules[%d].uuid is required", ErrInvalidManifest, i)
		}
		if mod.Version.IsZero() {
			return fmt.Errorf("%w: modules[%d].version is required", ErrInvalidManifest, i)
		}
	}

	return nil
}

func isScriptModuleType(modType string) bool {
	switch strings.ToLower(strings.TrimSpace(modType)) {
	case "script", "javascript":
		return true
	default:
		return false
	}
}

// ScriptEntry extracts and validates the relative entry path of the pack's
// script module. It returns ("", false, nil) if no script module exists,
// (cleanSlashPath, true, nil) if a single valid script module exists, or
// ("", true, err) wrapping ErrInvalidScriptEntry if multiple script modules
// exist or the entry path is empty, absolute, or escapes the pack root.
func (m Manifest) ScriptEntry() (string, bool, error) {
	var scriptMod *Module
	for i := range m.Modules {
		if isScriptModuleType(m.Modules[i].Type) {
			if scriptMod != nil {
				return "", true, fmt.Errorf("%w: multiple script modules", ErrInvalidScriptEntry)
			}
			scriptMod = &m.Modules[i]
		}
	}
	if scriptMod == nil {
		return "", false, nil
	}

	entry := strings.TrimSpace(scriptMod.Entry)
	if entry == "" {
		return "", true, fmt.Errorf("%w: empty entry", ErrInvalidScriptEntry)
	}
	if strings.ContainsRune(entry, '\x00') {
		return "", true, fmt.Errorf("%w: entry contains null byte", ErrInvalidScriptEntry)
	}

	if strings.HasPrefix(entry, "/") || strings.HasPrefix(entry, `\`) || hasWindowsDrivePrefix(entry) {
		return "", true, fmt.Errorf("%w: absolute path %q is not allowed", ErrInvalidScriptEntry, scriptMod.Entry)
	}

	normalized := strings.ReplaceAll(entry, `\`, "/")
	cleaned := path.Clean(normalized)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") || hasWindowsDrivePrefix(cleaned) {
		return "", true, fmt.Errorf("%w: entry %q escapes pack root", ErrInvalidScriptEntry, scriptMod.Entry)
	}

	return cleaned, true, nil
}

func hasWindowsDrivePrefix(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// Header contains the top-level metadata block of a manifest.
type Header struct {
	// AllowRandomSeed controls whether a random seed is generated for world templates.
	AllowRandomSeed bool `json:"allow_random_seed,omitempty"`
	// BaseGameVersion specifies the vanilla pack version for world templates (e.g. [1, 21, 0], "1.21.0", or "*").
	BaseGameVersion Version `json:"base_game_version,omitzero"`
	// Description is a pack description or translation key.
	Description string `json:"description,omitempty"`
	// PlatformLocked locks a skin or behavior pack from being used as a global pack.
	PlatformLocked bool `json:"platform_locked,omitempty"`
	// LockTemplateOptions prevents modifying world options for a world template.
	LockTemplateOptions bool `json:"lock_template_options,omitempty"`
	// MinEngineVersion is the minimum Minecraft version required to run the pack.
	MinEngineVersion Version `json:"min_engine_version,omitzero"`
	// Name is the pack display name or translation key.
	Name string `json:"name"`
	// PackScope is "world", "global", or "any".
	PackScope string `json:"pack_scope,omitempty"`
	// UUID uniquely identifies the pack.
	UUID string `json:"uuid"`
	// Version is the current version of the pack.
	Version Version `json:"version"`
}

// Module describes a single content module declared in a manifest.
type Module struct {
	// Description is an optional internal description of the module.
	Description string `json:"description,omitempty"`
	// Type is the module type (e.g. "resources", "data", "script",
	// "world_template", "skin_pack", "persona_piece", or v1 types such as "client_data").
	Type string `json:"type"`
	// UUID uniquely identifies the module.
	UUID string `json:"uuid"`
	// Version is the version of the module.
	Version Version `json:"version"`
	// Language specifies the script language for script modules (e.g. "javascript").
	Language string `json:"language,omitempty"`
	// Entry is the relative path to the main script file for script modules.
	Entry string `json:"entry,omitempty"`
}

// Dependency represents either a pack dependency (UUID + Version, with optional
// Name) or a script module dependency (ModuleName + Version, with optional UUID).
type Dependency struct {
	UUID       string  `json:"uuid,omitempty"`
	Name       string  `json:"name,omitempty"`
	ModuleName string  `json:"module_name,omitempty"`
	Version    Version `json:"version,omitzero"`
}

// Version represents a Minecraft Bedrock version value, supporting both string
// encodings ("1.2.3", "2.3.0-beta", "*") and 3-element non-negative integer
// arrays ([major, minor, patch]).
type Version struct {
	str   string
	arr   [3]int
	isArr bool
}

// DepVersion is an alias for Version kept for backwards compatibility.
type DepVersion = Version

// UnmarshalJSON decodes a Version from either a non-empty JSON string or a
// 3-element JSON array of non-negative integers.
func (v *Version) UnmarshalJSON(b []byte) error {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 {
		return fmt.Errorf("version must not be empty")
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("version must not be null")
	}

	switch trimmed[0] {
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid version string: %w", err)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return fmt.Errorf("version string must not be empty")
		}
		*v = Version{str: s}
		return nil

	case '[':
		var rawElems []json.RawMessage
		if err := json.Unmarshal(trimmed, &rawElems); err != nil {
			return fmt.Errorf("invalid version array: %w", err)
		}
		if len(rawElems) != 3 {
			return fmt.Errorf("version array must have exactly 3 elements, got %d", len(rawElems))
		}
		var arr [3]int
		for i, raw := range rawElems {
			elem := bytes.TrimSpace(raw)
			if len(elem) == 0 || bytes.Equal(elem, []byte("null")) {
				return fmt.Errorf("version array element %d must not be null", i)
			}
			if bytes.HasPrefix(elem, []byte("-")) {
				return fmt.Errorf("version array element %d must be non-negative: %s", i, elem)
			}
			var n int
			if err := json.Unmarshal(elem, &n); err != nil {
				return fmt.Errorf("version array element %d must be an integer: %w", i, err)
			}
			if n < 0 {
				return fmt.Errorf("version array element %d must be non-negative, got %d", i, n)
			}
			arr[i] = n
		}
		*v = Version{arr: arr, isArr: true}
		return nil

	default:
		return fmt.Errorf("version must be a string or a 3-element integer array: %s", trimmed)
	}
}

// MarshalJSON encodes the Version back into its original string or array JSON
// representation, returning an error for unset or invalid states.
func (v Version) MarshalJSON() ([]byte, error) {
	if v.isArr {
		if v.str != "" {
			return nil, fmt.Errorf("version has conflicting string and array forms")
		}
		if v.arr[0] < 0 || v.arr[1] < 0 || v.arr[2] < 0 {
			return nil, fmt.Errorf("version array elements must be non-negative: %v", v.arr)
		}
		return json.Marshal(v.arr)
	}
	if strings.TrimSpace(v.str) == "" {
		return nil, fmt.Errorf("version is empty")
	}
	return json.Marshal(v.str)
}

// String returns the string form of the Version. For array versions it returns
// "major.minor.patch"; for the zero value it returns "".
func (v Version) String() string {
	if v.isArr {
		return fmt.Sprintf("%d.%d.%d", v.arr[0], v.arr[1], v.arr[2])
	}
	return v.str
}

// IntSlice returns the [major, minor, patch] tuple and true if the Version is
// stored as a 3-element array or as an exact "A.B.C" string of three
// non-negative integers. Otherwise it returns ([3]int{}, false).
func (v Version) IntSlice() ([3]int, bool) {
	if v.isArr {
		if v.arr[0] < 0 || v.arr[1] < 0 || v.arr[2] < 0 {
			return [3]int{}, false
		}
		return v.arr, true
	}
	if v.str == "" {
		return [3]int{}, false
	}
	parts := strings.Split(v.str, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var arr [3]int
	for i, part := range parts {
		if len(part) == 0 {
			return [3]int{}, false
		}
		for j := 0; j < len(part); j++ {
			if part[j] < '0' || part[j] > '9' {
				return [3]int{}, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		arr[i] = n
	}
	return arr, true
}

// IsZero reports whether the Version is unset (neither array form nor a
// non-empty string). Used by encoding/json's omitzero tag option.
func (v Version) IsZero() bool {
	return !v.isArr && strings.TrimSpace(v.str) == ""
}

// Metadata contains optional descriptive metadata for a pack.
type Metadata struct {
	// Authors lists the creators of the pack.
	Authors []string `json:"authors,omitempty"`
	// License specifies the license under which the pack is distributed.
	License string `json:"license,omitempty"`
	// GeneratedWith records tools and versions used to generate the manifest.
	GeneratedWith map[string][]string `json:"generated_with,omitempty"`
	// ProductType may be set to "addon" to require downloading a resource pack.
	ProductType string `json:"product_type,omitempty"`
	// URL is a website link associated with the pack.
	URL string `json:"url,omitempty"`
}

// Subpack describes a toggleable resource pack sub-pack.
type Subpack struct {
	// FolderName is the directory name of the sub-pack under subpacks/.
	FolderName string `json:"folder_name"`
	// Name is the in-game display name of the sub-pack.
	Name string `json:"name"`
	// MemoryTier specifies the v2/v3 memory tier (0 is a valid value, hence pointer).
	MemoryTier *int `json:"memory_tier,omitempty"`
	// MemoryPerformanceTier specifies the minimum RAM tier required (1-5).
	MemoryPerformanceTier int `json:"memory_performance_tier,omitempty"`
}

// Setting represents a player-configurable pack setting ("label", "toggle",
// "slider", "dropdown", or "multiselect").
type Setting struct {
	// Type is "label", "toggle", "slider", "dropdown", or "multiselect".
	Type string `json:"type"`
	// Text is the user-visible label text.
	Text string `json:"text"`
	// Name is the programmatic identifier (omitted for "label").
	Name string `json:"name,omitempty"`
	// Default holds the raw JSON default value whose type depends on Type.
	Default json.RawMessage `json:"default,omitempty"`
	// Min, Max, and Step apply to "slider" settings (pointers distinguish 0 from unset).
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Step *float64 `json:"step,omitempty"`
	// Options lists selectable choices for "dropdown" and "multiselect" settings.
	Options []SettingOption `json:"options,omitempty"`
}

// SettingOption represents one selectable item in a dropdown or multiselect setting.
type SettingOption struct {
	Text string `json:"text"`
	Name string `json:"name"`
}
