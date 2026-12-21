package initcmd

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/dist"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var uuidv4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewUUIDv4(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		u, err := NewUUIDv4()
		if err != nil {
			t.Fatalf("NewUUIDv4() error = %v", err)
		}
		if !uuidv4Pattern.MatchString(u) {
			t.Fatalf("UUID %q does not match RFC 4122 v4 pattern", u)
		}
		if _, dup := seen[u]; dup {
			t.Fatalf("duplicate UUID generated: %q", u)
		}
		seen[u] = struct{}{}
	}
}

func TestRun_TypeScriptAllPacksAndRoundTripBuildDist(t *testing.T) {
	targetDir := filepath.Join(t.TempDir(), "my-ts-addon")

	res, err := Run(Options{
		TargetDir:   targetDir,
		Name:        "My TS Addon",
		Description: "Starter TypeScript addon",
		Lang:        "ts",
		Pack:        "all",
		GitInit:     false,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if res.AddonID != "My-TS-Addon" {
		t.Errorf("AddonID = %q, want %q", res.AddonID, "My-TS-Addon")
	}
	if res.GitInitialized {
		t.Errorf("GitInitialized = true, want false when GitInit=false")
	}

	expectedFiles := []string{
		"akhsync.config.json",
		"tsconfig.json",
		"package.json",
		".gitignore",
		filepath.Join("src", res.AddonID, "behavior_packs", "manifest.json"),
		filepath.Join("src", res.AddonID, "behavior_packs", "scripts", "main.ts"),
		filepath.Join("src", res.AddonID, "resource_packs", "manifest.json"),
		filepath.Join("src", res.AddonID, "resource_packs", "texts", "en_US.lang"),
	}
	for _, rel := range expectedFiles {
		full := filepath.Join(targetDir, rel)
		if _, err := os.Stat(full); err != nil {
			t.Errorf("expected generated file %q to exist: %v", rel, err)
		}
	}

	// Verify BP depends on RP header UUID so internal/addon groups them into one Addon.
	addons, err := addon.SearchAddons(targetDir)
	if err != nil {
		t.Fatalf("addon.SearchAddons() failed on generated project: %v", err)
	}
	if len(addons) != 1 {
		t.Fatalf("len(addons) = %d, want 1 (BP and RP must be UUID-linked)", len(addons))
	}
	if !addons[0].HasBehavior() || !addons[0].HasResource() {
		t.Fatalf("expected both BP and RP in single Addon, got BP=%d RP=%d", len(addons[0].Behavior), len(addons[0].Resource))
	}
	if addons[0].ID != res.AddonID {
		t.Errorf("discovered Addon.ID = %q, want %q", addons[0].ID, res.AddonID)
	}

	// Verify unique UUIDv4 across header & modules.
	bp := addons[0].Behavior[0].Manifest
	rp := addons[0].Resource[0].Manifest
	uuids := []string{bp.Header.UUID, rp.Header.UUID}
	for _, m := range bp.Modules {
		uuids = append(uuids, m.UUID)
	}
	for _, m := range rp.Modules {
		uuids = append(uuids, m.UUID)
	}
	if len(uuids) != 5 {
		t.Fatalf("expected 5 UUIDs across BP+RP, got %d", len(uuids))
	}
	seen := make(map[string]struct{}, len(uuids))
	for _, u := range uuids {
		if !uuidv4Pattern.MatchString(u) {
			t.Errorf("invalid UUIDv4 %q", u)
		}
		if _, dup := seen[u]; dup {
			t.Errorf("duplicate UUID %q across generated manifests", u)
		}
		seen[u] = struct{}{}
	}
	if len(bp.Dependencies) != 1 || bp.Dependencies[0].UUID != rp.Header.UUID {
		t.Errorf("BP dependencies = %+v, want single dependency on RP header UUID %q", bp.Dependencies, rp.Header.UUID)
	}

	// Verify generated config loads cleanly, build.Run compiles out of the box, and dist.Run produces .mcaddon.
	cfg, err := config.LoadConfig(targetDir)
	if err != nil {
		t.Fatalf("config.LoadConfig() failed on generated project: %v", err)
	}
	if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("build.Run() failed on generated project: %v", err)
	}
	builtJS := filepath.Join(cfg.BuildDir, res.AddonID, "behavior_packs", "scripts", "main.js")
	if _, err := os.Stat(builtJS); err != nil {
		t.Fatalf("expected compiled script %q: %v", builtJS, err)
	}
	if err := dist.Run(cfg, dist.Options{Type: []string{"addon"}, Only: "all"}); err != nil {
		t.Fatalf("dist.Run() failed on generated project: %v", err)
	}
	mcaddon := filepath.Join(cfg.DistDir, res.AddonID+"-1.0.0.mcaddon")
	if _, err := os.Stat(mcaddon); err != nil {
		t.Fatalf("expected generated archive %q: %v", mcaddon, err)
	}
}

func TestRun_JavaScriptAndSinglePackOptions(t *testing.T) {
	t.Run("js + behavior only", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "js-bp-only")
		res, err := Run(Options{
			TargetDir: dir,
			Lang:      "js",
			Pack:      "behavior",
			GitInit:   false,
		})
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "tsconfig.json")); !os.IsNotExist(err) {
			t.Errorf("tsconfig.json must NOT be created for --lang js")
		}
		if _, err := os.Stat(filepath.Join(dir, "src", res.AddonID, "resource_packs")); !os.IsNotExist(err) {
			t.Errorf("resource_packs must NOT be created for --pack behavior")
		}
		if _, err := os.Stat(filepath.Join(dir, "src", res.AddonID, "behavior_packs", "scripts", "main.js")); err != nil {
			t.Fatalf("expected main.js: %v", err)
		}

		// Must build cleanly without tsconfig.json.
		cfg, err := config.LoadConfig(dir)
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("build.Run failed on JS BP-only project: %v", err)
		}
	})

	t.Run("resource only", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "rp-only")
		res, err := Run(Options{
			TargetDir: dir,
			Lang:      "ts",
			Pack:      "resource",
			GitInit:   false,
		})
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "src", res.AddonID, "behavior_packs")); !os.IsNotExist(err) {
			t.Errorf("behavior_packs must NOT be created for --pack resource")
		}
		if _, err := os.Stat(filepath.Join(dir, "src", res.AddonID, "resource_packs", "manifest.json")); err != nil {
			t.Fatalf("expected resource manifest.json: %v", err)
		}

		cfg, err := config.LoadConfig(dir)
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("build.Run failed on RP-only project: %v", err)
		}
	})
}

func TestRun_SpecialCharsUnicodeAndQuotesValidJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "special")
	name := `日本語 "Quoted" \Backslash\ Addon`
	desc := "Line1 \"quotes\" \\slash\\ §aColored\nLine2"

	res, err := Run(Options{
		TargetDir:   dir,
		Name:        name,
		Description: desc,
		Lang:        "ts",
		Pack:        "all",
		GitInit:     false,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	// All generated JSON files must parse cleanly and preserve exact name/description.
	for _, rel := range []string{
		"akhsync.config.json",
		"tsconfig.json",
		"package.json",
		filepath.Join("src", res.AddonID, "behavior_packs", "manifest.json"),
		filepath.Join("src", res.AddonID, "resource_packs", "manifest.json"),
	} {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatalf("read %q: %v", rel, err)
		}
		var raw any
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatalf("invalid JSON in %q: %v\n%s", rel, err, string(data))
		}
	}

	m, err := addon.LoadManifest(filepath.Join(dir, "src", res.AddonID, "behavior_packs", "manifest.json"))
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if m.Header.Name != name {
		t.Errorf("Header.Name = %q, want %q", m.Header.Name, name)
	}
	if m.Header.Description != desc {
		t.Errorf("Header.Description = %q, want %q", m.Header.Description, desc)
	}

	// Generated project must also compile cleanly with esbuild.
	cfg, err := config.LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("build.Run failed with special chars: %v", err)
	}
}

func TestRun_DirectorySafetyAndValidationErrors(t *testing.T) {
	t.Run("non-empty directory rejected without force and allowed with force", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "existing.txt"), []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Run(Options{TargetDir: dir, GitInit: false, Force: false}); err == nil {
			t.Fatal("expected error for non-empty target directory without Force")
		}
		if _, err := Run(Options{TargetDir: dir, GitInit: false, Force: true}); err != nil {
			t.Fatalf("Run with Force=true failed: %v", err)
		}
	})

	t.Run("directory containing only .git is allowed without force", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := Run(Options{TargetDir: dir, GitInit: true, Force: false})
		if err != nil {
			t.Fatalf("expected .git-only dir to succeed without Force, got: %v", err)
		}
		if res.GitInitialized {
			t.Errorf("GitInitialized = true when .git already existed, want false")
		}
	})

	t.Run("regular file as targetDir always rejected even with force", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "file.txt")
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Run(Options{TargetDir: f, Force: true}); err == nil {
			t.Fatal("expected error when TargetDir is a regular file")
		}
	})

	t.Run("invalid lang, pack, and addonID rejected", func(t *testing.T) {
		base := t.TempDir()
		cases := []struct {
			name string
			opts Options
		}{
			{name: "bad lang", opts: Options{TargetDir: filepath.Join(base, "a"), Lang: "python"}},
			{name: "bad pack", opts: Options{TargetDir: filepath.Join(base, "b"), Pack: "skins"}},
			{name: "traversal addonID", opts: Options{TargetDir: filepath.Join(base, "c"), AddonID: "../escape"}},
			{name: "slash addonID", opts: Options{TargetDir: filepath.Join(base, "d"), AddonID: "a/b"}},
			{name: "reserved windows addonID", opts: Options{TargetDir: filepath.Join(base, "e"), AddonID: "CON"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := Run(tc.opts); err == nil {
					t.Errorf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestPromptOptions(t *testing.T) {
	t.Run("empty lines accept defaults", func(t *testing.T) {
		defaults := Options{
			TargetDir:   "demo",
			Name:        "demo",
			Description: DefaultDescription,
			Lang:        "ts",
			Pack:        "all",
			GitInit:     true,
		}
		var out bytes.Buffer
		got, err := PromptOptions(strings.NewReader("\n\n\n\n\n"), &out, defaults, nil)
		if err != nil {
			t.Fatalf("PromptOptions error = %v", err)
		}
		if got != defaults {
			t.Errorf("got %+v, want %+v", got, defaults)
		}
	})

	t.Run("custom values and re-prompt on invalid choices", func(t *testing.T) {
		defaults := DefaultOptions("demo")
		input := strings.Join([]string{
			"Cool Addon",
			"Custom description",
			"rust",     // invalid -> re-prompt
			"js",       // valid
			"world",    // invalid -> re-prompt
			"behavior", // valid
			"maybe",    // invalid -> re-prompt
			"n",        // valid
		}, "\n") + "\n"

		var out bytes.Buffer
		got, err := PromptOptions(strings.NewReader(input), &out, defaults, nil)
		if err != nil {
			t.Fatalf("PromptOptions error = %v", err)
		}
		if got.Name != "Cool Addon" || got.Description != "Custom description" || got.Lang != "js" || got.Pack != "behavior" || got.GitInit {
			t.Errorf("unexpected prompted options: %+v", got)
		}
		if !strings.Contains(out.String(), "Invalid language") || !strings.Contains(out.String(), "Invalid pack type") || !strings.Contains(out.String(), "Invalid answer") {
			t.Errorf("expected retry messages in prompt output, got:\n%s", out.String())
		}
	})

	t.Run("skip map skips pre-set flags and EOF returns error", func(t *testing.T) {
		defaults := DefaultOptions("demo")
		defaults.Name = "FromFlag"
		defaults.Lang = "js"
		var out bytes.Buffer
		got, err := PromptOptions(strings.NewReader("Desc\nresource\ny\n"), &out, defaults, map[string]bool{
			"name": true,
			"lang": true,
		})
		if err != nil {
			t.Fatalf("PromptOptions error = %v", err)
		}
		if got.Name != "FromFlag" || got.Lang != "js" || got.Description != "Desc" || got.Pack != "resource" || !got.GitInit {
			t.Errorf("unexpected prompted options: %+v", got)
		}

		// Immediate EOF on invalid input must error cleanly without looping.
		if _, err := PromptOptions(strings.NewReader(""), &out, defaults, nil); err == nil {
			t.Fatal("expected error on immediate EOF")
		}
	})
}
