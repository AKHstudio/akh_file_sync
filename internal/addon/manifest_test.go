package addon

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestManifest(t *testing.T, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatalf("failed to write test manifest: %v", err)
	}
	return p
}

func TestVersionUnmarshalAndMethods(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantErr    bool
		wantStr    string
		wantArr    [3]int
		wantHasArr bool
		wantJSON   string
	}{
		{
			name:       "semver string",
			input:      `"1.2.3"`,
			wantStr:    "1.2.3",
			wantArr:    [3]int{1, 2, 3},
			wantHasArr: true,
			wantJSON:   `"1.2.3"`,
		},
		{
			name:       "zero string version",
			input:      `"0.0.0"`,
			wantStr:    "0.0.0",
			wantArr:    [3]int{0, 0, 0},
			wantHasArr: true,
			wantJSON:   `"0.0.0"`,
		},
		{
			name:       "prerelease string",
			input:      `"2.3.0-beta"`,
			wantStr:    "2.3.0-beta",
			wantHasArr: false,
			wantJSON:   `"2.3.0-beta"`,
		},
		{
			name:       "wildcard string",
			input:      `"*"`,
			wantStr:    "*",
			wantHasArr: false,
			wantJSON:   `"*"`,
		},
		{
			name:       "3-element array",
			input:      `[1, 21, 100]`,
			wantStr:    "1.21.100",
			wantArr:    [3]int{1, 21, 100},
			wantHasArr: true,
			wantJSON:   `[1,21,100]`,
		},
		{
			name:       "zero 3-element array",
			input:      `[0, 0, 0]`,
			wantStr:    "0.0.0",
			wantArr:    [3]int{0, 0, 0},
			wantHasArr: true,
			wantJSON:   `[0,0,0]`,
		},
		{
			name:       "whitespace around array",
			input:      "  [ 0 , 1 , 0 ]  ",
			wantStr:    "0.1.0",
			wantArr:    [3]int{0, 1, 0},
			wantHasArr: true,
			wantJSON:   `[0,1,0]`,
		},
		{
			name:    "null rejected",
			input:   `null`,
			wantErr: true,
		},
		{
			name:    "empty string rejected",
			input:   `""`,
			wantErr: true,
		},
		{
			name:    "whitespace-only string rejected",
			input:   `"   \t\n"`,
			wantErr: true,
		},
		{
			name:    "empty array rejected",
			input:   `[]`,
			wantErr: true,
		},
		{
			name:    "1-element array rejected",
			input:   `[1]`,
			wantErr: true,
		},
		{
			name:    "2-element array rejected",
			input:   `[1, 2]`,
			wantErr: true,
		},
		{
			name:    "4-element array rejected",
			input:   `[1, 2, 3, 4]`,
			wantErr: true,
		},
		{
			name:    "null element in array rejected",
			input:   `[1, null, 0]`,
			wantErr: true,
		},
		{
			name:    "negative element in array rejected",
			input:   `[-1, 0, 0]`,
			wantErr: true,
		},
		{
			name:    "negative zero in array rejected",
			input:   `[1, -0, 0]`,
			wantErr: true,
		},
		{
			name:    "float element in array rejected",
			input:   `[1.5, 0, 0]`,
			wantErr: true,
		},
		{
			name:    "float with zero fraction rejected",
			input:   `[1.0, 0, 0]`,
			wantErr: true,
		},
		{
			name:    "string element in array rejected",
			input:   `["1", 0, 0]`,
			wantErr: true,
		},
		{
			name:    "number rejected",
			input:   `123`,
			wantErr: true,
		},
		{
			name:    "bool rejected",
			input:   `true`,
			wantErr: true,
		},
		{
			name:    "object rejected",
			input:   `{}`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var v Version
			err := json.Unmarshal([]byte(tc.input), &v)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %s, got nil (v=%+v)", tc.input, v)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for input %s: %v", tc.input, err)
			}
			if v.IsZero() {
				t.Errorf("expected IsZero() == false for %s", tc.input)
			}
			if got := v.String(); got != tc.wantStr {
				t.Errorf("String() = %q, want %q", got, tc.wantStr)
			}
			gotArr, gotOK := v.IntSlice()
			if gotOK != tc.wantHasArr || gotArr != tc.wantArr {
				t.Errorf("IntSlice() = (%v, %v), want (%v, %v)", gotArr, gotOK, tc.wantArr, tc.wantHasArr)
			}
			marshaled, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("MarshalJSON failed: %v", err)
			}
			if string(marshaled) != tc.wantJSON {
				t.Errorf("MarshalJSON() = %s, want %s", marshaled, tc.wantJSON)
			}
		})
	}
}

func TestVersionZeroAndInvalidMarshal(t *testing.T) {
	var zero Version
	if !zero.IsZero() {
		t.Fatalf("zero Version should report IsZero() == true")
	}
	if zero.String() != "" {
		t.Errorf("zero Version.String() = %q, want empty", zero.String())
	}
	if arr, ok := zero.IntSlice(); ok || arr != ([3]int{}) {
		t.Errorf("zero Version.IntSlice() = (%v, %v), want ([0 0 0], false)", arr, ok)
	}

	// Verify DepVersion alias works interchangeably with Version.
	var dep DepVersion = zero
	if !dep.IsZero() {
		t.Errorf("DepVersion alias should behave identically to Version")
	}

	invalidVersions := []struct {
		name string
		v    Version
	}{
		{name: "zero value", v: Version{}},
		{name: "whitespace string", v: Version{str: "   "}},
		{name: "conflicting string and array", v: Version{str: "1.0.0", arr: [3]int{1, 0, 0}, isArr: true}},
		{name: "negative array element", v: Version{arr: [3]int{1, -2, 0}, isArr: true}},
	}
	for _, tc := range invalidVersions {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := json.Marshal(tc.v); err == nil {
				t.Errorf("expected MarshalJSON error for %s, got nil", tc.name)
			}
		})
	}
}

func TestVersionIntSliceEdgeCases(t *testing.T) {
	cases := []struct {
		str    string
		want   [3]int
		wantOK bool
	}{
		{str: "1.2.3", want: [3]int{1, 2, 3}, wantOK: true},
		{str: "0.0.0", want: [3]int{0, 0, 0}, wantOK: true},
		{str: "+1.2.3", wantOK: false},
		{str: "-1.2.3", wantOK: false},
		{str: "1.2", wantOK: false},
		{str: "1.2.3.4", wantOK: false},
		{str: " 1.2.3 ", wantOK: false},
		{str: "1..3", wantOK: false},
		{str: "1.2.3-rc1", wantOK: false},
		{str: "*", wantOK: false},
	}
	for _, tc := range cases {
		v := Version{str: tc.str}
		got, ok := v.IntSlice()
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("Version{%q}.IntSlice() = (%v, %v), want (%v, %v)", tc.str, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestVersionUnmarshalReplacesPreviousValue(t *testing.T) {
	var v Version
	if err := json.Unmarshal([]byte(`[1, 2, 3]`), &v); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := json.Unmarshal([]byte(`"4.5.6"`), &v); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.isArr || v.String() != "4.5.6" {
		t.Fatalf("expected string version 4.5.6 after overwrite, got %+v", v)
	}
	// Failed unmarshal must not corrupt existing value.
	if err := json.Unmarshal([]byte(`null`), &v); err == nil {
		t.Fatalf("expected error on null")
	}
	if v.String() != "4.5.6" {
		t.Fatalf("failed unmarshal mutated previous value: got %+v", v)
	}
}

func TestVersionOmitZeroRoundTrip(t *testing.T) {
	h := Header{
		Name:    "Test Pack",
		UUID:    "11111111-1111-1111-1111-111111111111",
		Version: Version{arr: [3]int{1, 0, 0}, isArr: true},
	}
	data, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("marshal Header failed: %v", err)
	}
	s := string(data)
	if strings.Contains(s, "min_engine_version") {
		t.Errorf("expected min_engine_version to be omitted, got %s", s)
	}
	if strings.Contains(s, "base_game_version") {
		t.Errorf("expected base_game_version to be omitted, got %s", s)
	}

	// Explicit [0,0,0] must NOT be omitted by omitzero.
	h.MinEngineVersion = Version{arr: [3]int{0, 0, 0}, isArr: true}
	h.BaseGameVersion = Version{str: "*"}
	data, err = json.Marshal(h)
	if err != nil {
		t.Fatalf("marshal Header with versions failed: %v", err)
	}
	var roundTrip Header
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatalf("unmarshal round-trip Header failed: %v", err)
	}
	if roundTrip != h {
		t.Errorf("round-trip mismatch:\ngot:  %+v\nwant: %+v", roundTrip, h)
	}
}

func TestStripJSONComments(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantValid bool
		wantKey   string
		wantVal   string
	}{
		{
			name:      "line and block comments",
			input:     "// header comment\n{\n  /* block\n     comment */\n  \"k\": \"v\" // trailing\n}",
			wantValid: true,
			wantKey:   "k",
			wantVal:   "v",
		},
		{
			name:      "url with double slash inside string",
			input:     `{"url": "https://example.com/a//b"}`,
			wantValid: true,
			wantKey:   "url",
			wantVal:   "https://example.com/a//b",
		},
		{
			name:      "block comment tokens inside string",
			input:     `{"desc": "keep /* this */ intact"}`,
			wantValid: true,
			wantKey:   "desc",
			wantVal:   "keep /* this */ intact",
		},
		{
			name:      "escaped quotes and slashes inside string",
			input:     "{\"msg\": \"say \\\"//not a comment\\\" \\\\\" // real comment\n}",
			wantValid: true,
			wantKey:   "msg",
			wantVal:   `say "//not a comment" \`,
		},
		{
			name:      "empty block comment",
			input:     `{/**/"a":/**/"b"/**/}`,
			wantValid: true,
			wantKey:   "a",
			wantVal:   "b",
		},
		{
			name:      "crlf line comment",
			input:     "// comment\r\n{\"a\":\"b\"}\r\n// eof without newline",
			wantValid: true,
			wantKey:   "a",
			wantVal:   "b",
		},
		{
			name:      "unclosed block comment fails json parse",
			input:     `{"a": "b"} /* unclosed`,
			wantValid: false,
		},
		{
			name:      "slash-star-slash is not a closed block comment",
			input:     `/*/ {"a": "b"}`,
			wantValid: false,
		},
		{
			name:      "block comment between numbers does not merge tokens",
			input:     `{"a": 1/*c*/2}`,
			wantValid: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stripped := stripJSONComments([]byte(tc.input))
			var m map[string]any
			err := json.Unmarshal(stripped, &m)
			if !tc.wantValid {
				if err == nil {
					t.Fatalf("expected invalid JSON after stripping comments, got %v (stripped=%q)", m, stripped)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected valid JSON after stripping comments, got err=%v (stripped=%q)", err, stripped)
			}
			if got, ok := m[tc.wantKey].(string); !ok || got != tc.wantVal {
				t.Errorf("m[%q] = %#v, want %q", tc.wantKey, m[tc.wantKey], tc.wantVal)
			}
		})
	}
}

func TestLoadManifestFormatsV1V2V3(t *testing.T) {
	t.Run("format_version 1", func(t *testing.T) {
		raw := `{
			"format_version": 1,
			"header": {
				"name": "Legacy Pack",
				"description": "v1 pack",
				"uuid": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
				"version": [1, 0, 0]
			},
			"modules": [
				{
					"type": "client_data",
					"uuid": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
					"version": [1, 0, 0]
				}
			]
		}`
		m, err := LoadManifest(writeTestManifest(t, []byte(raw)))
		if err != nil {
			t.Fatalf("LoadManifest v1 failed: %v", err)
		}
		if m.FormatVersion != 1 || m.Header.Version.String() != "1.0.0" {
			t.Errorf("unexpected v1 manifest: %+v", m)
		}
	})

	t.Run("format_version 2 with BOM, JSONC, array versions, subpack memory_tier 0, metadata omitempty", func(t *testing.T) {
		jsonc := `// Manifest with UTF-8 BOM and comments
{
  "format_version": 2,
  /* header section */
  "header": {
    "name": "My v2 Pack",
    "description": "Visit https://example.com /* not a comment */",
    "uuid": "11111111-1111-1111-1111-111111111111",
    "version": [0, 1, 0],
    "min_engine_version": [1, 21, 100]
  },
  "modules": [
    {
      "type": "data",
      "uuid": "22222222-2222-2222-2222-222222222222",
      "version": [0, 1, 0]
    },
    {
      "type": "script",
      "language": "javascript",
      "uuid": "33333333-3333-3333-3333-333333333333",
      "version": [0, 1, 0],
      "entry": "scripts/main.js"
    }
  ],
  "dependencies": [
    {
      "module_name": "@minecraft/server",
      "version": "2.3.0-beta"
    },
    {
      "uuid": "44444444-4444-4444-4444-444444444444",
      "version": [0, 1, 0]
    }
  ],
  "metadata": {
    "url": "https://example.com"
  },
  "subpacks": [
    {
      "folder_name": "low",
      "name": "Low Tier",
      "memory_tier": 0
    },
    {
      "folder_name": "high",
      "name": "High Tier",
      "memory_performance_tier": 4
    }
  ]
}`
		withBOM := append(append([]byte(nil), utf8BOM...), []byte(jsonc)...)
		m, err := LoadManifest(writeTestManifest(t, withBOM))
		if err != nil {
			t.Fatalf("LoadManifest v2 failed: %v", err)
		}
		if m.Header.Version.String() != "0.1.0" {
			t.Errorf("Header.Version = %q, want 0.1.0", m.Header.Version.String())
		}
		if arr, ok := m.Header.MinEngineVersion.IntSlice(); !ok || arr != ([3]int{1, 21, 100}) {
			t.Errorf("Header.MinEngineVersion.IntSlice() = (%v, %v), want ([1 21 100], true)", arr, ok)
		}
		if m.Header.Description != "Visit https://example.com /* not a comment */" {
			t.Errorf("Header.Description corrupted: %q", m.Header.Description)
		}
		if entry, ok, err := m.ScriptEntry(); err != nil || !ok || entry != "scripts/main.js" {
			t.Errorf("ScriptEntry() = (%q, %v, %v), want (scripts/main.js, true, nil)", entry, ok, err)
		}
		if len(m.Subpacks) != 2 {
			t.Fatalf("len(Subpacks) = %d, want 2", len(m.Subpacks))
		}
		if m.Subpacks[0].MemoryTier == nil || *m.Subpacks[0].MemoryTier != 0 {
			t.Errorf("Subpacks[0].MemoryTier = %v, want *0", m.Subpacks[0].MemoryTier)
		}
		if m.Subpacks[1].MemoryTier != nil || m.Subpacks[1].MemoryPerformanceTier != 4 {
			t.Errorf("Subpacks[1] = %+v, want MemoryTier=nil, MemoryPerformanceTier=4", m.Subpacks[1])
		}
		// Metadata.Authors must be omitted when nil (not marshaled as null).
		metaBytes, err := json.Marshal(m.Metadata)
		if err != nil {
			t.Fatalf("marshal Metadata failed: %v", err)
		}
		if strings.Contains(string(metaBytes), `"authors"`) {
			t.Errorf("expected authors to be omitted when nil, got %s", metaBytes)
		}
	})

	t.Run("format_version 3 with all setting types", func(t *testing.T) {
		raw := `{
			"format_version": 3,
			"header": {
				"name": "My v3 Pack",
				"uuid": "55555555-5555-5555-5555-555555555555",
				"version": "1.2.3",
				"min_engine_version": "1.21.100",
				"base_game_version": "*"
			},
			"modules": [
				{
					"type": "resources",
					"uuid": "66666666-6666-6666-6666-666666666666",
					"version": "1.2.3"
				}
			],
			"metadata": {
				"authors": ["Alice", "Bob"],
				"license": "MIT",
				"product_type": "addon"
			},
			"settings": [
				{
					"type": "label",
					"text": "General Settings"
				},
				{
					"type": "toggle",
					"text": "Enable Feature",
					"name": "pack:enable",
					"default": true
				},
				{
					"type": "slider",
					"text": "Intensity",
					"name": "pack:intensity",
					"min": 0,
					"max": 10,
					"step": 0.5,
					"default": 5
				},
				{
					"type": "dropdown",
					"text": "Mode",
					"name": "pack:mode",
					"default": "fast",
					"options": [
						{"name": "fast", "text": "Fast"},
						{"name": "fancy", "text": "Fancy"}
					]
				},
				{
					"type": "multiselect",
					"text": "Tags",
					"name": "pack:tags",
					"default": ["a"],
					"options": [
						{"name": "a", "text": "A"},
						{"name": "b", "text": "B"}
					]
				}
			]
		}`
		m, err := LoadManifest(writeTestManifest(t, []byte(raw)))
		if err != nil {
			t.Fatalf("LoadManifest v3 failed: %v", err)
		}
		if len(m.Settings) != 5 {
			t.Fatalf("len(Settings) = %d, want 5", len(m.Settings))
		}
		slider := m.Settings[2]
		if slider.Min == nil || *slider.Min != 0 {
			t.Errorf("slider.Min = %v, want *0", slider.Min)
		}
		if slider.Max == nil || *slider.Max != 10 {
			t.Errorf("slider.Max = %v, want *10", slider.Max)
		}
		if slider.Step == nil || *slider.Step != 0.5 {
			t.Errorf("slider.Step = %v, want *0.5", slider.Step)
		}
		if len(m.Settings[3].Options) != 2 || len(m.Settings[4].Options) != 2 {
			t.Errorf("unexpected dropdown/multiselect options: %+v, %+v", m.Settings[3].Options, m.Settings[4].Options)
		}
	})
}

func TestLoadManifestErrors(t *testing.T) {
	t.Run("empty path", func(t *testing.T) {
		if _, err := LoadManifest(""); err == nil {
			t.Fatalf("expected error for empty path")
		}
		if _, err := LoadManifest("   "); err == nil {
			t.Fatalf("expected error for whitespace path")
		}
	})

	t.Run("missing file wraps fs.ErrNotExist", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist.json")
		_, err := LoadManifest(missing)
		if err == nil {
			t.Fatalf("expected error for missing file")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected fs.ErrNotExist, got: %v", err)
		}
	})

	t.Run("directory path rejected", func(t *testing.T) {
		dir := t.TempDir()
		_, err := LoadManifest(dir)
		if err == nil {
			t.Fatalf("expected error when passing directory path")
		}
		if !strings.Contains(err.Error(), "directory") {
			t.Errorf("expected error mentioning directory, got: %v", err)
		}
	})

	invalidContents := []struct {
		name           string
		content        string
		wantInvalidErr bool
	}{
		{name: "empty file", content: "", wantInvalidErr: true},
		{name: "comments only", content: "// nothing here\n/* empty */", wantInvalidErr: true},
		{name: "root null", content: "null", wantInvalidErr: true},
		{name: "root null with comments", content: "  // comment\n  null  ", wantInvalidErr: true},
		{name: "empty object", content: "{}", wantInvalidErr: true},
		{name: "malformed json", content: "{not json", wantInvalidErr: false},
		{name: "unclosed block comment", content: `{"format_version": 2} /* unclosed`, wantInvalidErr: false},
	}

	for _, tc := range invalidContents {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadManifest(writeTestManifest(t, []byte(tc.content)))
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if tc.wantInvalidErr && !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("expected ErrInvalidManifest for %s, got: %v", tc.name, err)
			}
		})
	}
}

func TestManifestValidate(t *testing.T) {
	validBase := func() Manifest {
		return Manifest{
			FormatVersion: 2,
			Header: Header{
				Name:    "Valid Pack",
				UUID:    "11111111-1111-1111-1111-111111111111",
				Version: Version{arr: [3]int{1, 0, 0}, isArr: true},
			},
			Modules: []Module{
				{
					Type:    "data",
					UUID:    "22222222-2222-2222-2222-222222222222",
					Version: Version{arr: [3]int{1, 0, 0}, isArr: true},
				},
			},
		}
	}

	tests := []struct {
		name    string
		mutate  func(*Manifest)
		wantErr bool
	}{
		{name: "valid v1", mutate: func(m *Manifest) { m.FormatVersion = 1 }, wantErr: false},
		{name: "valid v2", mutate: func(m *Manifest) { m.FormatVersion = 2 }, wantErr: false},
		{name: "valid v3", mutate: func(m *Manifest) { m.FormatVersion = 3 }, wantErr: false},
		{name: "format_version 0", mutate: func(m *Manifest) { m.FormatVersion = 0 }, wantErr: true},
		{name: "format_version 4", mutate: func(m *Manifest) { m.FormatVersion = 4 }, wantErr: true},
		{name: "format_version negative", mutate: func(m *Manifest) { m.FormatVersion = -1 }, wantErr: true},
		{name: "empty header name", mutate: func(m *Manifest) { m.Header.Name = "" }, wantErr: true},
		{name: "whitespace header name", mutate: func(m *Manifest) { m.Header.Name = "   " }, wantErr: true},
		{name: "empty header uuid", mutate: func(m *Manifest) { m.Header.UUID = "" }, wantErr: true},
		{name: "whitespace header uuid", mutate: func(m *Manifest) { m.Header.UUID = "\t" }, wantErr: true},
		{name: "zero header version", mutate: func(m *Manifest) { m.Header.Version = Version{} }, wantErr: true},
		{name: "no modules", mutate: func(m *Manifest) { m.Modules = nil }, wantErr: true},
		{name: "empty module type", mutate: func(m *Manifest) { m.Modules[0].Type = "  " }, wantErr: true},
		{name: "empty module uuid", mutate: func(m *Manifest) { m.Modules[0].UUID = "" }, wantErr: true},
		{name: "zero module version", mutate: func(m *Manifest) { m.Modules[0].Version = Version{} }, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := validBase()
			tc.mutate(&m)
			err := m.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !errors.Is(err, ErrInvalidManifest) {
					t.Errorf("expected error wrapping ErrInvalidManifest, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestManifestScriptEntry(t *testing.T) {
	tests := []struct {
		name      string
		modules   []Module
		wantEntry string
		wantHas   bool
		wantErr   bool
	}{
		{
			name:    "no script module",
			modules: []Module{{Type: "data"}},
			wantHas: false,
		},
		{
			name:      "standard relative entry",
			modules:   []Module{{Type: "script", Entry: "scripts/main.js"}},
			wantEntry: "scripts/main.js",
			wantHas:   true,
		},
		{
			name:      "leading dot-slash normalized",
			modules:   []Module{{Type: "script", Entry: "./scripts/main.js"}},
			wantEntry: "scripts/main.js",
			wantHas:   true,
		},
		{
			name:      "windows backslashes normalized",
			modules:   []Module{{Type: "script", Entry: `scripts\sub\main.js`}},
			wantEntry: "scripts/sub/main.js",
			wantHas:   true,
		},
		{
			name:      "internal dot-dot within pack root allowed",
			modules:   []Module{{Type: "script", Entry: "scripts/sub/../main.js"}},
			wantEntry: "scripts/main.js",
			wantHas:   true,
		},
		{
			name:      "filename containing double dots allowed",
			modules:   []Module{{Type: "script", Entry: "scripts/..main.js"}},
			wantEntry: "scripts/..main.js",
			wantHas:   true,
		},
		{
			name:      "whitespace trimmed",
			modules:   []Module{{Type: "script", Entry: "  scripts/index.js  "}},
			wantEntry: "scripts/index.js",
			wantHas:   true,
		},
		{
			name:      "mixed-case and padded script module type normalized",
			modules:   []Module{{Type: " Script ", Entry: "scripts/main.js"}},
			wantEntry: "scripts/main.js",
			wantHas:   true,
		},
		{
			name:    "mixed-case script module type still validates traversal",
			modules: []Module{{Type: "SCRIPT", Entry: "../escape.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "multiple script modules rejected",
			modules: []Module{{Type: "script", Entry: "scripts/a.js"}, {Type: "script", Entry: "scripts/b.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "multiple script modules with mixed case rejected",
			modules: []Module{{Type: "script", Entry: "scripts/a.js"}, {Type: " Script ", Entry: "scripts/b.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "empty entry rejected",
			modules: []Module{{Type: "script", Entry: ""}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "whitespace entry rejected",
			modules: []Module{{Type: "script", Entry: "   "}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "dot entry rejected",
			modules: []Module{{Type: "script", Entry: "."}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "dot-slash entry rejected",
			modules: []Module{{Type: "script", Entry: "./"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "cleans to dot rejected",
			modules: []Module{{Type: "script", Entry: "scripts/.."}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "parent traversal rejected",
			modules: []Module{{Type: "script", Entry: "../escape.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "nested parent traversal rejected",
			modules: []Module{{Type: "script", Entry: "scripts/../../escape.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "posix absolute path rejected",
			modules: []Module{{Type: "script", Entry: "/abs/path.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "backslash rooted path rejected",
			modules: []Module{{Type: "script", Entry: `\abs\path.js`}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "windows drive backslash path rejected",
			modules: []Module{{Type: "script", Entry: `C:\abs\path.js`}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "windows drive slash path rejected",
			modules: []Module{{Type: "script", Entry: "C:/abs/path.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "windows drive relative path rejected",
			modules: []Module{{Type: "script", Entry: "c:rel.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "dot-slash hiding windows drive prefix rejected",
			modules: []Module{{Type: "script", Entry: "./C:/abs/path.js"}},
			wantHas: true,
			wantErr: true,
		},
		{
			name:    "null byte rejected",
			modules: []Module{{Type: "script", Entry: "scripts/main\x00.js"}},
			wantHas: true,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{Modules: tc.modules}
			got, has, err := m.ScriptEntry()
			if has != tc.wantHas {
				t.Errorf("hasScript = %v, want %v", has, tc.wantHas)
			}
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (entry=%q)", got)
				}
				if !errors.Is(err, ErrInvalidScriptEntry) {
					t.Errorf("expected ErrInvalidScriptEntry, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantEntry {
				t.Errorf("entry = %q, want %q", got, tc.wantEntry)
			}
		})
	}
}

func TestVersionUnmarshalTrimsWhitespace(t *testing.T) {
	var v Version
	if err := json.Unmarshal([]byte(`"  1.2.3  "`), &v); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.String() != "1.2.3" {
		t.Errorf("String() = %q, want %q", v.String(), "1.2.3")
	}
	if arr, ok := v.IntSlice(); !ok || arr != ([3]int{1, 2, 3}) {
		t.Errorf("IntSlice() = (%v, %v), want ([1 2 3], true)", arr, ok)
	}
}

func TestDependencyVersionOmitZeroRoundTrip(t *testing.T) {
	raw := `{
		"format_version": 2,
		"header": {
			"name": "Dep Test",
			"uuid": "11111111-1111-1111-1111-111111111111",
			"version": [1, 0, 0]
		},
		"modules": [
			{"type": "data", "uuid": "22222222-2222-2222-2222-222222222222", "version": [1, 0, 0]}
		],
		"dependencies": [
			{"uuid": "33333333-3333-3333-3333-333333333333"},
			{"uuid": "44444444-4444-4444-4444-444444444444", "version": [0, 0, 0]}
		]
	}`
	m, err := LoadManifest(writeTestManifest(t, []byte(raw)))
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if len(m.Dependencies) != 2 {
		t.Fatalf("len(Dependencies) = %d, want 2", len(m.Dependencies))
	}
	if !m.Dependencies[0].Version.IsZero() {
		t.Errorf("Dependencies[0].Version should be zero, got %+v", m.Dependencies[0].Version)
	}
	if m.Dependencies[1].Version.IsZero() {
		t.Errorf("Dependencies[1].Version ([0,0,0]) must not be zero")
	}

	marshaled, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("json.Marshal(manifest) failed on omitted dependency version: %v", err)
	}
	var roundTrip Manifest
	if err := json.Unmarshal(marshaled, &roundTrip); err != nil {
		t.Fatalf("round-trip unmarshal failed: %v", err)
	}
	if !roundTrip.Dependencies[0].Version.IsZero() {
		t.Errorf("round-trip Dependencies[0].Version should stay zero, got %+v", roundTrip.Dependencies[0].Version)
	}
	if arr, ok := roundTrip.Dependencies[1].Version.IntSlice(); !ok || arr != ([3]int{0, 0, 0}) {
		t.Errorf("round-trip Dependencies[1].Version = (%v, %v), want ([0 0 0], true)", arr, ok)
	}
}

func TestManifestScriptEntry_LegacyJavascriptModule(t *testing.T) {
	t.Run("javascript module valid entry", func(t *testing.T) {
		m := Manifest{Modules: []Module{{Type: "javascript", Entry: "scripts/legacy.js"}}}
		entry, has, err := m.ScriptEntry()
		if err != nil || !has || entry != "scripts/legacy.js" {
			t.Fatalf("ScriptEntry() = (%q, %v, %v), want (scripts/legacy.js, true, nil)", entry, has, err)
		}
	})
	t.Run("javascript module rejects traversal", func(t *testing.T) {
		m := Manifest{Modules: []Module{{Type: " JavaScript ", Entry: "../escape.js"}}}
		_, has, err := m.ScriptEntry()
		if !has || !errors.Is(err, ErrInvalidScriptEntry) {
			t.Fatalf("ScriptEntry() = (has=%v, err=%v), want (true, ErrInvalidScriptEntry)", has, err)
		}
	})
	t.Run("script + javascript duplicate rejected", func(t *testing.T) {
		m := Manifest{Modules: []Module{
			{Type: "script", Entry: "scripts/a.js"},
			{Type: "javascript", Entry: "scripts/b.js"},
		}}
		_, has, err := m.ScriptEntry()
		if !has || !errors.Is(err, ErrInvalidScriptEntry) {
			t.Fatalf("ScriptEntry() = (has=%v, err=%v), want (true, ErrInvalidScriptEntry)", has, err)
		}
	})
}
