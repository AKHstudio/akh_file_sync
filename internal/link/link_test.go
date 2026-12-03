package link

import (
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeJSON(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeBPManifest(name, headerUUID, modUUID, depUUID string) string {
	deps := ""
	if depUUID != "" {
		deps = fmt.Sprintf(`, "dependencies": [{"uuid": %q, "version": [1, 0, 0]}]`, depUUID)
	}
	return fmt.Sprintf(`{
  "format_version": 2,
  "header": {
    "name": %q,
    "description": "bp",
    "uuid": %q,
    "version": [1, 0, 0],
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    { "type": "data", "uuid": %q, "version": [1, 0, 0] }
  ]%s
}`, name, headerUUID, modUUID, deps)
}

func makeRPManifest(name, headerUUID, modUUID string) string {
	return fmt.Sprintf(`{
  "format_version": 2,
  "header": {
    "name": %q,
    "description": "rp",
    "uuid": %q,
    "version": [1, 0, 0],
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    { "type": "resources", "uuid": %q, "version": [1, 0, 0] }
  ]
}`, name, headerUUID, modUUID)
}

func newFixtureConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	return config.Config{
		SyncTargetDir: mojang,
		WorldDirName:  "world",
		RootDir:       root,
		SrcDir:        filepath.Join(root, "src"),
		BuildDir:      filepath.Join(root, "build"),
		DistDir:       filepath.Join(root, "dist"),
		WorldDir:      filepath.Join(root, "world"),
	}
}

func setupBuiltPackDir(t *testing.T, dir string) {
	t.Helper()
	writeJSON(t, filepath.Join(dir, "manifest.json"), `{"built": true}`)
}

func TestLinkAndUnlink_TargetsBuildDirNotSrcDir(t *testing.T) {
	cfg := newFixtureConfig(t)

	// Place addon directly under custom dir (no src/ directory required — Decision #3).
	bpUUID := "11111111-1111-4111-8111-111111111111"
	bpMod := "11111111-1111-4111-8111-111111111112"
	rpUUID := "22222222-2222-4222-8222-222222222221"
	rpMod := "22222222-2222-4222-8222-222222222222"

	writeJSON(t, filepath.Join(cfg.RootDir, "my-addon", "bp", "manifest.json"), makeBPManifest("My Addon BP", bpUUID, bpMod, rpUUID))
	writeJSON(t, filepath.Join(cfg.RootDir, "my-addon", "rp", "manifest.json"), makeRPManifest("My Addon RP", rpUUID, rpMod))

	builtBP := filepath.Join(cfg.BuildDir, "my-addon", "behavior_packs")
	builtRP := filepath.Join(cfg.BuildDir, "my-addon", "resource_packs")
	setupBuiltPackDir(t, builtBP)
	setupBuiltPackDir(t, builtRP)

	if err := Link(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Link failed: %v", err)
	}

	bpLink := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-my-addon")
	rpLink := filepath.Join(cfg.SyncTargetDir, "development_resource_packs", "akhsync-my-addon")

	gotBP, err := os.Readlink(bpLink)
	if err != nil {
		t.Fatalf("readlink BP: %v", err)
	}
	if !samePath(gotBP, builtBP) {
		t.Errorf("BP link target = %q, want BuildDir %q", gotBP, builtBP)
	}
	if strings.Contains(gotBP, cfg.SrcDir) {
		t.Errorf("BP link must not point to SrcDir: %q", gotBP)
	}

	gotRP, err := os.Readlink(rpLink)
	if err != nil {
		t.Fatalf("readlink RP: %v", err)
	}
	if !samePath(gotRP, builtRP) {
		t.Errorf("RP link target = %q, want BuildDir %q", gotRP, builtRP)
	}

	// Repeat Link is idempotent (Decision #1, BUG-05).
	if err := Link(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("second Link should be idempotent, got: %v", err)
	}

	// Unlink removes both links cleanly.
	if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}
	for _, p := range []string{bpLink, rpLink} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected %q to be removed, lstat err = %v", p, err)
		}
	}

	// Repeat Unlink is idempotent.
	if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("second Unlink should be idempotent, got: %v", err)
	}
}

func TestLink_MultiPackAddonNamingContract(t *testing.T) {
	cfg := newFixtureConfig(t)

	rpUUID := "33333333-3333-4333-8333-333333333331"
	writeJSON(t, filepath.Join(cfg.RootDir, "alpha-addon", "behavior_packs", "manifest.json"), makeBPManifest("Alpha", "33333333-3333-4333-8333-333333333311", "33333333-3333-4333-8333-333333333312", rpUUID))
	writeJSON(t, filepath.Join(cfg.RootDir, "alpha-addon", "bp2", "manifest.json"), makeBPManifest("Alpha", "33333333-3333-4333-8333-333333333321", "33333333-3333-4333-8333-333333333322", rpUUID))
	writeJSON(t, filepath.Join(cfg.RootDir, "alpha-addon", "resource_packs", "manifest.json"), makeRPManifest("Alpha", rpUUID, "33333333-3333-4333-8333-333333333332"))

	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "alpha-addon", "behavior_packs"))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "alpha-addon", "behavior_packs_2"))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "alpha-addon", "resource_packs"))

	if err := Link(cfg, build.Options{Only: ""}); err != nil {
		t.Fatalf("Link failed: %v", err)
	}

	bp1Link := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-alpha-addon")
	bp2Link := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-alpha-addon-2")
	rp1Link := filepath.Join(cfg.SyncTargetDir, "development_resource_packs", "akhsync-alpha-addon")

	for linkPath, wantTarget := range map[string]string{
		bp1Link: filepath.Join(cfg.BuildDir, "alpha-addon", "behavior_packs"),
		bp2Link: filepath.Join(cfg.BuildDir, "alpha-addon", "behavior_packs_2"),
		rp1Link: filepath.Join(cfg.BuildDir, "alpha-addon", "resource_packs"),
	} {
		got, err := os.Readlink(linkPath)
		if err != nil {
			t.Fatalf("readlink %q: %v", linkPath, err)
		}
		if !samePath(got, wantTarget) {
			t.Errorf("link %q -> %q, want %q", linkPath, got, wantTarget)
		}
	}

	if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}
	for _, linkPath := range []string{bp1Link, bp2Link, rp1Link} {
		if _, err := os.Lstat(linkPath); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected %q removed, err=%v", linkPath, err)
		}
	}
}

func TestLinkAndUnlink_SinglePackAddons(t *testing.T) {
	cfg := newFixtureConfig(t)

	// BP-only addon
	writeJSON(t, filepath.Join(cfg.SrcDir, "bp-only", "behavior_packs", "manifest.json"),
		makeBPManifest("BP Only", "44444444-4444-4444-8444-444444444441", "44444444-4444-4444-8444-444444444442", ""))
	// RP-only addon
	writeJSON(t, filepath.Join(cfg.SrcDir, "rp-only", "resource_packs", "manifest.json"),
		makeRPManifest("RP Only", "55555555-5555-4555-8555-555555555551", "55555555-5555-4555-8555-555555555552"))

	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "bp-only", "behavior_packs"))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "rp-only", "resource_packs"))

	if err := Link(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Link all failed: %v", err)
	}

	// Ensure no dangling RP link was created for bp-only and no BP link for rp-only.
	if _, err := os.Lstat(filepath.Join(cfg.SyncTargetDir, "development_resource_packs", "akhsync-bp-only")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unexpected RP link for bp-only: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-rp-only")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unexpected BP link for rp-only: %v", err)
	}

	// Explicit --only resource for bp-only should return clear error.
	if err := Link(cfg, build.Options{Addons: []string{"bp-only"}, Only: "resource"}); err == nil {
		t.Fatal("expected error linking --only resource on bp-only addon")
	}

	// Unlinking bp-only with --only all must succeed without failing on missing RP link.
	if err := Unlink(cfg, build.Options{Addons: []string{"bp-only"}, Only: "all"}); err != nil {
		t.Fatalf("Unlink bp-only failed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-bp-only")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected bp-only BP link removed, err=%v", err)
	}

	// No-arg Link --only behavior in mixed project links only bp-only without erroring on rp-only.
	if err := Link(cfg, build.Options{Only: "behavior"}); err != nil {
		t.Fatalf("Link --only behavior in mixed project failed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-bp-only")); err != nil {
		t.Errorf("expected bp-only BP link re-created, err=%v", err)
	}
}

func TestLinkAndUnlink_BrokenAndStaleLinkRecovery(t *testing.T) {
	cfg := newFixtureConfig(t)

	writeJSON(t, filepath.Join(cfg.SrcDir, "demo", "behavior_packs", "manifest.json"),
		makeBPManifest("Demo", "66666666-6666-4666-8666-666666666661", "66666666-6666-4666-8666-666666666662", ""))
	builtBP := filepath.Join(cfg.BuildDir, "demo", "behavior_packs")
	setupBuiltPackDir(t, builtBP)

	bpDir := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs")
	if err := os.MkdirAll(bpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bpLink := filepath.Join(bpDir, "akhsync-demo")

	// Create a dangling/broken symlink at mountPt.
	if err := createLink(filepath.Join(t.TempDir(), "does-not-exist"), bpLink); err != nil {
		t.Fatal(err)
	}

	// Link must recover and replace the broken link cleanly.
	if err := Link(cfg, build.Options{Only: "behavior"}); err != nil {
		t.Fatalf("Link failed to recover broken link: %v", err)
	}
	got, err := os.Readlink(bpLink)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(got, builtBP) {
		t.Errorf("replaced link target = %q, want %q", got, builtBP)
	}

	// Now break the link by deleting builtBP, then verify Unlink still removes it!
	if err := os.RemoveAll(builtBP); err != nil {
		t.Fatal(err)
	}
	if err := Unlink(cfg, build.Options{Only: "behavior"}); err != nil {
		t.Fatalf("Unlink failed on broken link: %v", err)
	}
	if _, err := os.Lstat(bpLink); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("broken link still exists after Unlink: err=%v", err)
	}
}

func TestLink_MissingBuildDirErrorsCleanly(t *testing.T) {
	cfg := newFixtureConfig(t)
	writeJSON(t, filepath.Join(cfg.SrcDir, "unbuilt", "behavior_packs", "manifest.json"),
		makeBPManifest("Unbuilt", "77777777-7777-4777-8777-777777777771", "77777777-7777-4777-8777-777777777772", ""))

	err := Link(cfg, build.Options{Only: "all"})
	if err == nil {
		t.Fatal("expected error when build/ does not exist (--no-build), got nil")
	}
	if !strings.Contains(err.Error(), "run build first") {
		t.Errorf("unexpected error message: %v", err)
	}
	// Ensure no parent directory or dangling link was created.
	if _, statErr := os.Lstat(filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-unbuilt")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("expected no link created on failure, lstat=%v", statErr)
	}
}

func TestLinkAndUnlink_ErrNotLinkRefusesRealFilesAndDirs(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, p string)
	}{
		{
			name: "real file",
			setup: func(t *testing.T, p string) {
				writeJSON(t, p, "precious user file")
			},
		},
		{
			name: "real empty dir",
			setup: func(t *testing.T, p string) {
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "real non-empty dir",
			setup: func(t *testing.T, p string) {
				writeJSON(t, filepath.Join(p, "keep.txt"), "keep")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newFixtureConfig(t)
			bpUUID := "88888888-8888-4888-8888-888888888881"
			rpUUID := "88888888-8888-4888-8888-888888888891"
			writeJSON(t, filepath.Join(cfg.SrcDir, "safe", "behavior_packs", "manifest.json"),
				makeBPManifest("Safe", bpUUID, "88888888-8888-4888-8888-888888888882", rpUUID))
			writeJSON(t, filepath.Join(cfg.SrcDir, "safe", "resource_packs", "manifest.json"),
				makeRPManifest("Safe", rpUUID, "88888888-8888-4888-8888-888888888892"))

			builtBP := filepath.Join(cfg.BuildDir, "safe", "behavior_packs")
			builtRP := filepath.Join(cfg.BuildDir, "safe", "resource_packs")
			setupBuiltPackDir(t, builtBP)
			setupBuiltPackDir(t, builtRP)

			// Put a valid link at BP, and a real user file/dir at RP.
			bpDir := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs")
			rpDir := filepath.Join(cfg.SyncTargetDir, "development_resource_packs")
			if err := os.MkdirAll(bpDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(rpDir, 0o755); err != nil {
				t.Fatal(err)
			}
			bpLink := filepath.Join(bpDir, "akhsync-safe")
			rpNonLink := filepath.Join(rpDir, "akhsync-safe")
			if err := createLink(builtBP, bpLink); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, rpNonLink)

			// Link must refuse with ErrNotLink and preserve rpNonLink.
			if err := Link(cfg, build.Options{Only: "all"}); !errors.Is(err, ErrNotLink) {
				t.Fatalf("Link expected ErrNotLink, got: %v", err)
			}
			if _, err := os.Lstat(rpNonLink); err != nil {
				t.Fatalf("Link removed or damaged non-link %q: %v", rpNonLink, err)
			}

			// Unlink must refuse with ErrNotLink BEFORE unlinking bpLink!
			if err := Unlink(cfg, build.Options{Only: "all"}); !errors.Is(err, ErrNotLink) {
				t.Fatalf("Unlink expected ErrNotLink, got: %v", err)
			}
			if _, err := os.Lstat(rpNonLink); err != nil {
				t.Fatalf("Unlink removed non-link %q: %v", rpNonLink, err)
			}
			if _, err := os.Lstat(bpLink); err != nil {
				t.Fatalf("Unlink partially removed bpLink %q despite RP ErrNotLink: %v", bpLink, err)
			}
		})
	}
}

func TestLinkAndUnlink_PathTraversalAndInputValidation(t *testing.T) {
	cfg := newFixtureConfig(t)
	writeJSON(t, filepath.Join(cfg.SrcDir, "valid", "behavior_packs", "manifest.json"),
		makeBPManifest("Valid", "99999999-9999-4999-8999-999999999991", "99999999-9999-4999-8999-999999999992", ""))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "valid", "behavior_packs"))

	badNames := []string{
		"",
		".",
		"..",
		"../outside",
		"x/../../../outside",
		`..\outside`,
		"a/b",
		`a\b`,
		"/",
	}
	for _, bad := range badNames {
		if err := Link(cfg, build.Options{Addons: []string{bad}, Only: "all"}); err == nil {
			t.Errorf("Link accepted invalid addon name %q", bad)
		}
		if err := Unlink(cfg, build.Options{Addons: []string{bad}, Only: "all"}); err == nil {
			t.Errorf("Unlink accepted invalid addon name %q", bad)
		}
	}

	// Invalid --only rejected.
	if err := Link(cfg, build.Options{Only: "invalid"}); err == nil {
		t.Error("Link accepted invalid --only")
	}
	if err := Unlink(cfg, build.Options{Only: "invalid"}); err == nil {
		t.Error("Unlink accepted invalid --only")
	}

	// Unknown addon rejected.
	if err := Link(cfg, build.Options{Addons: []string{"does-not-exist"}, Only: "all"}); err == nil {
		t.Error("Link accepted unknown addon")
	}
	if err := Unlink(cfg, build.Options{Addons: []string{"does-not-exist"}, Only: "all"}); err == nil {
		t.Error("Unlink accepted unknown addon")
	}

	// Trailing slash & duplicate addon names normalized cleanly.
	if err := Link(cfg, build.Options{Addons: []string{"valid/", "valid"}, Only: "all"}); err != nil {
		t.Fatalf("Link with trailing slash & duplicates failed: %v", err)
	}
	if err := Unlink(cfg, build.Options{Addons: []string{"valid/", "valid"}, Only: "all"}); err != nil {
		t.Fatalf("Unlink with trailing slash & duplicates failed: %v", err)
	}
}

func TestLink_MissingSyncTargetDirFailsAndAutoCreatesPackSubdirs(t *testing.T) {
	cfg := newFixtureConfig(t)
	writeJSON(t, filepath.Join(cfg.SrcDir, "fresh", "behavior_packs", "manifest.json"),
		makeBPManifest("Fresh", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", ""))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "fresh", "behavior_packs"))

	// Typoed/missing SyncTargetDir root must fail (not silently created).
	badCfg := cfg
	badCfg.SyncTargetDir = filepath.Join(t.TempDir(), "nonexistent-com.mojang")
	if err := Link(badCfg, build.Options{Only: "all"}); err == nil {
		t.Fatal("expected error when SyncTargetDir itself does not exist")
	}
	if _, err := os.Stat(badCfg.SyncTargetDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Link should not create missing SyncTargetDir root, stat err=%v", err)
	}

	// Existing SyncTargetDir without development_behavior_packs auto-creates it.
	if err := Link(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Link should auto-create development_behavior_packs: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.SyncTargetDir, "development_behavior_packs")); err != nil {
		t.Fatalf("development_behavior_packs was not created: %v", err)
	}
}

func TestLink_PartialFailureRollback(t *testing.T) {
	cfg := newFixtureConfig(t)
	bpUUID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1"
	rpUUID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb3"
	writeJSON(t, filepath.Join(cfg.SrcDir, "rb", "behavior_packs", "manifest.json"),
		makeBPManifest("Rollback", bpUUID, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2", rpUUID))
	writeJSON(t, filepath.Join(cfg.SrcDir, "rb", "resource_packs", "manifest.json"),
		makeRPManifest("Rollback", rpUUID, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb4"))

	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "rb", "behavior_packs"))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "rb", "resource_packs"))

	origCreate := createLink
	t.Cleanup(func() { createLink = origCreate })

	calls := 0
	injectedErr := errors.New("simulated junction creation failure")
	createLink = func(target, mountPt string) error {
		calls++
		if calls == 2 {
			return injectedErr
		}
		return origCreate(target, mountPt)
	}

	err := Link(cfg, build.Options{Only: "all"})
	if !errors.Is(err, injectedErr) {
		t.Fatalf("expected injected error, got: %v", err)
	}

	// First link (BP) must have been rolled back!
	bpLink := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-rb")
	if _, statErr := os.Lstat(bpLink); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("expected BP link rolled back after RP failure, lstat=%v", statErr)
	}
}

func TestUnlink_CleansOrphanedLinksForDeletedAddonsOnly(t *testing.T) {
	cfg := newFixtureConfig(t)

	// Addon exists initially, gets built and linked.
	writeJSON(t, filepath.Join(cfg.SrcDir, "gone", "behavior_packs", "manifest.json"),
		makeBPManifest("Gone", "cccccccc-cccc-4ccc-8ccc-ccccccccccc1", "cccccccc-cccc-4ccc-8ccc-ccccccccccc2", ""))
	setupBuiltPackDir(t, filepath.Join(cfg.BuildDir, "gone", "behavior_packs"))

	if err := Link(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("Link failed: %v", err)
	}

	bpDir := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs")
	goneLink := filepath.Join(bpDir, "akhsync-gone")

	// Place another project's akhsync link and a manual real directory in the same com.mojang.
	otherProjectTarget := filepath.Join(t.TempDir(), "other-project", "build", "other", "behavior_packs")
	setupBuiltPackDir(t, otherProjectTarget)
	otherLink := filepath.Join(bpDir, "akhsync-other")
	if err := createLink(otherProjectTarget, otherLink); err != nil {
		t.Fatal(err)
	}
	manualDir := filepath.Join(bpDir, "akhsync-manual")
	if err := os.MkdirAll(manualDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Delete the addon from both src/ and build/ (so goneLink is orphaned AND dangling).
	if err := os.RemoveAll(cfg.SrcDir); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(cfg.BuildDir); err != nil {
		t.Fatal(err)
	}

	// No-arg Unlink must clean up goneLink while leaving otherLink and manualDir untouched!
	if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
		t.Fatalf("no-arg Unlink failed: %v", err)
	}

	if _, err := os.Lstat(goneLink); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected orphaned link %q removed, lstat=%v", goneLink, err)
	}
	if _, err := os.Lstat(otherLink); err != nil {
		t.Errorf("other project's link %q should NOT be removed: %v", otherLink, err)
	}
	if _, err := os.Lstat(manualDir); err != nil {
		t.Errorf("manual non-link dir %q should NOT be removed: %v", manualDir, err)
	}
}

func TestLink_HeadlessUnsetSyncTargetDirErrorsLazily(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("headless XDG/HOME test targets Unix")
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	root := t.TempDir()
	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig should succeed in headless env: %v", err)
	}
	if err := Link(cfg, build.Options{Only: "all"}); err == nil {
		t.Fatal("expected Link to fail when syncTargetDir cannot be resolved")
	}
}

func TestLink_SyncTargetDirInsideRootDir(t *testing.T) {
	t.Run("src layout Link, repeat Link, and Unlink succeed without ErrDuplicateUUID", func(t *testing.T) {
		root := t.TempDir()
		mojang := filepath.Join(root, "mock_mojang")
		if err := os.MkdirAll(mojang, 0o755); err != nil {
			t.Fatal(err)
		}

		cfg := config.Config{
			SyncTargetDir: mojang,
			WorldDirName:  "world",
			RootDir:       root,
			SrcDir:        filepath.Join(root, "src"),
			BuildDir:      filepath.Join(root, "build"),
			DistDir:       filepath.Join(root, "dist"),
			WorldDir:      filepath.Join(root, "world"),
		}

		bpUUID := "dddddddd-dddd-4ddd-8ddd-ddddddddddd1"
		rpUUID := "dddddddd-dddd-4ddd-8ddd-ddddddddddd3"
		writeJSON(t, filepath.Join(cfg.SrcDir, "in-root", "behavior_packs", "manifest.json"),
			makeBPManifest("InRoot BP", bpUUID, "dddddddd-dddd-4ddd-8ddd-ddddddddddd2", rpUUID))
		writeJSON(t, filepath.Join(cfg.SrcDir, "in-root", "resource_packs", "manifest.json"),
			makeRPManifest("InRoot RP", rpUUID, "dddddddd-dddd-4ddd-8ddd-ddddddddddd4"))

		// Build produces real manifests with the exact same UUIDs under cfg.BuildDir.
		if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("build.Run failed: %v", err)
		}

		bpMount := filepath.Join(mojang, "development_behavior_packs", "akhsync-in-root")
		rpMount := filepath.Join(mojang, "development_resource_packs", "akhsync-in-root")
		t.Cleanup(func() {
			_ = os.Remove(bpMount)
			_ = os.Remove(rpMount)
		})

		// 1. Initial Link succeeds.
		if err := Link(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("initial Link failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(bpMount, "manifest.json")); err != nil {
			t.Fatalf("expected BP link to resolve to built manifest.json: %v", err)
		}
		if _, err := os.Stat(filepath.Join(rpMount, "manifest.json")); err != nil {
			t.Fatalf("expected RP link to resolve to built manifest.json: %v", err)
		}

		// 2. Repeat Link (idempotent re-sync) succeeds without ErrDuplicateUUID.
		if err := Link(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("repeat Link with SyncTargetDir inside RootDir failed: %v", err)
		}
		if ok, err := isLink(bpMount); err != nil || !ok {
			t.Fatalf("expected BP mount %q to remain a valid link: ok=%v err=%v", bpMount, ok, err)
		}
		if ok, err := isLink(rpMount); err != nil || !ok {
			t.Fatalf("expected RP mount %q to remain a valid link: ok=%v err=%v", rpMount, ok, err)
		}

		// 3. Unlink succeeds cleanly without ErrDuplicateUUID and removes both links.
		if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("Unlink with SyncTargetDir inside RootDir failed: %v", err)
		}
		if _, err := os.Lstat(bpMount); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected BP link %q removed, lstat=%v", bpMount, err)
		}
		if _, err := os.Lstat(rpMount); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected RP link %q removed, lstat=%v", rpMount, err)
		}
	})

	t.Run("flat-root layout Link, repeat Link, and Unlink succeed with SyncTargetDir inside RootDir", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "flat-link-proj")
		mojang := filepath.Join(root, "mock_mojang")
		if err := os.MkdirAll(mojang, 0o755); err != nil {
			t.Fatal(err)
		}

		cfg := config.Config{
			SyncTargetDir: mojang,
			WorldDirName:  "world",
			RootDir:       root,
			SrcDir:        filepath.Join(root, "src"),
			BuildDir:      filepath.Join(root, "build"),
			DistDir:       filepath.Join(root, "dist"),
			WorldDir:      filepath.Join(root, "world"),
		}

		writeJSON(t, filepath.Join(root, "manifest.json"),
			makeBPManifest("Flat InRoot", "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1", "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2", ""))

		if err := build.Run(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("build.Run failed: %v", err)
		}

		bpMount := filepath.Join(mojang, "development_behavior_packs", "akhsync-flat-link-proj")
		t.Cleanup(func() { _ = os.Remove(bpMount) })

		if err := Link(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("initial flat-root Link failed: %v", err)
		}
		if err := Link(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("repeat flat-root Link failed: %v", err)
		}
		if err := Unlink(cfg, build.Options{Only: "all"}); err != nil {
			t.Fatalf("flat-root Unlink failed: %v", err)
		}
		if _, err := os.Lstat(bpMount); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected flat-root BP link %q removed, lstat=%v", bpMount, err)
		}
	})
}
