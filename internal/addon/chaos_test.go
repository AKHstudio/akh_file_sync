package addon

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	junction "github.com/nyaosorg/go-windows-junction"
)

// extractFixtureTarGz extracts test/fixtures/fixture.tar.gz into dstDir using
// pure Go stdlib so tests work reliably without external tar binaries.
func extractFixtureTarGz(t *testing.T, archivePath, dstDir string) {
	t.Helper()

	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("open fixture archive %q: %v", archivePath, err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	cleanDst := filepath.Clean(dstDir)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}

		// Prevent zip-slip while extracting fixture.
		target := filepath.Join(cleanDst, filepath.FromSlash(hdr.Name))
		if !strings.HasPrefix(target, cleanDst+string(filepath.Separator)) && target != cleanDst {
			t.Fatalf("illegal tar entry path: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatalf("mkdir %q: %v", target, err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatalf("mkdir parent %q: %v", target, err)
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				t.Fatalf("create %q: %v", target, err)
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				t.Fatalf("copy %q: %v", target, err)
			}
			if err := out.Close(); err != nil {
				t.Fatalf("close %q: %v", target, err)
			}
		}
	}
}

func writeRawManifest(t *testing.T, dir, filename string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", dir, err)
	}
	if filename == "" {
		filename = ADDON_BASE_FILE_NAME
	}
	p := filepath.Join(dir, filename)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write %q: %v", p, err)
	}
	return p
}

// ---------------------------------------------------------------------------
// 1. Real Fixtures from test/fixtures/fixture.tar.gz
// ---------------------------------------------------------------------------

func TestChaos_RealFixtureArchive(t *testing.T) {
	archivePath := filepath.Join("..", "..", "test", "fixtures", "fixture.tar.gz")
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("real fixture archive not found at %q: %v", archivePath, err)
	}

	extractDir := t.TempDir()
	extractFixtureTarGz(t, archivePath, extractDir)

	t.Run("search debug/src finds informant-debug bidirectional BP+RP pair", func(t *testing.T) {
		srcRoot := filepath.Join(extractDir, "debug", "src")
		addons, err := SearchAddons(srcRoot)
		if err != nil {
			t.Fatalf("SearchAddons(%q) error = %v", srcRoot, err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1; got %+v", len(addons), addons)
		}

		a := addons[0]
		if a.ID != "informant-debug" {
			t.Errorf("Addon.ID = %q, want %q", a.ID, "informant-debug")
		}
		if a.Name != "informant-debug" {
			t.Errorf("Addon.Name = %q, want %q", a.Name, "informant-debug")
		}
		if a.Version.String() != "0.1.0" {
			t.Errorf("Addon.Version = %q, want %q", a.Version.String(), "0.1.0")
		}
		if arr, ok := a.Version.IntSlice(); !ok || arr != ([3]int{0, 1, 0}) {
			t.Errorf("Addon.Version.IntSlice() = (%v, %v), want ([0 1 0], true)", arr, ok)
		}
		if len(a.Behavior) != 1 || len(a.Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 1", len(a.Behavior), len(a.Resource))
		}

		bp := a.Behavior[0]
		if bp.UUID != "4f20c6f6-7caf-4f25-b9af-3d55be7ea44f" {
			t.Errorf("BP UUID = %q", bp.UUID)
		}
		if !bp.HasScripts || bp.ScriptEntry != "scripts/index.js" {
			t.Errorf("BP HasScripts=%v ScriptEntry=%q, want true and scripts/index.js", bp.HasScripts, bp.ScriptEntry)
		}
		if minVer, ok := bp.Manifest.Header.MinEngineVersion.IntSlice(); !ok || minVer != ([3]int{1, 21, 100}) {
			t.Errorf("BP MinEngineVersion = (%v, %v), want ([1 21 100], true)", minVer, ok)
		}
		if len(bp.Manifest.Dependencies) != 4 {
			t.Errorf("len(BP Dependencies) = %d, want 4", len(bp.Manifest.Dependencies))
		}
		if bp.Manifest.Dependencies[1].ModuleName != "@minecraft/server" || bp.Manifest.Dependencies[1].Version.String() != "2.3.0-beta" {
			t.Errorf("unexpected script dependency: %+v", bp.Manifest.Dependencies[1])
		}
		if bp.Manifest.Metadata == nil || len(bp.Manifest.Metadata.Authors) != 2 {
			t.Errorf("unexpected BP Metadata: %+v", bp.Manifest.Metadata)
		}

		rp := a.Resource[0]
		if rp.UUID != "df89bc6c-e8d1-4130-9429-19a1fc0d0278" {
			t.Errorf("RP UUID = %q", rp.UUID)
		}

		// Round-trip marshal/unmarshal of real fixture manifests must preserve values.
		for name, orig := range map[string]Manifest{"BP": bp.Manifest, "RP": rp.Manifest} {
			b, err := json.Marshal(orig)
			if err != nil {
				t.Fatalf("marshal %s manifest: %v", name, err)
			}
			var decoded Manifest
			if err := json.Unmarshal(b, &decoded); err != nil {
				t.Fatalf("unmarshal %s manifest: %v", name, err)
			}
			if !reflect.DeepEqual(orig, decoded) {
				t.Errorf("%s manifest round-trip mismatch:\norig:    %+v\ndecoded: %+v", name, orig, decoded)
			}
		}
	})

	t.Run("search debug root ignores .vscode and empty world dirs", func(t *testing.T) {
		debugRoot := filepath.Join(extractDir, "debug")
		addons, err := SearchAddons(debugRoot)
		if err != nil {
			t.Fatalf("SearchAddons(%q) error = %v", debugRoot, err)
		}
		if len(addons) != 1 || addons[0].ID != "informant-debug" {
			t.Fatalf("expected single addon informant-debug, got %+v", addons)
		}
	})
}

// ---------------------------------------------------------------------------
// 2. Hostile JSON / JSONC / BOM / Unicode / Version Traps
// ---------------------------------------------------------------------------

func TestChaos_HostileJSONCAndUnicode(t *testing.T) {
	t.Run("UTF-8 BOM + nasty comments + URLs + escaped quotes + huge unicode", func(t *testing.T) {
		hugeUnicode := strings.Repeat("密告中🔥👨‍👩‍👧‍👦e\u0301𐍈https://a//b/*c*/", 2000)
		rawJSONC := fmt.Sprintf(`// leading comment without spaces
/* multi-line
   /* pseudo-nested */
   /**/ /***/
{
  "format_version": /**/ 2 /**/, // inline comment
  "header": {
    "name": "§a§lChaos \"//not a comment\" \\" /* after string */,
    "description": "https://example.com:8443/a//b/*not*/?x=1&y=\"/*also not*/\" %s",
    "uuid": "11111111-2222-3333-4444-555555555555",
    "version": [/**/ 0 /**/, /*x*/ 0 /*y*/, 1], // zero major/minor
    "min_engine_version": [1, 21, 0]
  },
  "modules": [
    {
      "type": "data",
      "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
      "version": "1.0.0"
    }
  ],
  "metadata": {
    "url": "https://example.com/path//double/*block*/",
    "authors": ["\u00a7cAlice\\//Bob", "RTL\u202eOverride"]
  },
  "unknown_future_field": { "nested": [1, 2, 3] }
}   	
// EOF comment with no trailing newline`, hugeUnicode)

		withBOM := append(append([]byte(nil), utf8BOM...), []byte(rawJSONC)...)
		p := writeRawManifest(t, t.TempDir(), "manifest.json", withBOM)

		m, err := LoadManifest(p)
		if err != nil {
			t.Fatalf("LoadManifest failed on valid hostile JSONC: %v", err)
		}
		wantName := `§a§lChaos "//not a comment" \`
		if m.Header.Name != wantName {
			t.Errorf("Header.Name = %q, want %q", m.Header.Name, wantName)
		}
		if !strings.Contains(m.Header.Description, `https://example.com:8443/a//b/*not*/?x=1&y="/*also not*/"`) {
			t.Errorf("Header.Description URL/comment tokens were corrupted: %q", m.Header.Description[:min(len(m.Header.Description), 120)])
		}
		if !strings.HasSuffix(m.Header.Description, "https://a//b/*c*/") {
			t.Errorf("huge unicode description truncated or corrupted")
		}
		if m.Metadata == nil || m.Metadata.URL != "https://example.com/path//double/*block*/" {
			t.Errorf("Metadata.URL corrupted: %+v", m.Metadata)
		}
	})

	t.Run("hostile invalid JSON/JSONC payloads must all fail", func(t *testing.T) {
		badPayloads := []struct {
			name        string
			raw         []byte
			wantInvalid bool
		}{
			{
				name:        "BOM only",
				raw:         utf8BOM,
				wantInvalid: true,
			},
			{
				name:        "BOM + root null",
				raw:         append(append([]byte(nil), utf8BOM...), []byte("/*c*/null//eof")...),
				wantInvalid: true,
			},
			{
				name:        "double BOM fails",
				raw:         append(append(append([]byte(nil), utf8BOM...), utf8BOM...), []byte(`{"format_version":2}`)...),
				wantInvalid: false,
			},
			{
				name: "unclosed block comment after valid manifest",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				} /* unclosed`),
				wantInvalid: false,
			},
			{
				name:        "slash-star-slash unclosed",
				raw:         []byte(`/*/ {"format_version": 2}`),
				wantInvalid: false,
			},
			{
				name:        "unterminated string ending with backslash",
				raw:         []byte(`{"format_version": 2, "header": {"name": "abc\`),
				wantInvalid: false,
			},
			{
				name:        "root JSON array",
				raw:         []byte(`[{"format_version": 2}]`),
				wantInvalid: false,
			},
			{
				name:        "root JSON primitive string",
				raw:         []byte(`"manifest"`),
				wantInvalid: false,
			},
			{
				name: "header is null",
				raw: []byte(`{
					"format_version": 2,
					"header": null,
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: true,
			},
			{
				name: "modules is null",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,0,0]},
					"modules": null
				}`),
				wantInvalid: true,
			},
			{
				name: "min_engine_version is explicit null",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,0,0],"min_engine_version":null},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "null inside version array",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,null,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "negative version element",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[-1,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "float version element",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1.5,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "scientific notation version element",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1e2,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "integer overflow version element",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[99999999999999999999999999,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "2-element version array",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,2]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "4-element version array",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":[1,2,3,4]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "empty version string",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":""},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "whitespace version string",
				raw: []byte(`{
					"format_version": 2,
					"header": {"name":"A","uuid":"u","version":"   \t\r\n  "},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
			{
				name: "token merge attempt via block comment in format_version",
				raw: []byte(`{
					"format_version": 1/*c*/2,
					"header": {"name":"A","uuid":"u","version":[1,0,0]},
					"modules": [{"type":"data","uuid":"m","version":[1,0,0]}]
				}`),
				wantInvalid: false,
			},
		}

		for _, tc := range badPayloads {
			t.Run(tc.name, func(t *testing.T) {
				p := writeRawManifest(t, t.TempDir(), "manifest.json", tc.raw)
				_, err := LoadManifest(p)
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
				if tc.wantInvalid && !errors.Is(err, ErrInvalidManifest) {
					t.Errorf("expected ErrInvalidManifest for %s, got: %v", tc.name, err)
				}
			})
		}
	})

	t.Run("Version round-trip marshal/unmarshal with omitzero and overflow IntSlice", func(t *testing.T) {
		type holder struct {
			Req Version `json:"req"`
			Opt Version `json:"opt,omitzero"`
		}

		// Case 1: Opt unset -> omitted.
		var h1 holder
		if err := json.Unmarshal([]byte(`{"req":[0,0,0]}`), &h1); err != nil {
			t.Fatalf("unmarshal h1: %v", err)
		}
		if h1.Req.IsZero() || !h1.Opt.IsZero() {
			t.Fatalf("unexpected IsZero states: req=%v opt=%v", h1.Req.IsZero(), h1.Opt.IsZero())
		}
		b1, err := json.Marshal(h1)
		if err != nil {
			t.Fatalf("marshal h1: %v", err)
		}
		if string(b1) != `{"req":[0,0,0]}` {
			t.Errorf("marshal h1 = %s, want {\"req\":[0,0,0]}", b1)
		}

		// Case 2: Opt explicitly [0,0,0] -> MUST NOT be omitted.
		var h2 holder
		if err := json.Unmarshal([]byte(`{"req":"1.2.3-rc.1+build.4","opt":[0,0,0]}`), &h2); err != nil {
			t.Fatalf("unmarshal h2: %v", err)
		}
		b2, err := json.Marshal(h2)
		if err != nil {
			t.Fatalf("marshal h2: %v", err)
		}
		if string(b2) != `{"req":"1.2.3-rc.1+build.4","opt":[0,0,0]}` {
			t.Errorf("marshal h2 = %s, want exact round-trip", b2)
		}

		// Case 3: String version with int overflow in IntSlice() must return (_, false) without panic.
		var vOverflow Version
		if err := json.Unmarshal([]byte(`"999999999999999999999999999.0.0"`), &vOverflow); err != nil {
			t.Fatalf("unmarshal overflow string version: %v", err)
		}
		if arr, ok := vOverflow.IntSlice(); ok || arr != ([3]int{}) {
			t.Errorf("overflow IntSlice() = (%v, %v), want ([0 0 0], false)", arr, ok)
		}
	})
}

// ---------------------------------------------------------------------------
// 3. Hostile Script Entries & Module Type Normalization Consistency
// ---------------------------------------------------------------------------

func TestChaos_HostileScriptEntries(t *testing.T) {
	badEntries := []struct {
		name    string
		modules []Module
	}{
		{name: "parent traversal", modules: []Module{{Type: "script", Entry: "../escape.js"}}},
		{name: "nested traversal", modules: []Module{{Type: "script", Entry: "scripts/../../escape.js"}}},
		{name: "backslash traversal", modules: []Module{{Type: "script", Entry: `scripts\..\..\escape.js`}}},
		{name: "mixed slash traversal", modules: []Module{{Type: "script", Entry: `.\..\escape.js`}}},
		{name: "unix absolute path", modules: []Module{{Type: "script", Entry: "/abs/path.js"}}},
		{name: "backslash absolute path", modules: []Module{{Type: "script", Entry: `\abs\path.js`}}},
		{name: "UNC path", modules: []Module{{Type: "script", Entry: `\\server\share\evil.js`}}},
		{name: "windows drive backslash", modules: []Module{{Type: "script", Entry: `C:\abs\path.js`}}},
		{name: "windows drive forward slash", modules: []Module{{Type: "script", Entry: `C:/abs/path.js`}}},
		{name: "windows drive-relative path", modules: []Module{{Type: "script", Entry: `c:relative.js`}}},
		{name: "hidden windows drive via dot-slash", modules: []Module{{Type: "script", Entry: `./C:/abs/path.js`}}},
		{name: "hidden windows drive via dot-dot", modules: []Module{{Type: "script", Entry: `scripts/../D:/abs/path.js`}}},
		{name: "padded absolute path", modules: []Module{{Type: "script", Entry: "   /abs/path.js   "}}},
		{name: "empty string", modules: []Module{{Type: "script", Entry: ""}}},
		{name: "whitespace only", modules: []Module{{Type: "script", Entry: "   \t\n  "}}},
		{name: "single dot", modules: []Module{{Type: "script", Entry: "."}}},
		{name: "dot slash", modules: []Module{{Type: "script", Entry: "./"}}},
		{name: "cancels to dot", modules: []Module{{Type: "script", Entry: "scripts/.."}}},
		{name: "null byte injection", modules: []Module{{Type: "script", Entry: "scripts/main.js\x00.txt"}}},
		{
			name: "multiple script modules",
			modules: []Module{
				{Type: "script", Entry: "scripts/a.js"},
				{Type: "script", Entry: "scripts/b.js"},
			},
		},
		// Adversarial consistency test: classifyPackType normalizes module.Type with
		// strings.ToLower(strings.TrimSpace(m.Type)), so ScriptEntry MUST NOT bypass
		// validation when module.Type is "Script" or " script "!
		{
			name:    "mixed-case Script module with traversal bypass attempt",
			modules: []Module{{Type: "Script", Entry: "../escape.js"}},
		},
		{
			name:    "padded script module with empty entry",
			modules: []Module{{Type: " script ", Entry: ""}},
		},
		{
			name: "mixed-case duplicate script modules",
			modules: []Module{
				{Type: "script", Entry: "scripts/a.js"},
				{Type: "SCRIPT", Entry: "scripts/b.js"},
			},
		},
	}

	for _, tc := range badEntries {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{
				FormatVersion: 2,
				Header: Header{
					Name:    "Hostile Script",
					UUID:    "11111111-1111-1111-1111-111111111111",
					Version: Version{arr: [3]int{1, 0, 0}, isArr: true},
				},
				Modules: tc.modules,
			}
			_, hasScript, err := m.ScriptEntry()
			if err == nil {
				t.Fatalf("expected ErrInvalidScriptEntry for %s, got nil (hasScript=%v)", tc.name, hasScript)
			}
			if !errors.Is(err, ErrInvalidScriptEntry) {
				t.Errorf("expected ErrInvalidScriptEntry, got: %v", err)
			}
			if !hasScript {
				t.Errorf("expected hasScript=true on script entry error")
			}
		})
	}

	t.Run("mixed-case Script module with valid entry detected consistently by SearchAddons", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir: "mixed-case-script-bp",
			name:   "Mixed Case Script",
			uuid:   "11111111-1111-1111-1111-111111111111",
			modules: []map[string]any{
				{"type": " Script ", "language": "javascript", "uuid": "22222222-2222-2222-2222-222222222222", "version": []int{1, 0, 0}, "entry": "scripts/main.js"},
			},
		})
		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 || len(addons[0].Behavior) != 1 {
			t.Fatalf("unexpected addons: %+v", addons)
		}
		bp := addons[0].Behavior[0]
		if !bp.HasScripts || bp.ScriptEntry != "scripts/main.js" {
			t.Errorf("SearchAddons classified ' Script ' as Behavior but HasScripts=%v ScriptEntry=%q (want true, scripts/main.js)", bp.HasScripts, bp.ScriptEntry)
		}
	})
}

// ---------------------------------------------------------------------------
// 4. Hostile Dependency Graphs
// ---------------------------------------------------------------------------

func TestChaos_HostileDependencyGraphs(t *testing.T) {
	t.Run("self-dependency BP -> BP", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "self-dep",
			name:         "Narcissist BP",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("aaaaaaaa-1111-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("11111111-1111-1111-1111-111111111111")},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 || len(addons[0].Behavior) != 1 || len(addons[0].Resource) != 0 {
			t.Fatalf("unexpected addons: %+v", addons)
		}
	})

	t.Run("3-pack cycle BP1 -> RP1 -> BP2 -> BP1 with mixed-case and padded UUIDs", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "cycle/bp1",
			name:         "BP1",
			uuid:         "  AAAA1111-1111-1111-1111-111111111111  ",
			modules:      bpModules("m1"),
			dependencies: []map[string]any{depUUID("bbbb2222-2222-2222-2222-222222222222")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "cycle/rp1",
			name:         "RP1",
			uuid:         "BBBB2222-2222-2222-2222-222222222222",
			modules:      rpModules("m2"),
			dependencies: []map[string]any{depUUID("  CcCc3333-3333-3333-3333-333333333333 ")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "cycle/bp2",
			name:         "BP2",
			uuid:         "cccc3333-3333-3333-3333-333333333333",
			modules:      bpModules("m3"),
			dependencies: []map[string]any{depUUID("aaaa1111-1111-1111-1111-111111111111")},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 2 || len(addons[0].Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 2 and 1", len(addons[0].Behavior), len(addons[0].Resource))
		}
		if addons[0].ID != "cycle" {
			t.Errorf("ID = %q, want cycle", addons[0].ID)
		}
	})

	t.Run("external/missing dependency UUIDs and script module deps are ignored cleanly", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "external-dep-pack",
			name:    "External Dep BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
			dependencies: []map[string]any{
				depUUID("99999999-9999-9999-9999-999999999999"), // uninstalled vanilla/external pack
				{"module_name": "@minecraft/server", "version": "2.3.0-beta"},
				{"uuid": "", "version": "1.0.0"},
			},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 || len(addons[0].Behavior) != 1 {
			t.Fatalf("unexpected addons: %+v", addons)
		}
	})

	t.Run("diamond graph BP1 -> RP1, BP1 -> RP2, RP1 -> BP2, RP2 -> BP2", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "diamond/bp1",
			name:    "BP1",
			uuid:    "d1111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
			dependencies: []map[string]any{
				depUUID("d2222222-2222-2222-2222-222222222222"),
				depUUID("d3333333-3333-3333-3333-333333333333"),
			},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "diamond/rp1",
			name:         "RP1",
			uuid:         "d2222222-2222-2222-2222-222222222222",
			modules:      rpModules("m2"),
			dependencies: []map[string]any{depUUID("d4444444-4444-4444-4444-444444444444")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "diamond/rp2",
			name:         "RP2",
			uuid:         "d3333333-3333-3333-3333-333333333333",
			modules:      rpModules("m3"),
			dependencies: []map[string]any{depUUID("d4444444-4444-4444-4444-444444444444")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "diamond/bp2",
			name:    "BP2",
			uuid:    "d4444444-4444-4444-4444-444444444444",
			modules: bpModules("m4"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 || len(addons[0].Behavior) != 2 || len(addons[0].Resource) != 2 {
			t.Fatalf("got len(addons)=%d BP=%d RP=%d, want 1 / 2 / 2",
				len(addons), len(addons[0].Behavior), len(addons[0].Resource))
		}
	})

	t.Run("6-deep alternating chain with mixed directions", func(t *testing.T) {
		root := t.TempDir()
		// Chain: P1 <- P2 -> P3 <- P4 -> P5 <- P6 (zigzag directions!)
		uuids := []string{
			"00000001-0000-0000-0000-000000000000",
			"00000002-0000-0000-0000-000000000000",
			"00000003-0000-0000-0000-000000000000",
			"00000004-0000-0000-0000-000000000000",
			"00000005-0000-0000-0000-000000000000",
			"00000006-0000-0000-0000-000000000000",
		}
		writeTestPack(t, root, testPackSpec{relDir: "p1", name: "P1", uuid: uuids[0], modules: bpModules("m1")})
		writeTestPack(t, root, testPackSpec{relDir: "p2", name: "P2", uuid: uuids[1], modules: rpModules("m2"), dependencies: []map[string]any{depUUID(uuids[0]), depUUID(uuids[2])}})
		writeTestPack(t, root, testPackSpec{relDir: "p3", name: "P3", uuid: uuids[2], modules: bpModules("m3")})
		writeTestPack(t, root, testPackSpec{relDir: "p4", name: "P4", uuid: uuids[3], modules: rpModules("m4"), dependencies: []map[string]any{depUUID(uuids[2]), depUUID(uuids[4])}})
		writeTestPack(t, root, testPackSpec{relDir: "p5", name: "P5", uuid: uuids[4], modules: bpModules("m5")})
		writeTestPack(t, root, testPackSpec{relDir: "p6", name: "P6", uuid: uuids[5], modules: rpModules("m6"), dependencies: []map[string]any{depUUID(uuids[4])}})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 1 || len(addons[0].Behavior) != 3 || len(addons[0].Resource) != 3 {
			t.Fatalf("expected 1 addon with 3 BP + 3 RP, got %+v", addons)
		}
	})

	t.Run("duplicate UUIDs in distant subdirectories with mixed case and whitespace", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "a/b/c/pack1",
			name:    "Pack1",
			uuid:    "deadbeef-0000-0000-0000-000000000001",
			modules: bpModules("m1"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "x/y/z/pack2",
			name:    "Pack2",
			uuid:    "  DEADBEEF-0000-0000-0000-000000000001 ",
			modules: rpModules("m2"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrDuplicateUUID) {
			t.Fatalf("err = %v, want ErrDuplicateUUID", err)
		}
	})
}

// ---------------------------------------------------------------------------
// 5. Hostile Filesystems, Layouts, PWA JSONC, ID Collisions & Junctions
// ---------------------------------------------------------------------------

func TestChaos_HostileLayoutsAndFilesystems(t *testing.T) {
	t.Run("flat root with ignored dirs containing broken/duplicate manifests and dev files", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "flat-chaos-pack")
		writeTestPack(t, root, testPackSpec{
			relDir:  ".",
			name:    "Flat Chaos",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpScriptModules("m1", "m2", "scripts/index.js"),
		})

		// Put deliberately corrupt JSON and duplicate-UUID manifests inside ignored dirs.
		for _, dir := range []string{".git", "node_modules/pkg", "build/old", "dist/old"} {
			writeRawManifest(t, filepath.Join(root, filepath.FromSlash(dir)), "manifest.json", []byte("{CORRUPT JSON"))
		}
		// Put stray dev files at root alongside manifest.json.
		devFiles := []string{"README.md", "package.json", ".gitignore", "LICENSE", "tsconfig.json", "akhsync.config.ts"}
		for _, fn := range devFiles {
			if err := os.WriteFile(filepath.Join(root, fn), []byte("dev"), 0o644); err != nil {
				t.Fatalf("write %q: %v", fn, err)
			}
			if !ShouldIgnorePackFile(fn) {
				t.Errorf("ShouldIgnorePackFile(%q) = false, want true", fn)
			}
		}

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons(flat root) error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "flat-chaos-pack" || addons[0].Behavior[0].RelPath != "." {
			t.Fatalf("unexpected flat root result: %+v", addons)
		}
	})

	t.Run("deeply nested mixed layouts + unlinked siblings + world_template with nested BP & RP", func(t *testing.T) {
		root := t.TempDir()

		// 1. world_template containing linked BP & RP
		writeTestPack(t, root, testPackSpec{
			relDir: "templates/island-world",
			name:   "Island Template",
			uuid:   "90000000-0000-0000-0000-000000000001",
			modules: []map[string]any{
				{"type": "world_template", "uuid": "90000000-0000-0000-0000-000000000002", "version": []int{1, 0, 0}},
			},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "templates/island-world/behavior_packs/island_bp",
			name:         "Island BP",
			uuid:         "10000000-0000-0000-0000-000000000001",
			modules:      bpModules("m-ibp"),
			dependencies: []map[string]any{depUUID("10000000-0000-0000-0000-000000000002")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "templates/island-world/resource_packs/island_rp",
			name:    "Island RP",
			uuid:    "10000000-0000-0000-0000-000000000002",
			modules: rpModules("m-irp"),
		})

		// 2. Unlinked sibling BP and RP under deeply nested folder (must stay 2 separate Addons)
		writeTestPack(t, root, testPackSpec{
			relDir:  "deep/a/b/c/unlinked/behavior_packs",
			name:    "Unlinked BP",
			uuid:    "20000000-0000-0000-0000-000000000001",
			modules: bpModules("m-ubp"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "deep/a/b/c/unlinked/resource_packs",
			name:    "Unlinked RP",
			uuid:    "20000000-0000-0000-0000-000000000002",
			modules: rpModules("m-urp"),
		})

		// 3. skin_pack + persona_piece (must be skipped)
		writeTestPack(t, root, testPackSpec{
			relDir:  "cosmetics/skins",
			name:    "Skins",
			uuid:    "30000000-0000-0000-0000-000000000001",
			modules: []map[string]any{{"type": "skin_pack", "uuid": "m-sk", "version": []int{1, 0, 0}}},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "cosmetics/persona",
			name:    "Persona",
			uuid:    "30000000-0000-0000-0000-000000000002",
			modules: []map[string]any{{"type": "persona_piece", "uuid": "m-pp", "version": []int{1, 0, 0}}},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		// Expect 3 addons: unlinked BP, unlinked RP, island-world (BP+RP)
		if len(addons) != 3 {
			t.Fatalf("len(addons) = %d, want 3; got %+v", len(addons), addons)
		}
	})

	t.Run("PWA manifest.json with JSONC comments at root should be skipped like plain JSON PWA", func(t *testing.T) {
		root := t.TempDir()
		pwaJSONC := "// Web app manifest\n{\n  /* PWA fields */\n  \"name\": \"My Web App\",\n  \"start_url\": \"/\"\n}\n"
		writeRawManifest(t, root, "manifest.json", []byte(pwaJSONC))
		writeTestPack(t, root, testPackSpec{
			relDir:  "packs/real-bp",
			name:    "Real BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons failed on JSONC PWA manifest at root: %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "real-bp" {
			t.Fatalf("unexpected addons: %+v", addons)
		}
	})

	t.Run("broken Minecraft manifest with mixed-case Format_Version key must NOT be silently skipped", func(t *testing.T) {
		root := t.TempDir()
		writeRawManifest(t, root, "manifest.json", []byte(`{"Format_Version": 2, "Header": {"name": "Broken"}}`))
		writeTestPack(t, root, testPackSpec{
			relDir:  "packs/real-bp",
			name:    "Real BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("expected ErrInvalidManifest for broken mixed-case Minecraft manifest, got: %v", err)
		}
	})

	t.Run("mixed pack type (data + world_template) and unknown module type errors", func(t *testing.T) {
		rootMixed := t.TempDir()
		writeTestPack(t, rootMixed, testPackSpec{
			relDir: "bad-mixed",
			name:   "Mixed World+Data",
			uuid:   "11111111-1111-1111-1111-111111111111",
			modules: []map[string]any{
				{"type": "data", "uuid": "m1", "version": []int{1, 0, 0}},
				{"type": "world_template", "uuid": "m2", "version": []int{1, 0, 0}},
			},
		})
		if _, err := SearchAddons(rootMixed); !errors.Is(err, ErrMixedPackType) {
			t.Errorf("data+world_template err = %v, want ErrMixedPackType", err)
		}

		rootUnknown := t.TempDir()
		writeTestPack(t, rootUnknown, testPackSpec{
			relDir: "unknown-mod",
			name:   "Unknown Mod",
			uuid:   "22222222-2222-2222-2222-222222222222",
			modules: []map[string]any{
				{"type": "totally_unknown_module", "uuid": "m3", "version": []int{1, 0, 0}},
			},
		})
		if _, err := SearchAddons(rootUnknown); err == nil {
			t.Errorf("unknown module type: expected error, got nil")
		}
	})

	t.Run("explicit rootPath named build is still scanned while nested build/ is ignored, plus relative rootPath", func(t *testing.T) {
		base := t.TempDir()
		buildRoot := filepath.Join(base, "build")
		writeTestPack(t, buildRoot, testPackSpec{
			relDir:  "real-pack",
			name:    "Inside Root Build",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
		})
		writeRawManifest(t, filepath.Join(buildRoot, "build", "nested"), "manifest.json", []byte("{CORRUPT"))

		addons, err := SearchAddons(buildRoot)
		if err != nil {
			t.Fatalf("SearchAddons(buildRoot) error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "real-pack" {
			t.Fatalf("unexpected addons: %+v", addons)
		}

		if wd, err := os.Getwd(); err == nil {
			if rel, relErr := filepath.Rel(wd, buildRoot); relErr == nil {
				relAddons, err := SearchAddons(rel)
				if err != nil {
					t.Fatalf("SearchAddons(relative %q) error = %v", rel, err)
				}
				if !reflect.DeepEqual(addons, relAddons) {
					t.Errorf("relative rootPath result differs from absolute:\nabs=%+v\nrel=%+v", addons, relAddons)
				}
			}
		}
	})

	t.Run("Addon.ID suffix collision cascade (foo-2 before two foo addons + case-insensitive collision)", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "a/foo-2",
			name:    "A",
			uuid:    "10000001-0000-0000-0000-000000000000",
			modules: bpModules("m1"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "b/foo",
			name:    "B",
			uuid:    "10000002-0000-0000-0000-000000000000",
			modules: bpModules("m2"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "c/FOO",
			name:    "C",
			uuid:    "10000003-0000-0000-0000-000000000000",
			modules: bpModules("m3"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		got := []string{addons[0].ID, addons[1].ID, addons[2].ID}
		want := []string{"foo-2", "foo", "FOO-3"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("IDs = %v, want %v", got, want)
		}
	})

	t.Run("Addon.ID collisions, nasty header.name, Windows reserved names, and shortUUID reserved-name guard", func(t *testing.T) {
		root := t.TempDir()

		// 3 addons whose folder segment sanitizes to empty ("---") so they fall back to header.name = "pack.name" -> must get pack.name, pack.name-2, pack.name-3
		for i := 1; i <= 3; i++ {
			writeTestPack(t, root, testPackSpec{
				relDir:  fmt.Sprintf("same-name-%d/---/bp", i),
				name:    "pack.name",
				uuid:    fmt.Sprintf("1000000%d-0000-0000-0000-000000000000", i),
				modules: bpModules(fmt.Sprintf("m-same-%d", i)),
			})
		}

		// Nasty header.name with Minecraft formatting codes & Windows illegal chars
		writeTestPack(t, root, testPackSpec{
			relDir:  "nasty-1/---/bp",
			name:    "§a§lMy:Bad/Pack*Name?",
			uuid:    "20000001-0000-0000-0000-000000000000",
			modules: bpModules("m-n1"),
		})

		// Dots-only header.name -> must fallback to shortUUID
		writeTestPack(t, root, testPackSpec{
			relDir:  "nasty-2/---/bp",
			name:    "...",
			uuid:    "cafe1234-0000-0000-0000-000000000000",
			modules: bpModules("m-n2"),
		})

		// Windows reserved header.name ("CON", "NUL.txt") -> must NOT produce Windows reserved ID
		writeTestPack(t, root, testPackSpec{
			relDir:  "nasty-3/---/bp",
			name:    "CON",
			uuid:    "beef5678-0000-0000-0000-000000000000",
			modules: bpModules("m-n3"),
		})

		// Adversarial: folder sanitizes to empty, header.name sanitizes to empty, AND header.uuid is a Windows reserved name ("CON")!
		writeTestPack(t, root, testPackSpec{
			relDir:  "nasty-4/---/bp",
			name:    "§c...",
			uuid:    "CON",
			modules: bpModules("m-n4"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 7 {
			t.Fatalf("len(addons) = %d, want 7", len(addons))
		}

		seen := make(map[string]bool)
		idsByRel := make(map[string]string)
		for _, a := range addons {
			if a.ID == "" {
				t.Errorf("empty Addon.ID for %+v", a)
			}
			if isWindowsReservedName(a.ID) {
				t.Errorf("Addon.ID %q is a Windows reserved device name! (addon=%+v)", a.ID, a)
			}
			if strings.ContainsAny(a.ID, `:/\*?"<>|§ `) {
				t.Errorf("Addon.ID %q contains unsafe characters", a.ID)
			}
			lowerID := strings.ToLower(a.ID)
			if seen[lowerID] {
				t.Errorf("duplicate case-insensitive Addon.ID %q", a.ID)
			}
			seen[lowerID] = true
			idsByRel[filepath.ToSlash(a.Behavior[0].RelPath)] = a.ID
		}

		if idsByRel["nasty-1/---/bp"] != "My-Bad-Pack-Name" {
			t.Errorf("nasty-1 ID = %q, want My-Bad-Pack-Name", idsByRel["nasty-1/---/bp"])
		}
		if idsByRel["nasty-2/---/bp"] != "cafe1234" {
			t.Errorf("nasty-2 ID = %q, want cafe1234", idsByRel["nasty-2/---/bp"])
		}
		if idsByRel["nasty-3/---/bp"] != "beef5678" {
			t.Errorf("nasty-3 ID = %q, want beef5678", idsByRel["nasty-3/---/bp"])
		}
		wantPackNameIDs := []string{
			idsByRel["same-name-1/---/bp"],
			idsByRel["same-name-2/---/bp"],
			idsByRel["same-name-3/---/bp"],
		}
		if !reflect.DeepEqual(wantPackNameIDs, []string{"pack.name", "pack.name-2", "pack.name-3"}) {
			t.Errorf("pack.name collision IDs = %v, want [pack.name pack.name-2 pack.name-3]", wantPackNameIDs)
		}
	})

	t.Run("manifest.json as directory containing a real pack, empty manifest.json, mixed-case Manifest.json", func(t *testing.T) {
		// 1. manifest.json as directory with a real pack inside it + mixed-case Manifest.json sibling
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "weird/manifest.json",
			name:    "Inside Dir Named Manifest",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m1"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "mixed-case",
			manifestName: "MaNiFeSt.JsOn",
			name:         "Mixed Case",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      rpModules("m2"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons error = %v", err)
		}
		if len(addons) != 2 {
			t.Fatalf("len(addons) = %d, want 2; got %+v", len(addons), addons)
		}

		// 2. Empty manifest.json must fail with ErrInvalidManifest
		emptyRoot := t.TempDir()
		writeRawManifest(t, filepath.Join(emptyRoot, "broken"), "manifest.json", nil)
		_, err = SearchAddons(emptyRoot)
		if !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("empty manifest.json err = %v, want ErrInvalidManifest", err)
		}
	})

	t.Run("non-existent rootPath, file as rootPath, empty dir", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nope")
		if _, err := SearchAddons(missing); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("non-existent rootPath err = %v, want fs.ErrNotExist", err)
		}

		filePath := filepath.Join(t.TempDir(), "not-a-dir.txt")
		if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		if _, err := SearchAddons(filePath); err == nil {
			t.Errorf("file as rootPath: expected error, got nil")
		}

		emptyDir := t.TempDir()
		if _, err := SearchAddons(emptyDir); !errors.Is(err, ErrNoAddonsFound) {
			t.Errorf("empty dir err = %v, want ErrNoAddonsFound", err)
		}
	})

	t.Run("mixed format_version 1, 2 (JSONC+BOM), and 3 packs linked across one SearchAddons call", func(t *testing.T) {
		root := t.TempDir()

		// v1 RP
		v1RP := `{
			"format_version": 1,
			"header": {
				"name": "Legacy v1 RP",
				"uuid": "f1000001-0000-0000-0000-000000000000",
				"version": [1, 0, 0]
			},
			"modules": [
				{"type": "resources", "uuid": "m-v1-rp", "version": [1, 0, 0]}
			]
		}`
		writeRawManifest(t, filepath.Join(root, "mixed-vers", "v1_rp"), "manifest.json", []byte(v1RP))

		// v2 BP with UTF-8 BOM + JSONC comments depending on v1 RP
		v2BP := "// v2 JSONC manifest\n{\n  \"format_version\": 2,\n  \"header\": {\n    \"name\": \"Modern v2 BP\",\n    \"uuid\": \"f2000002-0000-0000-0000-000000000000\",\n    \"version\": [2, 0, 0],\n    \"min_engine_version\": [1, 21, 0]\n  },\n  \"modules\": [\n    {\"type\": \"data\", \"uuid\": \"m-v2-bp\", \"version\": [2, 0, 0]}\n  ],\n  \"dependencies\": [\n    {\"uuid\": \"F1000001-0000-0000-0000-000000000000\", \"version\": [1, 0, 0]}\n  ]\n}\n"
		writeRawManifest(t, filepath.Join(root, "mixed-vers", "v2_bp"), "manifest.json", append(append([]byte(nil), utf8BOM...), []byte(v2BP)...))

		// v3 BP with string versions depending on v2 BP
		v3BP := `{
			"format_version": 3,
			"header": {
				"name": "Future v3 BP",
				"uuid": "f3000003-0000-0000-0000-000000000000",
				"version": "3.0.0",
				"min_engine_version": "1.21.100",
				"base_game_version": "*"
			},
			"modules": [
				{"type": "data", "uuid": "m-v3-d", "version": "3.0.0"},
				{"type": "script", "language": "javascript", "uuid": "m-v3-s", "version": "3.0.0", "entry": "./scripts\\sub\\..\\main.js"}
			],
			"dependencies": [
				{"uuid": "f2000002-0000-0000-0000-000000000000", "version": "2.0.0"}
			]
		}`
		writeRawManifest(t, filepath.Join(root, "mixed-vers", "v3_bp"), "manifest.json", []byte(v3BP))

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons(mixed v1/v2/v3) error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		a := addons[0]
		if a.ID != "mixed-vers" || len(a.Behavior) != 2 || len(a.Resource) != 1 {
			t.Fatalf("unexpected mixed-version addon: ID=%q BP=%d RP=%d", a.ID, len(a.Behavior), len(a.Resource))
		}
		// v3_bp is sorted after v2_bp
		if !a.Behavior[1].HasScripts || a.Behavior[1].ScriptEntry != "scripts/main.js" {
			t.Errorf("v3 BP script entry = (%v, %q), want (true, scripts/main.js)", a.Behavior[1].HasScripts, a.Behavior[1].ScriptEntry)
		}
	})

	t.Run("Windows directory junction / symlink cycle and duplicate-target protection", func(t *testing.T) {
		root := t.TempDir()
		realPackDir := writeTestPack(t, root, testPackSpec{
			relDir:  "real-addon/bp",
			name:    "Junction Test BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("m-j1"),
		})

		createDirLink := func(target, linkPath string) error {
			var jErr error
			if runtime.GOOS == "windows" {
				if jErr = junction.Create(target, linkPath); jErr == nil {
					return nil
				}
			}
			sErr := os.Symlink(target, linkPath)
			if sErr == nil {
				return nil
			}
			if jErr != nil {
				return fmt.Errorf("junction=%v, symlink=%w", jErr, sErr)
			}
			return sErr
		}

		// 1. Self/ancestor cycle: root/real-addon/loop_to_root -> root
		loopPath := filepath.Join(root, "real-addon", "loop_to_root")
		if err := createDirLink(root, loopPath); err != nil {
			t.Skipf("OS/sandbox denies directory link creation: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(loopPath) })

		// 2. Duplicate target link: root/alias_to_pack -> root/real-addon/bp (must NOT trigger ErrDuplicateUUID!)
		aliasPath := filepath.Join(root, "alias_to_pack")
		if err := createDirLink(realPackDir, aliasPath); err != nil {
			t.Skipf("OS/sandbox denies second directory link creation: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(aliasPath) })

		// 3. External target via link: externalPack outside root, linked inside root -> MUST be discovered!
		extBase := t.TempDir()
		extPackDir := writeTestPack(t, extBase, testPackSpec{
			relDir:  "ext-rp",
			name:    "External Linked RP",
			uuid:    "22222222-2222-2222-2222-222222222222",
			modules: rpModules("m-j2"),
		})
		extLinkPath := filepath.Join(root, "linked-external-rp")
		if err := createDirLink(extPackDir, extLinkPath); err != nil {
			t.Skipf("OS/sandbox denies external directory link creation: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(extLinkPath) })

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons with junctions/symlinks error = %v", err)
		}
		if len(addons) != 2 {
			t.Fatalf("len(addons) = %d, want 2 (real BP + external linked RP); got %+v", len(addons), addons)
		}
		// Sorted by ToSlash(RelPath): "linked-external-rp" < "real-addon/bp".
		// Crucially, "alias_to_pack" (alphabetically before "real-addon") must NOT steal
		// the canonical PackPath/ID of "real-addon/bp".
		if addons[0].ID != "linked-external-rp" || len(addons[0].Resource) != 1 || addons[0].Resource[0].PackPath != extLinkPath {
			t.Errorf("addons[0] = {ID:%q Resource:%+v}, want ID=linked-external-rp PackPath=%q", addons[0].ID, addons[0].Resource, extLinkPath)
		}
		if addons[1].ID != "real-addon" || len(addons[1].Behavior) != 1 || addons[1].Behavior[0].PackPath != realPackDir {
			t.Errorf("addons[1] = {ID:%q Behavior:%+v}, want ID=real-addon PackPath=%q", addons[1].ID, addons[1].Behavior, realPackDir)
		}
	})
}
