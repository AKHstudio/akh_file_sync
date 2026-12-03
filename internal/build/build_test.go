package build

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/config"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	junction "github.com/nyaosorg/go-windows-junction"
)

func newTestConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	cfg := config.Config{
		RootDir:      root,
		SrcDir:       filepath.Join(root, "src"),
		BuildDir:     filepath.Join(root, "build"),
		DistDir:      filepath.Join(root, "dist"),
		WorldDirName: "world",
		WorldDir:     filepath.Join(root, "world"),
	}

	if err := os.MkdirAll(cfg.SrcDir, 0o755); err != nil {
		t.Fatalf("failed make a src directory: %v", err)
	}

	return cfg
}

func writePackManifest(t *testing.T, packDir, name, uuid string, modules []map[string]any, deps []map[string]any) {
	t.Helper()
	doc := map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":    name,
			"uuid":    uuid,
			"version": []int{1, 0, 0},
		},
		"modules": modules,
	}
	if len(deps) > 0 {
		doc["dependencies"] = deps
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(packDir, "manifest.json"), string(b))
}

func rpModules(uuid string) []map[string]any {
	return []map[string]any{
		{"type": "resources", "uuid": uuid, "version": []int{1, 0, 0}},
	}
}

func bpDataModules(uuid string) []map[string]any {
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

func depPack(uuid string) map[string]any {
	return map[string]any{"uuid": uuid, "version": []int{1, 0, 0}}
}

func TestPackOutDir(t *testing.T) {
	buildDir := filepath.Join("root", "build")
	if got, want := PackOutDir(buildDir, "my-addon", addon.PackTypeBehavior, 0), filepath.Join(buildDir, "my-addon", "behavior_packs"); got != want {
		t.Errorf("PackOutDir(BP, 0) = %q, want %q", got, want)
	}
	if got, want := PackOutDir(buildDir, "my-addon", addon.PackTypeBehavior, 1), filepath.Join(buildDir, "my-addon", "behavior_packs_2"); got != want {
		t.Errorf("PackOutDir(BP, 1) = %q, want %q", got, want)
	}
	if got, want := PackOutDir(buildDir, "my-addon", addon.PackTypeResource, 0), filepath.Join(buildDir, "my-addon", "resource_packs"); got != want {
		t.Errorf("PackOutDir(RP, 0) = %q, want %q", got, want)
	}
	if got, want := PackOutDir(buildDir, "my-addon", addon.PackTypeResource, 2), filepath.Join(buildDir, "my-addon", "resource_packs_3"); got != want {
		t.Errorf("PackOutDir(RP, 2) = %q, want %q", got, want)
	}
}

func TestBuildRun_ErrCase(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, cfg config.Config) Options
		containErr string
	}{
		{
			name: "no addons found",
			setup: func(t *testing.T, cfg config.Config) Options {
				return Options{Addons: []string{}, Only: "all"}
			},
			containErr: addon.ErrNoAddonsFound.Error(),
		},
		{
			name: "invalid only value",
			setup: func(t *testing.T, cfg config.Config) Options {
				writePackManifest(t, filepath.Join(cfg.SrcDir, "addon", "resource_packs"), "RP", "11111111-1111-1111-1111-111111111111", rpModules("11111111-aaaa-1111-1111-111111111111"), nil)
				return Options{Addons: []string{"addon"}, Only: "foo"}
			},
			containErr: "invalid value",
		},
		{
			name: "addons contain path traversal",
			setup: func(t *testing.T, cfg config.Config) Options {
				return Options{Addons: []string{"../addon"}, Only: "all"}
			},
			containErr: "invalid addon name",
		},
		{
			name: "unknown requested addon returns explicit error",
			setup: func(t *testing.T, cfg config.Config) Options {
				writePackManifest(t, filepath.Join(cfg.SrcDir, "real-addon", "resource_packs"), "RP", "11111111-1111-1111-1111-111111111111", rpModules("11111111-aaaa-1111-1111-111111111111"), nil)
				return Options{Addons: []string{"does-not-exist"}, Only: "all"}
			},
			containErr: "not found",
		},
		{
			name: "missing declared script entry file returns error",
			setup: func(t *testing.T, cfg config.Config) Options {
				bpDir := filepath.Join(cfg.SrcDir, "addon", "behavior_packs")
				writePackManifest(t, bpDir, "BP", "11111111-1111-1111-1111-111111111111",
					bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/missing.js"), nil)
				return Options{Addons: []string{"addon"}, Only: "behavior"}
			},
			containErr: "not found",
		},
		{
			name: "manifest script entry path traversal rejected",
			setup: func(t *testing.T, cfg config.Config) Options {
				bpDir := filepath.Join(cfg.SrcDir, "addon", "behavior_packs")
				writePackManifest(t, bpDir, "BP", "11111111-1111-1111-1111-111111111111",
					bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "../../../escape.js"), nil)
				return Options{Addons: []string{"addon"}, Only: "behavior"}
			},
			containErr: addon.ErrInvalidScriptEntry.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newTestConfig(t)
			opts := tt.setup(t, cfg)

			err := Run(cfg, opts)
			if err == nil {
				t.Fatalf("error = nil, want error containing %q", tt.containErr)
			}
			if tt.containErr != "" && !strings.Contains(err.Error(), tt.containErr) {
				t.Errorf("error = %v, want contains %q", err, tt.containErr)
			}
		})
	}
}

func TestBuildRun_NormalResourcePreservesJS(t *testing.T) {
	cfg := newTestConfig(t)
	srcResourcePath := filepath.Join(cfg.SrcDir, "addon", "resource_packs")
	dstResourcePath := filepath.Join(cfg.BuildDir, "addon", "resource_packs")

	writePackManifest(t, srcResourcePath, "My RP", "11111111-1111-1111-1111-111111111111", rpModules("11111111-aaaa-1111-1111-111111111111"), nil)
	writeFile(t, filepath.Join(srcResourcePath, "textures", "a.png"), "png")
	writeFile(t, filepath.Join(srcResourcePath, "ui", "helper.js"), "console.log('rp');")

	if err := Run(cfg, Options{Addons: []string{"addon"}, Only: "resource"}); err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(dstResourcePath, "manifest.json"))
	assertExists(t, filepath.Join(dstResourcePath, "textures", "a.png"))
	assertExists(t, filepath.Join(dstResourcePath, "ui", "helper.js"))
}

func TestBuildRun_NormalBehaviorWithAndWithoutTsconfig(t *testing.T) {
	t.Run("with tsconfig and dev sourcemap", func(t *testing.T) {
		cfg := newTestConfig(t)
		srcBehaviorPath := filepath.Join(cfg.SrcDir, "addon", "behavior_packs")
		dstBehaviorPath := filepath.Join(cfg.BuildDir, "addon", "behavior_packs")

		writePackManifest(t, srcBehaviorPath, "My BP", "11111111-1111-1111-1111-111111111111",
			bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"), nil)
		writeFile(t, filepath.Join(srcBehaviorPath, "scripts", "main.ts"), `import { world } from "@minecraft/server"; world.sendMessage("hello");`)
		writeFile(t, filepath.Join(cfg.RootDir, "tsconfig.json"), `{}`)

		if err := Run(cfg, Options{Addons: []string{"addon"}, Development: true, Only: "behavior"}); err != nil {
			t.Fatal(err)
		}

		assertExists(t, filepath.Join(dstBehaviorPath, "manifest.json"))
		assertExists(t, filepath.Join(dstBehaviorPath, "scripts", "main.js"))
		assertExists(t, filepath.Join(dstBehaviorPath, "scripts", "main.js.map"))
		assertNotExists(t, filepath.Join(dstBehaviorPath, "scripts", "main.ts"))
	})

	t.Run("pure JS project without tsconfig.json succeeds", func(t *testing.T) {
		cfg := newTestConfig(t)
		srcBehaviorPath := filepath.Join(cfg.SrcDir, "js-addon", "behavior_packs")
		dstBehaviorPath := filepath.Join(cfg.BuildDir, "js-addon", "behavior_packs")

		writePackManifest(t, srcBehaviorPath, "JS BP", "11111111-1111-1111-1111-111111111111",
			bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"), nil)
		writeFile(t, filepath.Join(srcBehaviorPath, "scripts", "main.js"), `import { world } from "@minecraft/server"; world.sendMessage("pure-js");`)

		if err := Run(cfg, Options{Addons: []string{"js-addon"}, Development: false, Only: "behavior"}); err != nil {
			t.Fatalf("pure-JS build without tsconfig.json failed: %v", err)
		}

		assertExists(t, filepath.Join(dstBehaviorPath, "scripts", "main.js"))
		assertNotExists(t, filepath.Join(dstBehaviorPath, "scripts", "main.js.map"))
	})
}

func TestBuildRun_OnlyPreservesSiblingPack(t *testing.T) {
	cfg := newTestConfig(t)
	bpSrc := filepath.Join(cfg.SrcDir, "addon", "behavior_packs")
	rpSrc := filepath.Join(cfg.SrcDir, "addon", "resource_packs")
	bpDst := filepath.Join(cfg.BuildDir, "addon", "behavior_packs")
	rpDst := filepath.Join(cfg.BuildDir, "addon", "resource_packs")

	writePackManifest(t, bpSrc, "BP", "11111111-1111-1111-1111-111111111111",
		bpDataModules("11111111-aaaa-1111-1111-111111111111"),
		[]map[string]any{depPack("22222222-2222-2222-2222-222222222222")})
	writePackManifest(t, rpSrc, "RP", "22222222-2222-2222-2222-222222222222",
		rpModules("22222222-aaaa-2222-2222-222222222222"), nil)

	// Pre-populate existing BP build AND stale file inside RP build.
	writeFile(t, filepath.Join(bpDst, "existing_bp.txt"), "keep-me")
	writeFile(t, filepath.Join(rpDst, "stale_rp.txt"), "delete-me")

	if err := Run(cfg, Options{Addons: []string{"addon"}, Only: "resource"}); err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(rpDst, "manifest.json"))
	assertNotExists(t, filepath.Join(rpDst, "stale_rp.txt"))
	// Sibling BP output must remain untouched!
	assertExists(t, filepath.Join(bpDst, "existing_bp.txt"))
	assertFileContent(t, filepath.Join(bpDst, "existing_bp.txt"), "keep-me")
}

func TestBuildRun_PreservesPackOutDirIdentityAcrossRebuilds(t *testing.T) {
	cfg := newTestConfig(t)
	bpSrc := filepath.Join(cfg.SrcDir, "addon", "behavior_packs")
	bpDst := filepath.Join(cfg.BuildDir, "addon", "behavior_packs")

	writePackManifest(t, bpSrc, "BP", "11111111-1111-1111-1111-111111111111", bpDataModules("11111111-aaaa-1111-1111-111111111111"), nil)
	writeFile(t, filepath.Join(bpSrc, "functions", "old.mcfunction"), "say old")

	// First build
	if err := Run(cfg, Options{Only: "all"}); err != nil {
		t.Fatal(err)
	}

	beforeInfo, err := os.Stat(bpDst)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an active sync symlink/junction pointing to bpDst
	syncMount := filepath.Join(t.TempDir(), "akhsync-addon")
	if err := os.Symlink(bpDst, syncMount); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}

	// Modify source: remove old.mcfunction, add new.mcfunction
	if err := os.Remove(filepath.Join(bpSrc, "functions", "old.mcfunction")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bpSrc, "functions", "new.mcfunction"), "say new")

	// Rebuild
	if err := Run(cfg, Options{Only: "all"}); err != nil {
		t.Fatal(err)
	}

	afterInfo, err := os.Stat(bpDst)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(beforeInfo, afterInfo) {
		t.Errorf("packOutDir was recreated instead of cleared in-place; junctions/symlinks would break")
	}

	// Verify symlink sees updated contents and stale child was removed.
	assertExists(t, filepath.Join(syncMount, "functions", "new.mcfunction"))
	assertNotExists(t, filepath.Join(syncMount, "functions", "old.mcfunction"))
}

func TestBuildRun_BOMAndJSONCManifest(t *testing.T) {
	cfg := newTestConfig(t)
	bpSrc := filepath.Join(cfg.SrcDir, "bom-addon", "behavior_packs")
	bpDst := filepath.Join(cfg.BuildDir, "bom-addon", "behavior_packs")

	jsonc := `// BOM + JSONC manifest
{
  "format_version": 2,
  /* header */
  "header": {
    "name": "BOM Pack",
    "uuid": "11111111-1111-1111-1111-111111111111",
    "version": [1, 0, 0]
  },
  "modules": [
    {
      "type": " Script ",
      "language": "javascript",
      "uuid": "22222222-2222-2222-2222-222222222222",
      "version": [1, 0, 0],
      "entry": "scripts/main.js"
    }
  ]
}`
	withBOM := string(append([]byte{0xEF, 0xBB, 0xBF}, []byte(jsonc)...))
	writeFile(t, filepath.Join(bpSrc, "Manifest.json"), withBOM)
	writeFile(t, filepath.Join(bpSrc, "scripts", "main.ts"), `console.log("bom-ok");`)

	if err := Run(cfg, Options{Only: "all"}); err != nil {
		t.Fatalf("build failed on BOM+JSONC+mixed-case manifest: %v", err)
	}

	assertExists(t, filepath.Join(bpDst, "scripts", "main.js"))
}

func TestBuildRun_FlatRootLayoutWithoutSrc(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my-flat-addon")
	cfg := config.Config{
		RootDir:      root,
		SrcDir:       filepath.Join(root, "src"), // intentionally does NOT exist
		BuildDir:     filepath.Join(root, "build"),
		DistDir:      filepath.Join(root, "dist"),
		WorldDirName: "world",
		WorldDir:     filepath.Join(root, "world"),
	}

	writePackManifest(t, root, "Flat Pack", "11111111-1111-1111-1111-111111111111",
		bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"), nil)
	writeFile(t, filepath.Join(root, "scripts", "main.ts"), `console.log("flat");`)
	writeFile(t, filepath.Join(root, "pack_icon.png"), "icon")
	// Repo dev files & Bedrock world dir at root must NOT be copied into build output.
	writeFile(t, filepath.Join(root, "README.md"), "# Flat")
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"flat"}`)
	writeFile(t, filepath.Join(root, "world", "level.dat"), "dat")
	if err := os.MkdirAll(filepath.Join(root, "world", "db"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := Run(cfg, Options{}); err != nil {
		t.Fatalf("flat-root build failed: %v", err)
	}

	bpDst := filepath.Join(cfg.BuildDir, "my-flat-addon", "behavior_packs")
	assertExists(t, filepath.Join(bpDst, "manifest.json"))
	assertExists(t, filepath.Join(bpDst, "pack_icon.png"))
	assertExists(t, filepath.Join(bpDst, "scripts", "main.js"))
	assertNotExists(t, filepath.Join(bpDst, "README.md"))
	assertNotExists(t, filepath.Join(bpDst, "package.json"))
	assertNotExists(t, filepath.Join(bpDst, "world"))
}

func TestBuildRun_MultiPackAddon(t *testing.T) {
	cfg := newTestConfig(t)
	bp1 := filepath.Join(cfg.SrcDir, "multi", "bp1")
	bp2 := filepath.Join(cfg.SrcDir, "multi", "bp2")
	rp1 := filepath.Join(cfg.SrcDir, "multi", "rp1")

	writePackManifest(t, bp1, "BP1", "11111111-1111-1111-1111-111111111111",
		bpDataModules("11111111-aaaa-1111-1111-111111111111"),
		[]map[string]any{depPack("33333333-3333-3333-3333-333333333333")})
	writePackManifest(t, bp2, "BP2", "22222222-2222-2222-2222-222222222222",
		bpDataModules("22222222-aaaa-2222-2222-222222222222"),
		[]map[string]any{depPack("33333333-3333-3333-3333-333333333333")})
	writePackManifest(t, rp1, "RP1", "33333333-3333-3333-3333-333333333333",
		rpModules("33333333-aaaa-3333-3333-333333333333"), nil)

	if err := Run(cfg, Options{Only: "all"}); err != nil {
		t.Fatalf("multi-pack build failed: %v", err)
	}

	assertExists(t, filepath.Join(cfg.BuildDir, "multi", "behavior_packs", "manifest.json"))
	assertExists(t, filepath.Join(cfg.BuildDir, "multi", "behavior_packs_2", "manifest.json"))
	assertExists(t, filepath.Join(cfg.BuildDir, "multi", "resource_packs", "manifest.json"))
}

func TestBuildRun_PreservesScriptExtensionAndDottedEntry(t *testing.T) {
	t.Run("preserves .mjs output extension", func(t *testing.T) {
		cfg := newTestConfig(t)
		bpSrc := filepath.Join(cfg.SrcDir, "mjs-addon", "behavior_packs")
		bpDst := filepath.Join(cfg.BuildDir, "mjs-addon", "behavior_packs")

		writePackManifest(t, bpSrc, "MJS BP", "11111111-1111-1111-1111-111111111111",
			bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.mjs"), nil)
		writeFile(t, filepath.Join(bpSrc, "scripts", "main.mts"), `console.log("mjs");`)

		if err := Run(cfg, Options{Only: "behavior"}); err != nil {
			t.Fatal(err)
		}

		assertExists(t, filepath.Join(bpDst, "scripts", "main.mjs"))
		assertNotExists(t, filepath.Join(bpDst, "scripts", "main.js"))
	})

	t.Run("preserves dotted extensionless entry scripts/v1.0", func(t *testing.T) {
		cfg := newTestConfig(t)
		bpSrc := filepath.Join(cfg.SrcDir, "dot-addon", "behavior_packs")
		bpDst := filepath.Join(cfg.BuildDir, "dot-addon", "behavior_packs")

		writePackManifest(t, bpSrc, "Dot BP", "11111111-1111-1111-1111-111111111111",
			bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/v1.0"), nil)
		writeFile(t, filepath.Join(bpSrc, "scripts", "v1.0.ts"), `console.log("v1.0");`)

		if err := Run(cfg, Options{Only: "behavior"}); err != nil {
			t.Fatal(err)
		}

		assertExists(t, filepath.Join(bpDst, "scripts", "v1.0"))
		assertNotExists(t, filepath.Join(bpDst, "scripts", "v1.js"))
	})
}

func TestBuildRun_FilterAddonTrailingSlashAndDeduplicate(t *testing.T) {
	cfg := newTestConfig(t)

	writePackManifest(t, filepath.Join(cfg.SrcDir, "a1", "resource_packs"), "A1", "11111111-1111-1111-1111-111111111111", rpModules("11111111-aaaa-1111-1111-111111111111"), nil)
	writePackManifest(t, filepath.Join(cfg.SrcDir, "a2", "resource_packs"), "A2", "22222222-2222-2222-2222-222222222222", rpModules("22222222-aaaa-2222-2222-222222222222"), nil)

	if err := Run(cfg, Options{Addons: []string{"a1/", "a1"}, Only: "resource"}); err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(cfg.BuildDir, "a1", "resource_packs", "manifest.json"))
	assertNotExists(t, filepath.Join(cfg.BuildDir, "a2"))
}

func TestBuildRun_EmptyOnlyDefaultsToAll(t *testing.T) {
	cfg := newTestConfig(t)
	writePackManifest(t, filepath.Join(cfg.SrcDir, "addon", "behavior_packs"), "BP", "11111111-1111-1111-1111-111111111111",
		bpDataModules("11111111-aaaa-1111-1111-111111111111"),
		[]map[string]any{depPack("22222222-2222-2222-2222-222222222222")})
	writePackManifest(t, filepath.Join(cfg.SrcDir, "addon", "resource_packs"), "RP", "22222222-2222-2222-2222-222222222222",
		rpModules("22222222-aaaa-2222-2222-222222222222"), nil)

	if err := Run(cfg, Options{}); err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(cfg.BuildDir, "addon", "behavior_packs", "manifest.json"))
	assertExists(t, filepath.Join(cfg.BuildDir, "addon", "resource_packs", "manifest.json"))
}

func TestBuildRun_TsconfigPathsAlias(t *testing.T) {
	cfg := newTestConfig(t)
	bpSrc := filepath.Join(cfg.SrcDir, "aliased", "behavior_packs")
	bpDst := filepath.Join(cfg.BuildDir, "aliased", "behavior_packs")

	writePackManifest(t, bpSrc, "Aliased BP", "11111111-1111-1111-1111-111111111111",
		bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"), nil)
	writeFile(t, filepath.Join(cfg.RootDir, "tsconfig.json"), `{
		"compilerOptions": {
			"baseUrl": "./",
			"paths": {
				"@/*": ["src/aliased/behavior_packs/scripts/*"]
			}
		}
	}`)
	writeFile(t, filepath.Join(bpSrc, "scripts", "lib", "msg.ts"), `export const MSG = "PATHS_RESOLVED";`)
	writeFile(t, filepath.Join(bpSrc, "scripts", "main.ts"), `import { MSG } from "@/lib/msg"; console.log(MSG);`)

	if err := Run(cfg, Options{Only: "behavior"}); err != nil {
		t.Fatal(err)
	}

	out, err := os.ReadFile(filepath.Join(bpDst, "scripts", "main.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "PATHS_RESOLVED") {
		t.Errorf("compiled output missing aliased module content: %s", string(out))
	}
}

func TestBuildRun_CompileErrorReturnedViaRunWithMessages(t *testing.T) {
	cfg := newTestConfig(t)
	bpSrc := filepath.Join(cfg.SrcDir, "broken", "behavior_packs")

	writePackManifest(t, bpSrc, "Broken BP", "11111111-1111-1111-1111-111111111111",
		bpScriptModules("11111111-aaaa-1111-1111-111111111111", "11111111-bbbb-1111-1111-111111111111", "scripts/main.js"), nil)
	writeFile(t, filepath.Join(bpSrc, "scripts", "main.ts"), `const broken: number = ;`)

	msgs, err := RunWithMessages(cfg, Options{Only: "behavior"})
	if !errors.Is(err, ErrCompileFailed) {
		t.Fatalf("err = %v, want ErrCompileFailed", err)
	}
	if len(msgs) == 0 {
		t.Fatal("expected compiler error messages, got none")
	}
}

func TestBuildRun_SyncTargetDirInsideRootDir(t *testing.T) {
	t.Run("src layout ignores synced copy and link in SyncTargetDir inside RootDir", func(t *testing.T) {
		cfg := newTestConfig(t)
		cfg.SyncTargetDir = filepath.Join(cfg.RootDir, "mock_mojang")

		bpUUID := "11111111-1111-4111-8111-111111111111"
		bpModUUID := "11111111-aaaa-4111-8111-111111111111"
		scriptModUUID := "11111111-bbbb-4111-8111-111111111111"

		bpSrc := filepath.Join(cfg.SrcDir, "my-addon", "behavior_packs")
		writePackManifest(t, bpSrc, "My BP", bpUUID, bpScriptModules(bpModUUID, scriptModUUID, "scripts/main.js"), nil)
		writeFile(t, filepath.Join(bpSrc, "scripts", "main.ts"), `console.log("sync-inside-root");`)

		// Pre-populate SyncTargetDir inside RootDir with a pack sharing the exact same UUID.
		syncedCopyDir := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-my-addon")
		writePackManifest(t, syncedCopyDir, "My BP", bpUUID, bpScriptModules(bpModUUID, scriptModUUID, "scripts/main.js"), nil)

		addons, err := ResolveAddons(cfg, nil)
		if err != nil {
			t.Fatalf("ResolveAddons failed when SyncTargetDir is inside RootDir: %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "my-addon" {
			t.Fatalf("ResolveAddons() = %+v, want single addon my-addon", addons)
		}

		if err := Run(cfg, Options{Only: "all"}); err != nil {
			t.Fatalf("Run failed when SyncTargetDir is inside RootDir: %v", err)
		}

		bpDst := filepath.Join(cfg.BuildDir, "my-addon", "behavior_packs")
		assertExists(t, filepath.Join(bpDst, "manifest.json"))
		assertExists(t, filepath.Join(bpDst, "scripts", "main.js"))

		// Replace copied dir with an actual junction/symlink pointing to bpDst and rebuild again.
		if err := os.RemoveAll(syncedCopyDir); err != nil {
			t.Fatal(err)
		}
		if err := junction.Create(bpDst, syncedCopyDir); err != nil {
			t.Fatalf("failed to create link %q -> %q: %v", syncedCopyDir, bpDst, err)
		}
		t.Cleanup(func() { _ = os.Remove(syncedCopyDir) })

		if addons, err = ResolveAddons(cfg, nil); err != nil {
			t.Fatalf("ResolveAddons with live link in SyncTargetDir failed: %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "my-addon" {
			t.Fatalf("ResolveAddons() with live link = %+v, want single addon my-addon", addons)
		}
		if err := Run(cfg, Options{Only: "all"}); err != nil {
			t.Fatalf("rebuild with live link in SyncTargetDir failed: %v", err)
		}
	})

	t.Run("flat-root layout ignores SyncTargetDir inside RootDir and never copies it into BuildDir", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "flat-sync-proj")
		syncTarget := filepath.Join(root, "mock_mojang")
		cfg := config.Config{
			SyncTargetDir: syncTarget,
			WorldDirName:  "world",
			RootDir:       root,
			SrcDir:        filepath.Join(root, "src"),
			BuildDir:      filepath.Join(root, "build"),
			DistDir:       filepath.Join(root, "dist"),
			WorldDir:      filepath.Join(root, "world"),
		}

		bpUUID := "22222222-2222-4222-8222-222222222222"
		bpModUUID := "22222222-aaaa-4222-8222-222222222222"
		writePackManifest(t, root, "Flat Sync BP", bpUUID, bpDataModules(bpModUUID), nil)
		writeFile(t, filepath.Join(root, "pack_icon.png"), "icon")

		// Synced copy with the exact same UUID lives inside RootDir/mock_mojang.
		syncedDir := filepath.Join(syncTarget, "development_behavior_packs", "akhsync-flat-sync-proj")
		writePackManifest(t, syncedDir, "Flat Sync BP", bpUUID, bpDataModules(bpModUUID), nil)
		writeFile(t, filepath.Join(syncTarget, "extra.txt"), "do-not-copy")

		addons, err := ResolveAddons(cfg, nil)
		if err != nil {
			t.Fatalf("ResolveAddons failed for flat-root with SyncTargetDir inside RootDir: %v", err)
		}
		if len(addons) != 1 || addons[0].ID != "flat-sync-proj" {
			t.Fatalf("ResolveAddons() = %+v, want single addon flat-sync-proj", addons)
		}

		if err := Run(cfg, Options{Only: "all"}); err != nil {
			t.Fatalf("Run failed for flat-root with SyncTargetDir inside RootDir: %v", err)
		}

		bpDst := filepath.Join(cfg.BuildDir, "flat-sync-proj", "behavior_packs")
		assertExists(t, filepath.Join(bpDst, "manifest.json"))
		assertExists(t, filepath.Join(bpDst, "pack_icon.png"))
		assertNotExists(t, filepath.Join(bpDst, "mock_mojang"))
	})
}
