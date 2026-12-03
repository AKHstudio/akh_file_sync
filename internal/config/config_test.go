package config_test

import (
	"akh_file_sync/internal/config"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

func TestLoadConfig_WithoutSrcDirSucceeds(t *testing.T) {
	root := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatalf("expected LoadConfig to succeed without src/ dir, got error: %v", err)
	}

	if cfg.RootDir != root {
		t.Errorf("RootDir = %q, want %q", cfg.RootDir, root)
	}
	if cfg.SrcDir != filepath.Join(root, "src") {
		t.Errorf("SrcDir = %q, want %q", cfg.SrcDir, filepath.Join(root, "src"))
	}
	if cfg.BuildDir != filepath.Join(root, "build") {
		t.Errorf("BuildDir = %q, want %q", cfg.BuildDir, filepath.Join(root, "build"))
	}
	if cfg.DistDir != filepath.Join(root, "dist") {
		t.Errorf("DistDir = %q, want %q", cfg.DistDir, filepath.Join(root, "dist"))
	}
	if cfg.WorldDirName != "world" {
		t.Errorf("WorldDirName = %q, want %q", cfg.WorldDirName, "world")
	}
	if cfg.WorldDir != filepath.Join(root, "world") {
		t.Errorf("WorldDir = %q, want %q", cfg.WorldDir, filepath.Join(root, "world"))
	}

	userCfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() unexpected error: %v", err)
	}
	wantSyncDir := filepath.Join(userCfgDir, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	if cfg.SyncTargetDir != wantSyncDir {
		t.Errorf("SyncTargetDir = %q, want %q", cfg.SyncTargetDir, wantSyncDir)
	}
	resolved, err := cfg.ResolveSyncTargetDir()
	if err != nil {
		t.Fatalf("ResolveSyncTargetDir() error: %v", err)
	}
	if resolved != wantSyncDir {
		t.Errorf("ResolveSyncTargetDir() = %q, want %q", resolved, wantSyncDir)
	}
}

func TestLoadConfig_ValidJSONAndUTF8BOMAndRelativeSyncTargetDir(t *testing.T) {
	root := t.TempDir()
	bom := []byte{0xEF, 0xBB, 0xBF}
	body := []byte(`{
		"$schema": "./schema.json",
		"syncTargetDir": "./custom/../mojang",
		"worldDirName": "My Bedrock World"
	}`)
	writeFile(t, filepath.Join(root, "akhsync.config.json"), append(bom, body...))

	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig with BOM failed: %v", err)
	}

	wantSync := filepath.Join(root, "mojang")
	if cfg.SyncTargetDir != wantSync {
		t.Errorf("SyncTargetDir = %q, want %q", cfg.SyncTargetDir, wantSync)
	}
	if cfg.WorldDirName != "My Bedrock World" {
		t.Errorf("WorldDirName = %q, want %q", cfg.WorldDirName, "My Bedrock World")
	}
	if cfg.WorldDir != filepath.Join(root, "My Bedrock World") {
		t.Errorf("WorldDir = %q, want %q", cfg.WorldDir, filepath.Join(root, "My Bedrock World"))
	}
}

func TestLoadConfig_AbsoluteSyncTargetDir(t *testing.T) {
	root := t.TempDir()
	absTarget := filepath.Join(t.TempDir(), "com.mojang")
	raw, err := json.Marshal(map[string]string{
		"syncTargetDir": absTarget,
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "akhsync.config.json"), raw)

	cfg, err := config.LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.SyncTargetDir != absTarget {
		t.Errorf("SyncTargetDir = %q, want %q", cfg.SyncTargetDir, absTarget)
	}
	if cfg.WorldDirName != "world" {
		t.Errorf("WorldDirName = %q, want default %q", cfg.WorldDirName, "world")
	}
}

func TestLoadConfig_InvalidJSONCases(t *testing.T) {
	tests := []struct {
		name           string
		content        string
		wantErrContain string
	}{
		{
			name:           "empty file",
			content:        "",
			wantErrContain: "akhsync.config.json",
		},
		{
			name:           "top-level null",
			content:        "null",
			wantErrContain: "JSON object",
		},
		{
			name:           "top-level array",
			content:        "[]",
			wantErrContain: "JSON object",
		},
		{
			name:           "top-level string",
			content:        `"hello"`,
			wantErrContain: "JSON object",
		},
		{
			name:           "null syncTargetDir",
			content:        `{"syncTargetDir": null}`,
			wantErrContain: "got null",
		},
		{
			name:           "null worldDirName",
			content:        `{"worldDirName": null}`,
			wantErrContain: "got null",
		},
		{
			name:           "null $schema",
			content:        `{"$schema": null}`,
			wantErrContain: "got null",
		},
		{
			name:           "non-string syncTargetDir",
			content:        `{"syncTargetDir": 123}`,
			wantErrContain: "must be a string",
		},
		{
			name:           "non-string worldDirName",
			content:        `{"worldDirName": true}`,
			wantErrContain: "must be a string",
		},
		{
			name:           "empty syncTargetDir",
			content:        `{"syncTargetDir": ""}`,
			wantErrContain: "syncTargetDir must not be empty",
		},
		{
			name:           "whitespace-only syncTargetDir",
			content:        `{"syncTargetDir": "   \t  "}`,
			wantErrContain: "syncTargetDir must not be empty",
		},
		{
			name:           "empty worldDirName",
			content:        `{"worldDirName": ""}`,
			wantErrContain: "worldDirName must not be empty",
		},
		{
			name:           "whitespace-only worldDirName",
			content:        `{"worldDirName": " \t\n "}`,
			wantErrContain: "worldDirName must not be empty",
		},
		{
			name:           "dot worldDirName",
			content:        `{"worldDirName": "."}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "dotdot worldDirName",
			content:        `{"worldDirName": ".."}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "traversal slash worldDirName",
			content:        `{"worldDirName": "../outside"}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "traversal backslash worldDirName",
			content:        `{"worldDirName": "..\\outside"}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "nested path worldDirName",
			content:        `{"worldDirName": "a/b"}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "absolute path worldDirName",
			content:        `{"worldDirName": "/etc"}`,
			wantErrContain: "invalid worldDirName",
		},
		{
			name:           "unknown key",
			content:        `{"unknownKey": "val"}`,
			wantErrContain: "unknown field",
		},
		{
			name:           "case-mismatched syncTargetDir",
			content:        `{"SYNCTARGETDIR": "/tmp/mojang"}`,
			wantErrContain: "unknown field",
		},
		{
			name:           "case-mismatched worldDirName",
			content:        `{"WorldDirName": "world"}`,
			wantErrContain: "unknown field",
		},
		{
			name:           "duplicate key",
			content:        `{"worldDirName": "a", "worldDirName": "b"}`,
			wantErrContain: "duplicate field",
		},
		{
			name:           "trailing json object",
			content:        `{}{}`,
			wantErrContain: "unexpected data after the JSON object",
		},
		{
			name:           "trailing invalid tokens",
			content:        `{} invalid`,
			wantErrContain: "unexpected trailing data",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cfgPath := filepath.Join(root, "akhsync.config.json")
			writeFile(t, cfgPath, []byte(tc.content))

			_, err := config.LoadConfig(root)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantErrContain) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantErrContain)
			}
			if !strings.Contains(err.Error(), cfgPath) {
				t.Errorf("error %q should include full configPath %q", err.Error(), cfgPath)
			}
		})
	}
}

func TestLoadConfig_DirectoryNamedConfigFileRejected(t *testing.T) {
	root := t.TempDir()
	cfgDir := filepath.Join(root, "akhsync.config.json")
	if err := os.Mkdir(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := config.LoadConfig(root)
	if err == nil {
		t.Fatal("expected error when akhsync.config.json is a directory, got nil")
	}
	if !strings.Contains(err.Error(), "directory") {
		t.Errorf("expected directory error, got: %v", err)
	}
}

func TestLoadConfig_OldConfigFiles(t *testing.T) {
	for _, oldName := range []string{"akhsync.config.ts", "akhsync.config.mts", "akhsync.config.js", "akhsync.config.mjs", "akhsync.config.cjs"} {
		t.Run(oldName, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, oldName), []byte("export default {}"))

			_, err := config.LoadConfig(root)
			if err == nil {
				t.Fatalf("expected error for legacy config %s, got nil", oldName)
			}
			if !strings.Contains(err.Error(), "old config filename") {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}

	t.Run("directory with old config name is ignored", func(t *testing.T) {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "akhsync.config.js"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadConfig(root); err != nil {
			t.Fatalf("directory with old config name should not fail LoadConfig: %v", err)
		}
	})
}

func TestLoadConfig_HeadlessUnsetEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("headless XDG/HOME env test targets Unix os.UserConfigDir behavior")
	}

	t.Run("omitted syncTargetDir succeeds in LoadConfig and errors lazily in ResolveSyncTargetDir", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "")
		root := t.TempDir()

		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatalf("LoadConfig should succeed in headless env when syncTargetDir is omitted, got: %v", err)
		}
		if cfg.SyncTargetDir != "" {
			t.Errorf("SyncTargetDir = %q, want empty in headless env", cfg.SyncTargetDir)
		}
		if _, err := cfg.ResolveSyncTargetDir(); err == nil {
			t.Fatal("expected ResolveSyncTargetDir to return error in headless env")
		}
	})

	t.Run("explicit syncTargetDir succeeds in headless env", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "")
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "akhsync.config.json"), []byte(`{"syncTargetDir": "./mojang"}`))

		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		want := filepath.Join(root, "mojang")
		resolved, err := cfg.ResolveSyncTargetDir()
		if err != nil {
			t.Fatalf("ResolveSyncTargetDir failed: %v", err)
		}
		if resolved != want {
			t.Errorf("ResolveSyncTargetDir() = %q, want %q", resolved, want)
		}
	})
}

func TestValidateSrcDir(t *testing.T) {
	t.Run("missing src dir", func(t *testing.T) {
		root := t.TempDir()
		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.ValidateSrcDir()
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("expected ErrNotExist, got: %v", err)
		}
	})

	t.Run("src is a regular file", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "src"), []byte("not a dir"))
		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.ValidateSrcDir()
		if err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("expected not a directory error, got: %v", err)
		}
	})

	t.Run("src is a directory", func(t *testing.T) {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.ValidateSrcDir(); err != nil {
			t.Fatalf("expected nil, got: %v", err)
		}
	})

	t.Run("non-ErrNotExist stat error is not swallowed", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("permission test requires non-root Unix")
		}
		root := t.TempDir()
		// Create a symlink loop at src so os.Stat returns ELOOP (not ErrNotExist).
		if err := os.Symlink(filepath.Join(root, "src"), filepath.Join(root, "src")); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.ValidateSrcDir()
		if err == nil {
			t.Fatal("expected error for symlink loop src, got nil")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected non-ErrNotExist error, got: %v", err)
		}
	})
}

func TestGetConfig_ConcurrentRaceFree(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "akhsync.config.json"), []byte(`{"worldDirName": "race_world"}`))

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg, err := config.GetConfig()
			if err != nil {
				errs <- err
				return
			}
			if cfg.WorldDirName != "race_world" {
				errs <- errors.New("unexpected WorldDirName: " + cfg.WorldDirName)
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent GetConfig error: %v", err)
	}
}

func TestConfig_DirectStructLiteral(t *testing.T) {
	cfg := config.Config{
		SyncTargetDir: "/tmp/mojang",
		WorldDirName:  "world",
		RootDir:       "/tmp/project",
	}
	got, err := cfg.ResolveSyncTargetDir()
	if err != nil {
		t.Fatalf("ResolveSyncTargetDir failed: %v", err)
	}
	if got != "/tmp/mojang" {
		t.Errorf("got %q, want %q", got, "/tmp/mojang")
	}
}

func TestSchemaJSON_ValidAndLFNormalized(t *testing.T) {
	schemaPath := filepath.Join("..", "..", "schema.json")
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("failed to read schema.json: %v", err)
	}
	if bytes.Contains(data, []byte("\r")) {
		t.Error("schema.json contains CR (\\r); expected LF line endings")
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Error("schema.json missing trailing newline")
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("schema.json is not valid JSON: %v", err)
	}
}
