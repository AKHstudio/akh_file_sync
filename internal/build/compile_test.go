package build

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	esbuild "github.com/evanw/esbuild/pkg/api"
)

func TestCompile_DevMode(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.ts"), "const x: number = 1; console.log(x);")
	writeFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	_, err := compile(filepath.Join(dir, "main.ts"), filepath.Join(dir, "main.js"), filepath.Join(dir, "tsconfig.json"), true)
	if err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(dir, "main.js"))
	assertExists(t, filepath.Join(dir, "main.js.map"))
}

func TestCompile_ProductMode(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.ts"), "const x: number = 1; console.log(x);")
	writeFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	_, err := compile(filepath.Join(dir, "main.ts"), filepath.Join(dir, "main.js"), filepath.Join(dir, "tsconfig.json"), false)
	if err != nil {
		t.Fatal(err)
	}

	assertExists(t, filepath.Join(dir, "main.js"))
	assertNotExists(t, filepath.Join(dir, "main.js.map"))
}

func TestCompile_SyntaxErr(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.ts"), "const x: number = ;")
	writeFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	messages, err := compile(filepath.Join(dir, "main.ts"), filepath.Join(dir, "main.js"), filepath.Join(dir, "tsconfig.json"), false)
	if !errors.Is(err, ErrCompileFailed) {
		t.Fatalf("error = %v, want ErrCompileFailed", err)
	}
	if len(messages) == 0 {
		t.Fatal("len(messages) == 0, want compile message")
	}

	if messages[0].Kind != esbuild.ErrorMessage {
		t.Fatal("esbuild message is not error., want esbuild.ErrorMessage")
	}
}

func TestCompile_WithoutTsconfigSucceeds(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.js"), `export const greeting = "hello"; console.log(greeting);`)

	messages, err := compile(filepath.Join(dir, "main.js"), filepath.Join(dir, "out.js"), "", false)
	if err != nil {
		t.Fatalf("compile without tsconfig failed: %v (messages=%+v)", err, messages)
	}

	assertExists(t, filepath.Join(dir, "out.js"))
}

func TestCompile_ExplicitMissingTsconfigFails(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.ts"), "const x: number = 0; console.log(x)")

	messages, err := compile(filepath.Join(dir, "main.ts"), filepath.Join(dir, "main.js"), filepath.Join(dir, "tsconfig.json"), false)
	if !errors.Is(err, ErrCompileFailed) {
		t.Fatalf("error = %v, want ErrCompileFailed", err)
	}
	if len(messages) == 0 {
		t.Fatal("not error, want err")
	}

	if messages[0].Kind != esbuild.ErrorMessage {
		t.Fatal("esbuild message is not error., want esbuild.ErrorMessage")
	}
	if !strings.Contains(messages[0].Text, "Cannot find tsconfig file") {
		t.Fatalf("not cannot find tsconfig file error, want Cannot find tsconfig file %q", filepath.Join(dir, "tsconfig.json"))
	}
}

func TestCompile_External(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "main.ts"), `import { world } from "@minecraft/server"; world.sendMessage("hello")`)
	writeFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	_, err := compile(filepath.Join(dir, "main.ts"), filepath.Join(dir, "main.js"), filepath.Join(dir, "tsconfig.json"), false)
	if err != nil {
		t.Fatal(err)
	}

	file, err := os.ReadFile(filepath.Join(dir, "main.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(file), "@minecraft/server") {
		t.Fatal("not contains external module, want @minecraft/server")
	}
}

func TestCompile_TsconfigPathsAlias(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "tsconfig.json"), `{
		"compilerOptions": {
			"baseUrl": "./",
			"paths": {
				"@/*": ["scripts/*"],
				"@minecraft/math": ["vendor/math/index.ts"]
			}
		}
	}`)
	writeFile(t, filepath.Join(dir, "vendor", "math", "index.ts"), `export function add(a: number, b: number): number { return a + b; }`)
	writeFile(t, filepath.Join(dir, "scripts", "util.ts"), `export const label = "ALIAS_OK";`)
	writeFile(t, filepath.Join(dir, "scripts", "main.ts"), `
		import { label } from "@/util";
		import { add } from "@minecraft/math";
		console.log(label, add(2, 3));
	`)

	outFile := filepath.Join(dir, "out", "main.js")
	messages, err := compile(filepath.Join(dir, "scripts", "main.ts"), outFile, filepath.Join(dir, "tsconfig.json"), true)
	if err != nil {
		t.Fatalf("compile with tsconfig paths failed: %v (messages=%+v)", err, messages)
	}

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, "ALIAS_OK") {
		t.Errorf("bundled output missing @/util code: %s", out)
	}
	if !strings.Contains(out, "function add") {
		t.Errorf("bundled output missing @minecraft/math aliased code: %s", out)
	}
}
