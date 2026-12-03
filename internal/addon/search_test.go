package addon

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

type testPackSpec struct {
	relDir       string
	manifestName string // defaults to "manifest.json"
	formatVer    int    // defaults to 2
	name         string
	uuid         string
	version      any // defaults to []int{1, 0, 0}
	modules      []map[string]any
	dependencies []map[string]any
}

func writeTestPack(t *testing.T, root string, spec testPackSpec) string {
	t.Helper()
	dir := root
	if spec.relDir != "" && spec.relDir != "." {
		dir = filepath.Join(root, filepath.FromSlash(spec.relDir))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", dir, err)
	}
	formatVer := spec.formatVer
	if formatVer == 0 {
		formatVer = 2
	}
	version := spec.version
	if version == nil {
		version = []int{1, 0, 0}
	}
	name := spec.name
	if name == "" {
		name = "Test Pack"
	}
	doc := map[string]any{
		"format_version": formatVer,
		"header": map[string]any{
			"name":    name,
			"uuid":    spec.uuid,
			"version": version,
		},
		"modules": spec.modules,
	}
	if len(spec.dependencies) > 0 {
		doc["dependencies"] = spec.dependencies
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	fileName := spec.manifestName
	if fileName == "" {
		fileName = ADDON_BASE_FILE_NAME
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir
}

func bpModules(uuid string) []map[string]any {
	return []map[string]any{
		{"type": "data", "uuid": uuid, "version": []int{1, 0, 0}},
	}
}

func bpScriptModules(dataUUID, scriptUUID, entry string) []map[string]any {
	return []map[string]any{
		{"type": "data", "uuid": dataUUID, "version": []int{1, 0, 0}},
		{"type": "script", "language": "javascript", "uuid": scriptUUID, "version": []int{1, 0, 0}, "entry": entry},
	}
}

func rpModules(uuid string) []map[string]any {
	return []map[string]any{
		{"type": "resources", "uuid": uuid, "version": []int{1, 0, 0}},
	}
}

func depUUID(uuid string) map[string]any {
	return map[string]any{"uuid": uuid, "version": []int{1, 0, 0}}
}

func TestShouldIgnoreDir(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{".git", true},
		{".github", true},
		{".vscode", true},
		{".hidden", true},
		{"node_modules", true},
		{"NODE_MODULES", true},
		{"build", true},
		{"Build", true},
		{"dist", true},
		{"DIST", true},
		{".", false},
		{"..", false},
		{"", false},
		{"test", false},
		{"tests", false},
		{"behavior_packs", false},
		{"resource_packs", false},
		{"src", false},
	}

	for _, tc := range tests {
		if got := ShouldIgnoreDir(tc.name); got != tc.want {
			t.Errorf("ShouldIgnoreDir(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestShouldIgnorePackFile(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{".gitignore", true},
		{".npmignore", true},
		{".prettierrc", true},
		{".prettierrc.json", true},
		{".DS_Store", true},
		{"README.md", true},
		{"CHANGELOG.MD", true},
		{"notes.Md", true},
		{"LICENSE", true},
		{"license", true},
		{"LICENSE.txt", true},
		{"LICENSE.md", true},
		{"package.json", true},
		{"package-lock.json", true},
		{"pnpm-lock.yaml", true},
		{"yarn.lock", true},
		{"tsconfig.json", true},
		{"akhsync.config.json", true},
		{"akhsync.config.ts", true},
		{"eslint.config.js", true},
		{"vitest.config.ts", true},
		{"esbuild.build.js", true},
		{"esbuild.watch.js", true},
		{"go.mod", true},
		{"go.sum", true},
		{"manifest.json", false},
		{"pack_icon.png", false},
		{"main.js", false},
		{"esbuild.js", false},
		{"esbuild..js", false},
		{"en_US.lang", false},
		{"", false},
		{".", false},
		{"..", false},
	}

	for _, tc := range tests {
		if got := ShouldIgnorePackFile(tc.name); got != tc.want {
			t.Errorf("ShouldIgnorePackFile(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSearchAddons_GroupingTopologies(t *testing.T) {
	t.Run("BP depends on RP", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "my-addon/behavior_packs",
			name:         "My BP",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("22222222-2222-2222-2222-222222222222")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "my-addon/resource_packs",
			name:    "My RP",
			uuid:    "22222222-2222-2222-2222-222222222222",
			modules: rpModules("22222222-bbbb-2222-2222-222222222222"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		a := addons[0]
		if a.ID != "my-addon" {
			t.Errorf("ID = %q, want %q", a.ID, "my-addon")
		}
		if a.Name != "My BP" {
			t.Errorf("Name = %q, want %q", a.Name, "My BP")
		}
		if a.Version.String() != "1.0.0" {
			t.Errorf("Version = %q, want %q", a.Version.String(), "1.0.0")
		}
		if !a.HasBehavior() || !a.HasResource() {
			t.Errorf("HasBehavior=%v HasResource=%v, want both true", a.HasBehavior(), a.HasResource())
		}
		if len(a.Behavior) != 1 || len(a.Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 1", len(a.Behavior), len(a.Resource))
		}
		if len(a.PackPaths()) != 2 {
			t.Errorf("len(PackPaths()) = %d, want 2", len(a.PackPaths()))
		}
	})

	t.Run("RP depends on BP (reverse dependency)", func(t *testing.T) {
		root := t.TempDir()
		// BP is alphabetically before RP and does NOT list RP in dependencies.
		writeTestPack(t, root, testPackSpec{
			relDir:  "alpha_bp",
			name:    "Alpha BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "zeta_rp",
			name:         "Zeta RP",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      rpModules("22222222-bbbb-2222-2222-222222222222"),
			dependencies: []map[string]any{depUUID("11111111-1111-1111-1111-111111111111")},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 1 || len(addons[0].Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 1", len(addons[0].Behavior), len(addons[0].Resource))
		}
	})

	t.Run("BP2 depends on BP1", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "bp1",
			name:    "BP1",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "bp2",
			name:         "BP2",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      bpModules("22222222-aaaa-2222-2222-222222222222"),
			dependencies: []map[string]any{depUUID("11111111-1111-1111-1111-111111111111")},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 2 || addons[0].HasResource() {
			t.Fatalf("Behavior=%d HasResource=%v, want 2 and false", len(addons[0].Behavior), addons[0].HasResource())
		}
	})

	t.Run("Transitive chain BP1 -> RP1 -> RP2", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "chain/bp1",
			name:         "BP1",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("22222222-2222-2222-2222-222222222222")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "chain/rp1",
			name:         "RP1",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      rpModules("22222222-bbbb-2222-2222-222222222222"),
			dependencies: []map[string]any{depUUID("33333333-3333-3333-3333-333333333333")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "chain/rp2",
			name:    "RP2",
			uuid:    "33333333-3333-3333-3333-333333333333",
			modules: rpModules("33333333-cccc-3333-3333-333333333333"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 1 || len(addons[0].Resource) != 2 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 2", len(addons[0].Behavior), len(addons[0].Resource))
		}
		if addons[0].ID != "chain" {
			t.Errorf("ID = %q, want %q", addons[0].ID, "chain")
		}
	})

	t.Run("Bidirectional BP1 <-> RP1", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "bi/bp",
			name:         "BP",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("22222222-2222-2222-2222-222222222222")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "bi/rp",
			name:         "RP",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      rpModules("22222222-bbbb-2222-2222-222222222222"),
			dependencies: []map[string]any{depUUID("11111111-1111-1111-1111-111111111111")},
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 1 || len(addons[0].Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 1", len(addons[0].Behavior), len(addons[0].Resource))
		}
	})

	t.Run("Shared dependency BP1 -> RP1 <- BP2", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "bp1",
			name:         "BP1",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("33333333-3333-3333-3333-333333333333")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "bp2",
			name:         "BP2",
			uuid:         "22222222-2222-2222-2222-222222222222",
			modules:      bpModules("22222222-aaaa-2222-2222-222222222222"),
			dependencies: []map[string]any{depUUID("33333333-3333-3333-3333-333333333333")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "rp1",
			name:    "RP1",
			uuid:    "33333333-3333-3333-3333-333333333333",
			modules: rpModules("33333333-bbbb-3333-3333-333333333333"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 2 || len(addons[0].Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 2 and 1", len(addons[0].Behavior), len(addons[0].Resource))
		}
	})

	t.Run("Unlinked sibling BP and RP stay separate (Option B)", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "same-folder/behavior_packs",
			name:    "Unlinked BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "same-folder/resource_packs",
			name:    "Unlinked RP",
			uuid:    "22222222-2222-2222-2222-222222222222",
			modules: rpModules("22222222-bbbb-2222-2222-222222222222"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 2 {
			t.Fatalf("len(addons) = %d, want 2 (unlinked sibling packs must remain separate)", len(addons))
		}
		if !addons[0].HasBehavior() || addons[0].HasResource() {
			t.Errorf("addons[0] should be BP-only, got BP=%d RP=%d", len(addons[0].Behavior), len(addons[0].Resource))
		}
		if addons[1].HasBehavior() || !addons[1].HasResource() {
			t.Errorf("addons[1] should be RP-only, got BP=%d RP=%d", len(addons[1].Behavior), len(addons[1].Resource))
		}
		if addons[0].ID != "same-folder" || addons[1].ID != "same-folder-2" {
			t.Errorf("IDs = [%q, %q], want [%q, %q]", addons[0].ID, addons[1].ID, "same-folder", "same-folder-2")
		}
	})

	t.Run("Case-insensitive UUID match", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:       "bp",
			name:         "BP",
			uuid:         "ABCDEF01-2345-6789-ABCD-EF0123456789",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("fedcba98-7654-3210-fedc-ba9876543210")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "rp",
			name:    "RP",
			uuid:    "FEDCBA98-7654-3210-FEDC-BA9876543210",
			modules: rpModules("22222222-bbbb-2222-2222-222222222222"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if addons[0].Behavior[0].UUID != "abcdef01-2345-6789-abcd-ef0123456789" {
			t.Errorf("normalized BP UUID = %q", addons[0].Behavior[0].UUID)
		}
		if addons[0].Resource[0].UUID != "fedcba98-7654-3210-fedc-ba9876543210" {
			t.Errorf("normalized RP UUID = %q", addons[0].Resource[0].UUID)
		}
	})
}

func TestSearchAddons_LayoutsAndIgnoredDirs(t *testing.T) {
	t.Run("Flat root pack", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "my-flat-pack")
		writeTestPack(t, root, testPackSpec{
			relDir:  ".",
			name:    "Flat Pack",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"),
		})
		// Decoy manifest inside ignored dir and subpack dir under flat root must not be scanned.
		writeTestPack(t, root, testPackSpec{
			relDir:  ".git/decoy",
			name:    "Git Decoy",
			uuid:    "11111111-1111-1111-1111-111111111111", // would collide if scanned!
			modules: bpModules("99999999-aaaa-9999-9999-999999999999"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		a := addons[0]
		if a.ID != "my-flat-pack" {
			t.Errorf("ID = %q, want %q", a.ID, "my-flat-pack")
		}
		if a.Behavior[0].RelPath != "." {
			t.Errorf("RelPath = %q, want %q", a.Behavior[0].RelPath, ".")
		}
		if !a.Behavior[0].HasScripts || a.Behavior[0].ScriptEntry != "scripts/main.js" {
			t.Errorf("HasScripts=%v ScriptEntry=%q, want true and scripts/main.js", a.Behavior[0].HasScripts, a.Behavior[0].ScriptEntry)
		}
	})

	t.Run("Flat root inside generic src dir uses parent dir name", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "cool-project", "src")
		writeTestPack(t, root, testPackSpec{
			relDir:  ".",
			name:    "Cool Pack",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: rpModules("11111111-aaaa-1111-1111-111111111111"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "cool-project" {
			t.Fatalf("got addons=%+v, want ID=cool-project", addons)
		}
	})

	t.Run("Ignored directories skipped but test/tests scanned", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "tests/real-pack",
			name:    "Real Pack",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})
		for _, ignored := range []string{".git", ".vscode", "node_modules/pkg", "build/out", "dist/out"} {
			writeTestPack(t, root, testPackSpec{
				relDir:  ignored,
				name:    "Ignored " + ignored,
				uuid:    "11111111-1111-1111-1111-111111111111", // duplicate UUID proves it was skipped
				modules: bpModules("99999999-aaaa-9999-9999-999999999999"),
			})
		}

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if addons[0].ID != "real-pack" {
			t.Errorf("ID = %q, want %q", addons[0].ID, "real-pack")
		}
		wantRel := filepath.Join("tests", "real-pack")
		if addons[0].Behavior[0].RelPath != wantRel {
			t.Errorf("RelPath = %q, want %q", addons[0].Behavior[0].RelPath, wantRel)
		}
	})

	t.Run("world_template skipped while nested BP and RP are found", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir: "my-world",
			name:   "World Template",
			uuid:   "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
			modules: []map[string]any{
				{"type": "world_template", "uuid": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "version": []int{1, 0, 0}},
			},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:       "my-world/behavior_packs/wt_bp",
			name:         "WT BP",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      bpModules("11111111-aaaa-1111-1111-111111111111"),
			dependencies: []map[string]any{depUUID("22222222-2222-2222-2222-222222222222")},
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "my-world/resource_packs/wt_rp",
			name:    "WT RP",
			uuid:    "22222222-2222-2222-2222-222222222222",
			modules: rpModules("22222222-bbbb-2222-2222-222222222222"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 {
			t.Fatalf("len(addons) = %d, want 1", len(addons))
		}
		if len(addons[0].Behavior) != 1 || len(addons[0].Resource) != 1 {
			t.Fatalf("Behavior=%d Resource=%d, want 1 and 1", len(addons[0].Behavior), len(addons[0].Resource))
		}
	})

	t.Run("Non-Minecraft PWA manifest at root is skipped and nested pack is found", func(t *testing.T) {
		root := t.TempDir()
		pwa := `{"name":"My Web App","short_name":"WebApp","start_url":"/","display":"standalone"}`
		if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(pwa), 0o644); err != nil {
			t.Fatalf("write pwa manifest: %v", err)
		}
		writeTestPack(t, root, testPackSpec{
			relDir:  "packs/actual-bp",
			name:    "Actual BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "actual-bp" {
			t.Fatalf("got addons=%+v, want single addon actual-bp", addons)
		}
	})

	t.Run("Commented JSONC+BOM PWA manifest at root is skipped and nested pack is found", func(t *testing.T) {
		root := t.TempDir()
		pwa := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`// web app manifest
{
  /* metadata */
  "name": "My Web App",
  "start_url": "https://example.com/"
}`)...)
		if err := os.WriteFile(filepath.Join(root, "manifest.json"), pwa, 0o644); err != nil {
			t.Fatalf("write pwa manifest: %v", err)
		}
		writeTestPack(t, root, testPackSpec{
			relDir:  "packs/actual-bp",
			name:    "Actual BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "actual-bp" {
			t.Fatalf("got addons=%+v, want single addon actual-bp", addons)
		}
	})

	t.Run("Case-insensitive Manifest.json and manifest.json directory", func(t *testing.T) {
		root := t.TempDir()
		// Create a directory named manifest.json alongside a real pack.
		if err := os.MkdirAll(filepath.Join(root, "decoy", "manifest.json"), 0o755); err != nil {
			t.Fatalf("mkdir manifest.json dir: %v", err)
		}
		writeTestPack(t, root, testPackSpec{
			relDir:       "mixed-case-pack",
			manifestName: "Manifest.JSON",
			name:         "Mixed Case Pack",
			uuid:         "11111111-1111-1111-1111-111111111111",
			modules:      rpModules("11111111-aaaa-1111-1111-111111111111"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "mixed-case-pack" {
			t.Fatalf("got addons=%+v, want mixed-case-pack", addons)
		}
	})
}

func TestSearchAddons_Errors(t *testing.T) {
	t.Run("Duplicate UUID returns ErrDuplicateUUID", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "pack-a",
			name:    "Pack A",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("aaaa1111-1111-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "pack-b",
			name:    "Pack B",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: rpModules("bbbb2222-2222-2222-2222-222222222222"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrDuplicateUUID) {
			t.Fatalf("err = %v, want ErrDuplicateUUID", err)
		}
	})

	t.Run("Case-insensitive duplicate UUID returns ErrDuplicateUUID", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "pack-a",
			name:    "Pack A",
			uuid:    "abcdef01-1111-1111-1111-111111111111",
			modules: bpModules("aaaa1111-1111-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "pack-b",
			name:    "Pack B",
			uuid:    "ABCDEF01-1111-1111-1111-111111111111",
			modules: rpModules("bbbb2222-2222-2222-2222-222222222222"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrDuplicateUUID) {
			t.Fatalf("err = %v, want ErrDuplicateUUID", err)
		}
	})

	t.Run("Mixed behavior and resource modules returns ErrMixedPackType", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir: "mixed",
			name:   "Mixed Pack",
			uuid:   "11111111-1111-1111-1111-111111111111",
			modules: []map[string]any{
				{"type": "data", "uuid": "aaaa1111-1111-1111-1111-111111111111", "version": []int{1, 0, 0}},
				{"type": "resources", "uuid": "bbbb2222-2222-2222-2222-222222222222", "version": []int{1, 0, 0}},
			},
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrMixedPackType) {
			t.Fatalf("err = %v, want ErrMixedPackType", err)
		}
	})

	t.Run("Invalid script entry returns ErrInvalidScriptEntry", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "bad-script",
			name:    "Bad Script Pack",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpScriptModules("aaaa1111-1111-1111-1111-111111111111", "bbbb2222-2222-2222-2222-222222222222", "../escape.js"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrInvalidScriptEntry) {
			t.Fatalf("err = %v, want ErrInvalidScriptEntry", err)
		}
	})

	t.Run("Empty directory returns ErrNoAddonsFound", func(t *testing.T) {
		root := t.TempDir()
		_, err := SearchAddons(root)
		if !errors.Is(err, ErrNoAddonsFound) {
			t.Fatalf("err = %v, want ErrNoAddonsFound", err)
		}
	})

	t.Run("Only skin_pack returns ErrNoAddonsFound", func(t *testing.T) {
		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir: "skins",
			name:   "Skin Pack",
			uuid:   "11111111-1111-1111-1111-111111111111",
			modules: []map[string]any{
				{"type": "skin_pack", "uuid": "22222222-2222-2222-2222-222222222222", "version": []int{1, 0, 0}},
			},
		})
		_, err := SearchAddons(root)
		if !errors.Is(err, ErrNoAddonsFound) {
			t.Fatalf("err = %v, want ErrNoAddonsFound", err)
		}
	})

	t.Run("Missing rootPath returns fs.ErrNotExist", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		_, err := SearchAddons(missing)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v, want fs.ErrNotExist", err)
		}
	})

	t.Run("Empty rootPath returns fs.ErrNotExist", func(t *testing.T) {
		_, err := SearchAddons("")
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v, want fs.ErrNotExist", err)
		}
	})

	t.Run("Broken Minecraft manifest with mixed-case top-level key returns ErrInvalidManifest", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"Format_Version": 2}`), 0o644); err != nil {
			t.Fatalf("write broken manifest: %v", err)
		}
		writeTestPack(t, root, testPackSpec{
			relDir:  "packs/valid-bp",
			name:    "Valid BP",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})

		_, err := SearchAddons(root)
		if !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("err = %v, want ErrInvalidManifest", err)
		}
	})

	t.Run("File as rootPath returns error", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "file.txt")
		if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		_, err := SearchAddons(f)
		if err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("err = %v, want 'not a directory' error", err)
		}
	})
}

func TestAddonIDSanitizationAndCollisions(t *testing.T) {
	t.Run("sanitizeAddonID table", func(t *testing.T) {
		tests := []struct {
			in   string
			want string
		}{
			{"my-addon", "my-addon"},
			{"§a§lMy:Bad/Pack*Name?", "My-Bad-Pack-Name"},
			{"  spaces   everywhere  ", "spaces-everywhere"},
			{"...leading.and.trailing...", "leading.and.trailing"},
			{"...", ""},
			{"   ", ""},
			{"🔥🔥🔥", ""},
			{"§a§l", ""},
			{"CON", ""},
			{"nul.txt", ""},
			{"日本語パック", "日本語パック"},
			{`a:b/c\d*e?f"g<h>i|j`, "a-b-c-d-e-f-g-h-i-j"},
		}
		for _, tc := range tests {
			if got := sanitizeAddonID(tc.in); got != tc.want {
				t.Errorf("sanitizeAddonID(%q) = %q, want %q", tc.in, got, tc.want)
			}
		}
	})

	t.Run("shortUUID guards Windows reserved device names", func(t *testing.T) {
		tests := []struct {
			uuid string
			want string
		}{
			{"NUL", "addon-nul"},
			{"con", "addon-con"},
			{"COM1", "addon-com1"},
			{"---", "addon"},
			{"deadbeef-1234-5678-90ab-cdef12345678", "deadbeef"},
		}
		for _, tc := range tests {
			if got := shortUUID(tc.uuid); got != tc.want {
				t.Errorf("shortUUID(%q) = %q, want %q", tc.uuid, got, tc.want)
			}
		}

		root := t.TempDir()
		writeTestPack(t, root, testPackSpec{
			relDir:  "group/🔥🔥🔥",
			name:    "...",
			uuid:    "NUL",
			modules: rpModules("33333333-bbbb-3333-3333-333333333333"),
		})
		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "addon-nul" {
			t.Fatalf("got addons=%+v, want ID=addon-nul", addons)
		}
	})

	t.Run("Formatting codes, fallback to UUID prefix, and collision suffixes", func(t *testing.T) {
		root := t.TempDir()
		// Two addons whose folder names collide after sanitization.
		writeTestPack(t, root, testPackSpec{
			relDir:  "group-a/§aMy Pack",
			name:    "Pack One",
			uuid:    "11111111-1111-1111-1111-111111111111",
			modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
		})
		writeTestPack(t, root, testPackSpec{
			relDir:  "group-b/My Pack",
			name:    "Pack Two",
			uuid:    "22222222-2222-2222-2222-222222222222",
			modules: bpModules("22222222-aaaa-2222-2222-222222222222"),
		})
		// Symbols-only folder AND symbols-only name -> falls back to 8-char UUID prefix.
		writeTestPack(t, root, testPackSpec{
			relDir:  "group-c/🔥🔥🔥",
			name:    "§c...",
			uuid:    "deadbeef-3333-3333-3333-333333333333",
			modules: rpModules("33333333-bbbb-3333-3333-333333333333"),
		})

		addons, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("SearchAddons() error = %v", err)
		}
		if len(addons) != 3 {
			t.Fatalf("len(addons) = %d, want 3", len(addons))
		}
		gotIDs := []string{addons[0].ID, addons[1].ID, addons[2].ID}
		wantIDs := []string{"My-Pack", "My-Pack-2", "deadbeef"}
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Errorf("IDs = %v, want %v", gotIDs, wantIDs)
		}
	})
}

func TestSearchAddons_DeterministicOrdering(t *testing.T) {
	root := t.TempDir()
	writeTestPack(t, root, testPackSpec{
		relDir:       "z-addon/bp2",
		name:         "Z BP2",
		uuid:         "44444444-4444-4444-4444-444444444444",
		modules:      bpModules("44444444-aaaa-4444-4444-444444444444"),
		dependencies: []map[string]any{depUUID("33333333-3333-3333-3333-333333333333")},
	})
	writeTestPack(t, root, testPackSpec{
		relDir:  "z-addon/bp1",
		name:    "Z BP1",
		uuid:    "33333333-3333-3333-3333-333333333333",
		modules: bpModules("33333333-aaaa-3333-3333-333333333333"),
	})
	writeTestPack(t, root, testPackSpec{
		relDir:  "a-addon/rp",
		name:    "A RP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		version: "2.3.4",
		modules: rpModules("11111111-bbbb-1111-1111-111111111111"),
	})

	first, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("len(addons) = %d, want 2", len(first))
	}
	if first[0].ID != "a-addon" || first[1].ID != "z-addon" {
		t.Fatalf("order = [%q, %q], want [a-addon, z-addon]", first[0].ID, first[1].ID)
	}
	if first[0].Name != "A RP" || first[0].Version.String() != "2.3.4" {
		t.Errorf("RP-only addon Name=%q Version=%q, want A RP / 2.3.4", first[0].Name, first[0].Version.String())
	}
	if first[1].Name != "Z BP1" {
		t.Errorf("multi-BP addon representative Name = %q, want Z BP1", first[1].Name)
	}

	for run := 0; run < 10; run++ {
		again, err := SearchAddons(root)
		if err != nil {
			t.Fatalf("run %d error = %v", run, err)
		}
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("run %d produced different ordering:\nfirst=%+v\nagain=%+v", run, first, again)
		}
	}
}

func TestSearchAddons_SymlinkCycleProtection(t *testing.T) {
	root := t.TempDir()
	writeTestPack(t, root, testPackSpec{
		relDir:  "real/bp",
		name:    "Real BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})

	loopLink := filepath.Join(root, "real", "loop_to_root")
	if err := os.Symlink(root, loopLink); err != nil {
		if runtime.GOOS == "windows" {
			if out, jErr := exec.Command("cmd", "/c", "mklink", "/J", loopLink, root).CombinedOutput(); jErr != nil {
				t.Skipf("symlink and junction creation not permitted: symlink=%v, mklink=%v (%s)", err, jErr, strings.TrimSpace(string(out)))
			}
		} else {
			t.Skipf("symlink creation not permitted in this environment: %v", err)
		}
	}
	t.Cleanup(func() {
		_ = os.Remove(loopLink)
	})

	addons, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() with symlink/junction loop error = %v", err)
	}
	if len(addons) != 1 || addons[0].ID != "real" {
		t.Fatalf("got addons=%+v, want single addon real", addons)
	}
}

func TestSearchAddons_IgnoresBedrockWorldDir(t *testing.T) {
	root := t.TempDir()

	// Real source addon
	writeTestPack(t, root, testPackSpec{
		relDir:  "src/my-addon/behavior_packs",
		name:    "My Addon BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})

	// Bedrock world directory containing level.dat, db/, and a duplicate installed pack
	worldDir := filepath.Join(root, "world")
	if err := os.MkdirAll(filepath.Join(worldDir, "db"), 0o755); err != nil {
		t.Fatalf("mkdir world/db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(worldDir, "level.dat"), []byte("dummy"), 0o644); err != nil {
		t.Fatalf("write level.dat: %v", err)
	}
	writeTestPack(t, root, testPackSpec{
		relDir:  "world/behavior_packs/installed-copy",
		name:    "Installed Copy",
		uuid:    "11111111-1111-1111-1111-111111111111", // would trigger ErrDuplicateUUID if scanned
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})

	// world_template WITH level.dat + db/ MUST still have its nested BP/RP scanned
	wtDir := writeTestPack(t, root, testPackSpec{
		relDir: "templates/island",
		name:   "Island Template",
		uuid:   "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		modules: []map[string]any{
			{"type": "world_template", "uuid": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "version": []int{1, 0, 0}},
		},
	})
	if err := os.MkdirAll(filepath.Join(wtDir, "db"), 0o755); err != nil {
		t.Fatalf("mkdir template/db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, "level.dat"), []byte("dummy"), 0o644); err != nil {
		t.Fatalf("write template level.dat: %v", err)
	}
	writeTestPack(t, root, testPackSpec{
		relDir:  "templates/island/behavior_packs/island_bp",
		name:    "Island BP",
		uuid:    "22222222-2222-2222-2222-222222222222",
		modules: bpModules("22222222-aaaa-2222-2222-222222222222"),
	})

	addons, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(addons) != 2 {
		t.Fatalf("len(addons) = %d, want 2 (src/my-addon and templates/island); got %+v", len(addons), addons)
	}
	if addons[0].ID != "my-addon" || addons[1].ID != "island_bp" {
		t.Errorf("IDs = [%q, %q], want [my-addon, island_bp]", addons[0].ID, addons[1].ID)
	}
}

func TestSearchAddonsWithOptions_IgnoreDirs(t *testing.T) {
	root := t.TempDir()
	writeTestPack(t, root, testPackSpec{
		relDir:  "packs/real-bp",
		name:    "Real BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})
	// Ignored by basename (case-insensitive)
	writeTestPack(t, root, testPackSpec{
		relDir:  "Custom_World/bp",
		name:    "World BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("99999999-aaaa-9999-9999-999999999999"),
	})
	// Ignored by relative path
	writeTestPack(t, root, testPackSpec{
		relDir:  "nested/skip_me/bp",
		name:    "Rel Ignored BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("88888888-aaaa-8888-8888-888888888888"),
	})
	// Ignored by absolute path
	absIgnored := filepath.Join(root, "abs_skip")
	writeTestPack(t, root, testPackSpec{
		relDir:  "abs_skip/bp",
		name:    "Abs Ignored BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("77777777-aaaa-7777-7777-777777777777"),
	})

	addons, err := SearchAddonsWithOptions(root, SearchOptions{
		IgnoreDirs: []string{"custom_world", "nested/SKIP_ME", absIgnored, filepath.Base(root)},
	})
	if err != nil {
		t.Fatalf("SearchAddonsWithOptions() error = %v", err)
	}
	if len(addons) != 1 || addons[0].ID != "real-bp" {
		t.Fatalf("got addons=%+v, want single addon real-bp", addons)
	}
}

func TestSearchAddons_SymlinkDoesNotStealCanonicalPath(t *testing.T) {
	root := t.TempDir()
	realDir := writeTestPack(t, root, testPackSpec{
		relDir:  "z-real/bp",
		name:    "Z Real BP",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})

	// Same-level symlink sorting alphabetically before z-real
	topAlias := filepath.Join(root, "a-top-alias")
	if err := os.Symlink(realDir, topAlias); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(topAlias) })

	// Cross-subtree symlink inside earlier sibling dir pointing to z-real/bp
	nestedDir := filepath.Join(root, "a-nested")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir a-nested: %v", err)
	}
	nestedAlias := filepath.Join(nestedDir, "link-to-z")
	if err := os.Symlink(realDir, nestedAlias); err != nil {
		t.Skipf("nested symlink creation not permitted: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(nestedAlias) })

	addons, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(addons) != 1 {
		t.Fatalf("len(addons) = %d, want 1; got %+v", len(addons), addons)
	}
	if addons[0].ID != "z-real" {
		t.Errorf("ID = %q, want %q", addons[0].ID, "z-real")
	}
	if addons[0].Behavior[0].PackPath != realDir {
		t.Errorf("PackPath = %q, want canonical %q", addons[0].Behavior[0].PackPath, realDir)
	}
	wantRel := filepath.Join("z-real", "bp")
	if addons[0].Behavior[0].RelPath != wantRel {
		t.Errorf("RelPath = %q, want %q", addons[0].Behavior[0].RelPath, wantRel)
	}
}

func TestSearchAddons_V1ClientDataAndLegacyJavascript(t *testing.T) {
	root := t.TempDir()
	writeTestPack(t, root, testPackSpec{
		relDir:    "v1-client-data",
		formatVer: 1,
		name:      "V1 Client Data BP",
		uuid:      "11111111-1111-1111-1111-111111111111",
		modules: []map[string]any{
			{"type": "client_data", "uuid": "11111111-aaaa-1111-1111-111111111111", "version": []int{1, 0, 0}},
		},
	})
	writeTestPack(t, root, testPackSpec{
		relDir: "legacy-js",
		name:   "Legacy JS BP",
		uuid:   "22222222-2222-2222-2222-222222222222",
		modules: []map[string]any{
			{"type": "javascript", "uuid": "22222222-aaaa-2222-2222-222222222222", "version": []int{1, 0, 0}, "entry": "scripts/main.js"},
		},
	})

	addons, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(addons) != 2 {
		t.Fatalf("len(addons) = %d, want 2; got %+v", len(addons), addons)
	}
	// Sorted by RelPath: "legacy-js" < "v1-client-data"
	if addons[0].ID != "legacy-js" || !addons[0].HasBehavior() || !addons[0].Behavior[0].HasScripts || addons[0].Behavior[0].ScriptEntry != "scripts/main.js" {
		t.Errorf("unexpected legacy-js addon: %+v", addons[0])
	}
	if addons[1].ID != "v1-client-data" || !addons[1].HasBehavior() || addons[1].Behavior[0].HasScripts {
		t.Errorf("unexpected v1-client-data addon: %+v", addons[1])
	}
}

func TestSearchAddons_CrossPlatformSlashSorting(t *testing.T) {
	root := t.TempDir()
	// '/' (47) < 'A' (65) < '\' (92), so slash-normalized sorting must always place
	// "pack/bp" before "packA/bp" on both Unix and Windows.
	writeTestPack(t, root, testPackSpec{
		relDir:  "packA/bp",
		name:    "Pack A",
		uuid:    "22222222-2222-2222-2222-222222222222",
		modules: bpModules("22222222-aaaa-2222-2222-222222222222"),
	})
	writeTestPack(t, root, testPackSpec{
		relDir:  "pack/bp",
		name:    "Pack Base",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})

	addons, err := SearchAddons(root)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(addons) != 2 {
		t.Fatalf("len(addons) = %d, want 2", len(addons))
	}
	if addons[0].ID != "pack" || addons[1].ID != "packA" {
		t.Errorf("order = [%q, %q], want [pack, packA]", addons[0].ID, addons[1].ID)
	}
}

func TestSearchAddons_BrokenManifestSymlinkReturnsError(t *testing.T) {
	root := t.TempDir()
	packDir := filepath.Join(root, "broken-link-pack")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	brokenLink := filepath.Join(packDir, "manifest.json")
	if err := os.Symlink(filepath.Join(root, "does-not-exist.json"), brokenLink); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(brokenLink) })

	_, err := SearchAddons(root)
	if err == nil {
		t.Fatalf("expected error for broken manifest.json symlink, got nil")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want wrapping fs.ErrNotExist", err)
	}
}

func TestDeriveFromRootDir_MultipleGenericParentsAndIDLengthCap(t *testing.T) {
	base := t.TempDir()
	nestedRoot := filepath.Join(base, "multi-generic-proj", "src", "behavior_packs")
	writeTestPack(t, nestedRoot, testPackSpec{
		relDir:  ".",
		name:    "Nested Generic",
		uuid:    "11111111-1111-1111-1111-111111111111",
		modules: bpModules("11111111-aaaa-1111-1111-111111111111"),
	})
	addons, err := SearchAddons(nestedRoot)
	if err != nil {
		t.Fatalf("SearchAddons() error = %v", err)
	}
	if len(addons) != 1 || addons[0].ID != "multi-generic-proj" {
		t.Fatalf("got addons=%+v, want ID=multi-generic-proj", addons)
	}

	// Length cap: ASCII > 128 bytes
	longASCII := strings.Repeat("a", 127) + "." + strings.Repeat("b", 50)
	gotASCII := sanitizeAddonID(longASCII)
	if len(gotASCII) == 0 || len(gotASCII) > maxAddonIDBytes {
		t.Errorf("len(sanitizeAddonID(longASCII)) = %d, want (0, %d]", len(gotASCII), maxAddonIDBytes)
	}
	if strings.HasSuffix(gotASCII, ".") || strings.HasSuffix(gotASCII, "-") {
		t.Errorf("sanitized ID must not end with dot/hyphen: %q", gotASCII)
	}

	// Length cap: multi-byte UTF-8 > 128 bytes must stay valid UTF-8
	longJP := strings.Repeat("日本語", 50) // 450 bytes
	gotJP := sanitizeAddonID(longJP)
	if len(gotJP) == 0 || len(gotJP) > maxAddonIDBytes {
		t.Errorf("len(sanitizeAddonID(longJP)) = %d, want (0, %d]", len(gotJP), maxAddonIDBytes)
	}
	if !utf8.ValidString(gotJP) {
		t.Errorf("sanitized UTF-8 ID is not valid UTF-8: %q", gotJP)
	}
}
