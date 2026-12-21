package watch

import (
	"akh_file_sync/internal/config"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}

func setupWatchProject(t *testing.T) (config.Config, string, string) {
	t.Helper()
	root := t.TempDir()
	syncTarget := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(syncTarget, 0o755); err != nil {
		t.Fatalf("mkdir syncTarget: %v", err)
	}

	bpDir := filepath.Join(root, "src", "my-addon", "behavior_packs")
	rpDir := filepath.Join(root, "src", "my-addon", "resource_packs")

	bpManifest, _ := json.MarshalIndent(map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":    "My BP",
			"uuid":    "11111111-1111-1111-1111-111111111111",
			"version": []int{1, 0, 0},
		},
		"modules": []map[string]any{
			{"type": "data", "uuid": "11111111-aaaa-1111-1111-111111111111", "version": []int{1, 0, 0}},
			{"type": "script", "language": "javascript", "uuid": "11111111-bbbb-1111-1111-111111111111", "version": []int{1, 0, 0}, "entry": "scripts/main.js"},
		},
		"dependencies": []map[string]any{
			{"uuid": "22222222-2222-2222-2222-222222222222", "version": []int{1, 0, 0}},
		},
	}, "", "  ")
	rpManifest, _ := json.MarshalIndent(map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":    "My RP",
			"uuid":    "22222222-2222-2222-2222-222222222222",
			"version": []int{1, 0, 0},
		},
		"modules": []map[string]any{
			{"type": "resources", "uuid": "22222222-aaaa-2222-2222-222222222222", "version": []int{1, 0, 0}},
		},
	}, "", "  ")

	writeTestFile(t, filepath.Join(bpDir, "manifest.json"), string(bpManifest))
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `export const version = "v1"; console.log(version);`)
	writeTestFile(t, filepath.Join(rpDir, "manifest.json"), string(rpManifest))
	writeTestFile(t, filepath.Join(rpDir, "texts", "en_US.lang"), "pack.name=V1")

	cfg := config.Config{
		SyncTargetDir: syncTarget,
		WorldDirName:  "world",
		RootDir:       root,
		SrcDir:        filepath.Join(root, "src"),
		BuildDir:      filepath.Join(root, "build"),
		DistDir:       filepath.Join(root, "dist"),
		WorldDir:      filepath.Join(root, "world"),
	}
	return cfg, bpDir, rpDir
}

func waitForSignal(t *testing.T, ch <-chan error, timeout time.Duration, desc string) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(timeout):
		t.Fatalf("timed out after %v waiting for %s", timeout, desc)
		return nil
	}
}

func TestWatch_UpfrontValidationErrors(t *testing.T) {
	cfg, _, _ := setupWatchProject(t)

	if err := Run(context.Background(), cfg, Options{Only: "invalid"}); err == nil {
		t.Fatal("expected error for invalid --only, got nil")
	}
	if err := Run(context.Background(), cfg, Options{Addons: []string{"nonexistent"}}); err == nil {
		t.Fatal("expected error for unknown addon, got nil")
	}
	if err := Run(context.Background(), cfg, Options{Addons: []string{"../escape"}}); err == nil {
		t.Fatal("expected error for path traversal addon, got nil")
	}
}

func TestWatch_InitialBuildSyncAndDebouncedRebuild(t *testing.T) {
	cfg, bpDir, _ := setupWatchProject(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan struct{})
	rebuildCh := make(chan error, 10)
	doneCh := make(chan error, 1)

	go func() {
		doneCh <- Run(ctx, cfg, Options{
			Only:     "all",
			Debounce: 60 * time.Millisecond,
			OnReady:  func() { close(readyCh) },
			OnRebuild: func(err error) {
				rebuildCh <- err
			},
		})
	}()

	select {
	case <-readyCh:
	case err := <-doneCh:
		t.Fatalf("watch exited before ready: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for watch ready")
	}

	// Verify initial build + sync link exist and point to built output.
	syncedBP := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-my-addon")
	syncedJS := filepath.Join(syncedBP, "scripts", "main.js")
	data, err := os.ReadFile(syncedJS)
	if err != nil {
		t.Fatalf("initial synced main.js missing: %v", err)
	}
	if !strings.Contains(string(data), "v1") {
		t.Fatalf("initial synced main.js = %q, want v1", string(data))
	}

	buildBPDir := filepath.Join(cfg.BuildDir, "my-addon", "behavior_packs")
	beforeInfo, err := os.Stat(buildBPDir)
	if err != nil {
		t.Fatal(err)
	}

	// Burst of 3 rapid edits should coalesce into 1 debounced rebuild.
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `export const version = "v2a"; console.log(version);`)
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `export const version = "v2b"; console.log(version);`)
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `export const version = "v2final"; console.log(version);`)

	if err := waitForSignal(t, rebuildCh, 5*time.Second, "debounced rebuild"); err != nil {
		t.Fatalf("rebuild failed: %v", err)
	}

	// Verify live symlink/junction still works and build pack dir kept its identity.
	afterInfo, err := os.Stat(buildBPDir)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(beforeInfo, afterInfo) {
		t.Errorf("build pack dir identity changed across watch rebuild")
	}
	updated, err := os.ReadFile(syncedJS)
	if err != nil {
		t.Fatalf("failed reading synced main.js after rebuild: %v", err)
	}
	if !strings.Contains(string(updated), "v2final") {
		t.Errorf("updated main.js = %q, want v2final", string(updated))
	}

	// Ensure no extra spurious rebuild fires (e.g., from writing into build/).
	select {
	case extra := <-rebuildCh:
		t.Errorf("unexpected extra rebuild triggered (possible feedback loop): %v", extra)
	case <-time.After(200 * time.Millisecond):
	}

	// Clean context cancellation.
	cancel()
	if err := waitForSignal(t, doneCh, 5*time.Second, "clean shutdown"); err != nil {
		t.Fatalf("Run returned error on cancel: %v", err)
	}
}

func TestWatch_DynamicallyWatchesNewlyCreatedDirectory(t *testing.T) {
	cfg, bpDir, _ := setupWatchProject(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan struct{})
	rebuildCh := make(chan error, 10)
	doneCh := make(chan error, 1)

	go func() {
		doneCh <- Run(ctx, cfg, Options{
			Only:     "behavior",
			Debounce: 60 * time.Millisecond,
			OnReady:  func() { close(readyCh) },
			OnRebuild: func(err error) {
				rebuildCh <- err
			},
		})
	}()

	select {
	case <-readyCh:
	case err := <-doneCh:
		t.Fatalf("watch exited before ready: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for watch ready")
	}

	// Create a brand new subdirectory after watch started.
	newDir := filepath.Join(bpDir, "functions", "nested")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := waitForSignal(t, rebuildCh, 5*time.Second, "rebuild after dir creation"); err != nil {
		t.Fatalf("rebuild after mkdir failed: %v", err)
	}

	// Now write a file inside the newly created directory; watcher must detect it.
	writeTestFile(t, filepath.Join(newDir, "hello.mcfunction"), "say dynamic")
	if err := waitForSignal(t, rebuildCh, 5*time.Second, "rebuild after file in new dir"); err != nil {
		t.Fatalf("rebuild after file in new dir failed: %v", err)
	}

	syncedFn := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-my-addon", "functions", "nested", "hello.mcfunction")
	data, err := os.ReadFile(syncedFn)
	if err != nil {
		t.Fatalf("synced new function missing: %v", err)
	}
	if string(data) != "say dynamic" {
		t.Errorf("synced function = %q, want %q", string(data), "say dynamic")
	}

	cancel()
	if err := waitForSignal(t, doneCh, 5*time.Second, "clean shutdown"); err != nil {
		t.Fatalf("Run returned error on cancel: %v", err)
	}
}

func TestWatch_IgnoresBuildDistGitNodeModulesWorld(t *testing.T) {
	cfg, _, _ := setupWatchProject(t)

	// Pre-create ignored directories under root before starting watch.
	for _, d := range []string{
		cfg.DistDir,
		filepath.Join(cfg.RootDir, ".git"),
		filepath.Join(cfg.RootDir, "node_modules", "pkg"),
		filepath.Join(cfg.WorldDir, "db"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(cfg.WorldDir, "level.dat"), "world-dat")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan struct{})
	rebuildCh := make(chan error, 10)
	doneCh := make(chan error, 1)

	go func() {
		doneCh <- Run(ctx, cfg, Options{
			Only:     "all",
			Debounce: 50 * time.Millisecond,
			OnReady:  func() { close(readyCh) },
			OnRebuild: func(err error) {
				rebuildCh <- err
			},
		})
	}()

	select {
	case <-readyCh:
	case err := <-doneCh:
		t.Fatalf("watch exited before ready: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for watch ready")
	}

	// Mutate files inside every ignored directory.
	writeTestFile(t, filepath.Join(cfg.BuildDir, "scratch.txt"), "x")
	writeTestFile(t, filepath.Join(cfg.DistDir, "release.mcaddon"), "x")
	writeTestFile(t, filepath.Join(cfg.RootDir, ".git", "index"), "x")
	writeTestFile(t, filepath.Join(cfg.RootDir, "node_modules", "pkg", "a.js"), "x")
	writeTestFile(t, filepath.Join(cfg.WorldDir, "level.dat"), "updated")
	writeTestFile(t, filepath.Join(cfg.WorldDir, "db", "0001.ldb"), "x")

	select {
	case err := <-rebuildCh:
		t.Fatalf("changes inside ignored directories must NOT trigger rebuild (got err=%v)", err)
	case <-time.After(250 * time.Millisecond):
	}

	cancel()
	if err := waitForSignal(t, doneCh, 5*time.Second, "clean shutdown"); err != nil {
		t.Fatalf("Run returned error on cancel: %v", err)
	}
}

func TestWatch_RecoversAfterBuildError(t *testing.T) {
	cfg, bpDir, _ := setupWatchProject(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan struct{})
	rebuildCh := make(chan error, 10)
	doneCh := make(chan error, 1)

	go func() {
		doneCh <- Run(ctx, cfg, Options{
			Only:     "behavior",
			Debounce: 50 * time.Millisecond,
			OnReady:  func() { close(readyCh) },
			OnRebuild: func(err error) {
				rebuildCh <- err
			},
		})
	}()

	select {
	case <-readyCh:
	case err := <-doneCh:
		t.Fatalf("watch exited before ready: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for watch ready")
	}

	// Introduce a TypeScript syntax error; watcher must report error and keep running.
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `const broken: number = ;`)
	if err := waitForSignal(t, rebuildCh, 5*time.Second, "failed rebuild"); err == nil {
		t.Fatal("expected build error for invalid TypeScript, got nil")
	}

	// Fix the syntax error; watcher must recover cleanly.
	writeTestFile(t, filepath.Join(bpDir, "scripts", "main.ts"), `export const recovered = "RECOVERED_OK"; console.log(recovered);`)
	if err := waitForSignal(t, rebuildCh, 5*time.Second, "recovered rebuild"); err != nil {
		t.Fatalf("expected recovery rebuild to succeed, got: %v", err)
	}

	syncedJS := filepath.Join(cfg.SyncTargetDir, "development_behavior_packs", "akhsync-my-addon", "scripts", "main.js")
	data, err := os.ReadFile(syncedJS)
	if err != nil {
		t.Fatalf("failed reading synced main.js after recovery: %v", err)
	}
	if !strings.Contains(string(data), "RECOVERED_OK") {
		t.Errorf("synced main.js = %q, want RECOVERED_OK", string(data))
	}

	cancel()
	if err := waitForSignal(t, doneCh, 5*time.Second, "clean shutdown"); err != nil {
		t.Fatalf("Run returned error on cancel: %v", err)
	}
}
