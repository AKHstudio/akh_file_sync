package build

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		return
	} else if errors.Is(err, fs.ErrNotExist) {
		t.Errorf("os.Stat(%q) = %v, want nil", path, err)
	} else {
		t.Fatal(err)
	}
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Errorf("%q exists, want not exist", path)
	} else if errors.Is(err, fs.ErrNotExist) {
		return
	} else {
		t.Fatal(err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(file) != want {
		t.Errorf("file content = %q, want %q", string(file), want)
	}
}

func TestScriptFilePattern(t *testing.T) {
	tests := []struct {
		name string
		ext  string
		want bool
	}{
		{name: "js", ext: ".js", want: true},
		{name: "ts", ext: ".ts", want: true},
		{name: "mjs", ext: ".mjs", want: true},
		{name: "mts", ext: ".mts", want: true},
		{name: "cjs", ext: ".cjs", want: true},
		{name: "cts", ext: ".cts", want: true},
		{name: "TS", ext: ".TS", want: true},
		{name: "json", ext: ".json", want: false},
		{name: "png", ext: ".png", want: false},
		{name: "tsx", ext: ".tsx", want: false},
		{name: "no extension", ext: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scriptFilePattern.MatchString(tt.ext)
			if got != tt.want {
				t.Errorf("scriptFilePattern.MatchString(%q) = %t, want %t", tt.ext, got, tt.want)
			}
		})
	}
}

func TestCopyPack_SkipScriptsEnabled(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src")
	dstPath := filepath.Join(dir, "build")

	files := []struct {
		name      string
		content   string
		wantExist bool
	}{
		{name: "manifest.json", content: `{"name":"test"}`, wantExist: true},
		{name: "scripts/main.ts", content: `import { world } from "@minecraft/server"`, wantExist: false},
		{name: "scripts/config.json", content: `{"debug":true}`, wantExist: true},
		{name: "scripts/util/a.ts", content: `export const a = 1;`, wantExist: false},
		{name: "scripts/util/b.ts", content: `console.log("hello")`, wantExist: false},
		{name: "texts/en_US.lang", content: "pack.name=Test", wantExist: true},
		// Dev / ignored repo files and directories must be excluded.
		{name: "README.md", content: "# Readme", wantExist: false},
		{name: "package.json", content: `{}`, wantExist: false},
		{name: ".gitignore", content: "build/", wantExist: false},
		{name: ".git/HEAD", content: "ref: refs/heads/main", wantExist: false},
		{name: "node_modules/pkg/index.json", content: `{}`, wantExist: false},
	}

	for _, file := range files {
		writeFile(t, filepath.Join(srcPath, file.name), file.content)
	}
	// Empty non-script directory must be preserved.
	if err := os.MkdirAll(filepath.Join(srcPath, "structures"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := copyPack(srcPath, dstPath, copyPackOptions{skipScripts: true}); err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		copiedPath := filepath.Join(dstPath, file.name)
		if file.wantExist {
			assertExists(t, copiedPath)
			assertFileContent(t, copiedPath, file.content)
		} else {
			assertNotExists(t, copiedPath)
		}
	}

	// Script-only subdir is not created; empty non-script dir IS preserved.
	assertNotExists(t, filepath.Join(dstPath, "scripts", "util"))
	assertNotExists(t, filepath.Join(dstPath, ".git"))
	assertNotExists(t, filepath.Join(dstPath, "node_modules"))
	assertExists(t, filepath.Join(dstPath, "structures"))
}

func TestCopyPack_PreservesJSWhenSkipScriptsFalse(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "rp")
	dstPath := filepath.Join(dir, "build_rp")

	writeFile(t, filepath.Join(srcPath, "manifest.json"), `{"name":"rp"}`)
	writeFile(t, filepath.Join(srcPath, "assets", "helper.js"), `console.log("keep me");`)

	if err := copyPack(srcPath, dstPath, copyPackOptions{skipScripts: false}); err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(dstPath, "manifest.json"))
	assertExists(t, filepath.Join(dstPath, "assets", "helper.js"))
	assertFileContent(t, filepath.Join(dstPath, "assets", "helper.js"), `console.log("keep me");`)
}

func TestCopyPack_Symlinks(t *testing.T) {
	t.Run("internal directory symlink and cycle do not crash", func(t *testing.T) {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "pack")
		dstPath := filepath.Join(dir, "out")

		writeFile(t, filepath.Join(srcPath, "manifest.json"), `{"name":"sym"}`)
		writeFile(t, filepath.Join(srcPath, "real_dir", "item.json"), `{"ok":true}`)

		// Internal symlink to directory (already visited or sibling) + ancestor cycle
		loopLink := filepath.Join(srcPath, "real_dir", "loop_to_root")
		if err := os.Symlink(srcPath, loopLink); err != nil {
			t.Skipf("symlink creation not permitted: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(loopLink) })

		if err := copyPack(srcPath, dstPath, copyPackOptions{skipScripts: false}); err != nil {
			t.Fatalf("copyPack failed on internal symlink cycle: %v", err)
		}
		assertExists(t, filepath.Join(dstPath, "real_dir", "item.json"))
	})

	t.Run("symlink pointing outside pack directory is rejected", func(t *testing.T) {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "pack")
		dstPath := filepath.Join(dir, "out")
		outsideFile := filepath.Join(dir, "secret.txt")

		writeFile(t, outsideFile, "secret")
		writeFile(t, filepath.Join(srcPath, "manifest.json"), `{"name":"sym"}`)

		escapeLink := filepath.Join(srcPath, "escape.txt")
		if err := os.Symlink(outsideFile, escapeLink); err != nil {
			t.Skipf("symlink creation not permitted: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(escapeLink) })

		err := copyPack(srcPath, dstPath, copyPackOptions{skipScripts: false})
		if err == nil {
			t.Fatalf("expected error for escaping symlink, got nil")
		}
		if !strings.Contains(err.Error(), "outside pack directory") {
			t.Errorf("err = %v, want mentioning outside pack directory", err)
		}
	})

	t.Run("broken symlink returns error", func(t *testing.T) {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "pack")
		dstPath := filepath.Join(dir, "out")

		writeFile(t, filepath.Join(srcPath, "manifest.json"), `{"name":"sym"}`)
		brokenLink := filepath.Join(srcPath, "broken.json")
		if err := os.Symlink(filepath.Join(srcPath, "missing.json"), brokenLink); err != nil {
			t.Skipf("symlink creation not permitted: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(brokenLink) })

		if err := copyPack(srcPath, dstPath, copyPackOptions{skipScripts: false}); err == nil {
			t.Fatalf("expected error for broken symlink, got nil")
		}
	})
}

func TestCopyPack_SrcNotExist(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src")
	dstPath := filepath.Join(dir, "build")

	err := copyPack(srcPath, dstPath, copyPackOptions{})
	if err != nil {
		t.Fatalf("copyPack(srcPath, dstPath) = %v, want nil", err)
	}

	assertNotExists(t, dstPath)
}

func TestCopyFile_ErrorCleansUpDestination(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "is_a_dir")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dstFile := filepath.Join(dir, "out.txt")

	// Passing a directory as src causes io.Copy to fail; partial dst must be removed.
	if err := copyFile(dstFile, srcDir); err == nil {
		t.Fatalf("expected error when copying directory as file, got nil")
	}
	assertNotExists(t, dstFile)
}
