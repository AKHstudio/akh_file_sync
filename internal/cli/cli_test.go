package cli

import (
	"akh_file_sync/internal/link"
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	junction "github.com/nyaosorg/go-windows-junction"
)

func runCLI(t *testing.T, args ...string) (stdout string, stderr string, err error) {
	t.Helper()
	return runCLIContext(t, context.Background(), args...)
}

func runCLIContext(t *testing.T, ctx context.Context, args ...string) (stdout string, stderr string, err error) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)
	err = cmd.ExecuteContext(ctx)
	return outBuf.String(), errBuf.String(), err
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeConfigJSON(t *testing.T, rootDir, syncTargetDir string, withBOM bool) {
	t.Helper()
	raw, err := json.Marshal(map[string]string{
		"syncTargetDir": syncTargetDir,
	})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	if withBOM {
		raw = append([]byte{0xEF, 0xBB, 0xBF}, raw...)
	}
	writeTestFile(t, filepath.Join(rootDir, "akhsync.config.json"), raw)
}

func makeBPManifest(name, headerUUID, dataUUID, scriptUUID, scriptEntry, depUUID string) string {
	modules := fmt.Sprintf(`{"type": "data", "uuid": %q, "version": [1, 0, 0]}`, dataUUID)
	if scriptUUID != "" {
		modules += fmt.Sprintf(`, {"type": "script", "language": "javascript", "uuid": %q, "version": [1, 0, 0], "entry": %q}`, scriptUUID, scriptEntry)
	}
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
    "version": [1, 2, 3],
    "min_engine_version": [1, 20, 0]
  },
  "modules": [%s]%s
}`, name, headerUUID, modules, deps)
}

func makeRPManifest(name, headerUUID, resUUID string) string {
	return fmt.Sprintf(`{
  "format_version": 2,
  "header": {
    "name": %q,
    "description": "rp",
    "uuid": %q,
    "version": [1, 2, 3],
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    {"type": "resources", "uuid": %q, "version": [1, 0, 0]}
  ]
}`, name, headerUUID, resUUID)
}

func buildBedrockLevelDat(storageVersion uint32, levelName string) []byte {
	var payload bytes.Buffer
	writeStr := func(s string) {
		_ = binary.Write(&payload, binary.LittleEndian, uint16(len(s)))
		payload.WriteString(s)
	}
	// Root TAG_Compound ("")
	payload.WriteByte(10)
	writeStr("")
	// TAG_Int ("GameType" = 1)
	payload.WriteByte(3)
	writeStr("GameType")
	_ = binary.Write(&payload, binary.LittleEndian, int32(1))
	// TAG_String ("LevelName")
	payload.WriteByte(8)
	writeStr("LevelName")
	writeStr(levelName)
	// TAG_End
	payload.WriteByte(0)

	out := make([]byte, 8+payload.Len())
	binary.LittleEndian.PutUint32(out[0:4], storageVersion)
	binary.LittleEndian.PutUint32(out[4:8], uint32(payload.Len()))
	copy(out[8:], payload.Bytes())
	return out
}

func parseLevelDatHeaderAndName(t *testing.T, data []byte) (storageVer uint32, declaredLen uint32, levelName string) {
	t.Helper()
	if len(data) < 8 {
		t.Fatalf("level.dat too short: %d bytes", len(data))
	}
	storageVer = binary.LittleEndian.Uint32(data[0:4])
	declaredLen = binary.LittleEndian.Uint32(data[4:8])
	if int(declaredLen) != len(data)-8 {
		t.Fatalf("level.dat header payloadLen=%d, actual=%d", declaredLen, len(data)-8)
	}
	// Minimal scan of flat root TAG_Compound used in test level.dat
	pos := 8
	if data[pos] != 10 {
		t.Fatalf("root tag=%d, want 10", data[pos])
	}
	pos++
	rootNameLen := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
	pos += 2 + rootNameLen

	for pos < len(data) {
		tagType := data[pos]
		pos++
		if tagType == 0 {
			break
		}
		nameLen := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
		name := string(data[pos : pos+nameLen])
		pos += nameLen
		switch tagType {
		case 3:
			pos += 4
		case 8:
			valLen := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
			pos += 2
			val := string(data[pos : pos+valLen])
			pos += valLen
			if name == "LevelName" {
				levelName = val
			}
		default:
			t.Fatalf("unexpected tag type %d in test level.dat", tagType)
		}
	}
	return storageVer, declaredLen, levelName
}

func readZipMap(t *testing.T, zipPath string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip %q: %v", zipPath, err)
	}
	defer r.Close()
	out := make(map[string][]byte, len(r.File))
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open entry %q: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read entry %q: %v", f.Name, err)
		}
		out[f.Name] = b
	}
	return out
}

func normalizeReadlink(t *testing.T, linkPath string) string {
	t.Helper()
	raw, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatalf("os.Readlink(%q): %v", linkPath, err)
	}
	raw = strings.TrimPrefix(raw, `\??\`)
	raw = strings.TrimPrefix(raw, `\\?\`)
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(filepath.Dir(linkPath), raw)
	}
	abs, err := filepath.Abs(filepath.Clean(raw))
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", raw, err)
	}
	return abs
}

func sameTargetPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// --- Unit Tests ---

func TestCLI_VersionAndResolveVersion(t *testing.T) {
	origVersion := version
	t.Cleanup(func() { version = origVersion })

	version = "dev"
	if got := resolveVersion(); got != "dev" {
		t.Errorf("default resolveVersion() = %q, want %q", got, "dev")
	}

	version = "v2.3.4-test"
	if got := resolveVersion(); got != "v2.3.4-test" {
		t.Errorf("override resolveVersion() = %q, want %q", got, "v2.3.4-test")
	}

	// Verify both --version and -v work and print the resolved version.
	for _, flag := range []string{"--version", "-v"} {
		stdout, _, err := runCLI(t, flag)
		if err != nil {
			t.Fatalf("akhsync %s failed: %v", flag, err)
		}
		if !strings.Contains(stdout, "v2.3.4-test") {
			t.Errorf("akhsync %s stdout = %q, want substring %q", flag, stdout, "v2.3.4-test")
		}
	}
}

func TestCLI_FlagIsolationAndValidation(t *testing.T) {
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	rpUUID := "10101010-1010-4010-8010-101010101021"
	writeTestFile(t, filepath.Join(root, "src", "iso", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("Iso", "10101010-1010-4010-8010-101010101011", "10101010-1010-4010-8010-101010101012", "", "", rpUUID),
	))
	writeTestFile(t, filepath.Join(root, "src", "iso", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("Iso RP", rpUUID, "10101010-1010-4010-8010-101010101022"),
	))

	// Run build with --only behavior -d
	if _, _, err := runCLI(t, "build", "--only", "behavior", "-d"); err != nil {
		t.Fatalf("build --only behavior -d failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "iso", "resource_packs")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected resource_packs not built under --only behavior, err=%v", err)
	}

	// Next invocation WITHOUT --only must default back to "all" (no global flag leak!).
	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("second build (default --only all) failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "iso", "resource_packs", "manifest.json")); err != nil {
		t.Fatalf("expected resource_packs built on fresh invocation, err=%v", err)
	}

	// Verify errors are returned directly WITHOUT "failed command execute:" wrapper.
	errorCases := []struct {
		name           string
		args           []string
		wantErrContain string
	}{
		{"invalid --only on build", []string{"build", "--only", "nope"}, "invalid value"},
		{"empty --type on dist", []string{"dist", "--type="}, "invalid --type"},
		{"traversal --set-version on dist", []string{"dist", "--set-version", "1.0.0-../../pwned"}, "invalid --set-version"},
		{"unknown --development flag on async", []string{"async", "--development"}, "unknown flag"},
		{"unknown -d flag on async", []string{"async", "-d"}, "unknown shorthand flag"},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := runCLI(t, tc.args...)
			if err == nil {
				t.Fatalf("expected error for %v, got nil", tc.args)
			}
			if strings.Contains(err.Error(), "failed command execute:") {
				t.Errorf("error %q must not have redundant 'failed command execute:' prefix", err.Error())
			}
			if !strings.Contains(err.Error(), tc.wantErrContain) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantErrContain)
			}
		})
	}
}

// --- E2E Integration Tests (Cross-Platform: Linux & Windows) ---

func TestE2E_StandardTSAddonLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ts-addon-project")
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	writeTestFile(t, filepath.Join(root, "package.json"), []byte(`{"name": "ts-addon-project", "version": "1.5.0"}`))
	writeTestFile(t, filepath.Join(root, "tsconfig.json"), []byte(`{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@lib/*": ["src/my-addon/behavior_packs/scripts/lib/*"]
    }
  }
}`))

	rpUUID := "11111111-1111-4111-8111-111111111121"
	writeTestFile(t, filepath.Join(root, "src", "my-addon", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("My Addon", "11111111-1111-4111-8111-111111111111", "11111111-1111-4111-8111-111111111112", "11111111-1111-4111-8111-111111111113", "scripts/main.js", rpUUID),
	))
	writeTestFile(t, filepath.Join(root, "src", "my-addon", "behavior_packs", "scripts", "lib", "greet.ts"), []byte(`export function greet(): string { return "hello-from-alias"; }`))
	writeTestFile(t, filepath.Join(root, "src", "my-addon", "behavior_packs", "scripts", "main.ts"), []byte(`import { greet } from "@lib/greet"; console.log(greet());`))
	writeTestFile(t, filepath.Join(root, "src", "my-addon", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("My Addon RP", rpUUID, "11111111-1111-4111-8111-111111111122"),
	))
	writeTestFile(t, filepath.Join(root, "src", "my-addon", "resource_packs", "textures", "ui.txt"), []byte("img"))

	origWorldDat := buildBedrockLevelDat(10, "Original Name")
	writeTestFile(t, filepath.Join(root, "world", "level.dat"), origWorldDat)
	writeTestFile(t, filepath.Join(root, "world", "levelname.txt"), []byte("Original Name"))
	writeTestFile(t, filepath.Join(root, "world", "db", "CURRENT"), []byte("MANIFEST-000001\n"))
	if err := os.MkdirAll(filepath.Join(root, "world", "behavior_packs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "world", "resource_packs"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. build -d
	if _, _, err := runCLI(t, "build", "-d"); err != nil {
		t.Fatalf("build -d failed: %v", err)
	}
	builtMainJS := filepath.Join(root, "build", "my-addon", "behavior_packs", "scripts", "main.js")
	jsBytes, err := os.ReadFile(builtMainJS)
	if err != nil {
		t.Fatalf("expected compiled main.js: %v", err)
	}
	if !strings.Contains(string(jsBytes), "hello-from-alias") {
		t.Errorf("compiled main.js missing aliased import output: %s", string(jsBytes))
	}

	// 2. sync -> link points to BuildDir (not SrcDir)
	if _, _, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	builtBPDir := filepath.Join(root, "build", "my-addon", "behavior_packs")
	bpLink := filepath.Join(mojang, "development_behavior_packs", "akhsync-my-addon")
	rpLink := filepath.Join(mojang, "development_resource_packs", "akhsync-my-addon")
	if got := normalizeReadlink(t, bpLink); !sameTargetPath(got, builtBPDir) {
		t.Errorf("BP link = %q, want %q", got, builtBPDir)
	}

	// 3. Repeat sync idempotency + os.SameFile on pack dir + live link after rebuild
	beforeInfo, err := os.Stat(builtBPDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("repeat sync failed: %v", err)
	}
	afterInfo, err := os.Stat(builtBPDir)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(beforeInfo, afterInfo) {
		t.Error("build/my-addon/behavior_packs directory identity changed on rebuild (junction safety violated)")
	}
	if _, err := os.Stat(filepath.Join(bpLink, "scripts", "main.js")); err != nil {
		t.Errorf("linked main.js not accessible through junction/symlink after rebuild: %v", err)
	}

	// 4. dist -t addon,world --set-world-name "Automated World"
	if _, _, err := runCLI(t, "dist", "-t", "addon,world", "--set-world-name", "Automated World"); err != nil {
		t.Fatalf("dist -t addon,world failed: %v", err)
	}

	mcaddon := readZipMap(t, filepath.Join(root, "dist", "my-addon-1.2.3.mcaddon"))
	for _, want := range []string{"behavior_packs/manifest.json", "behavior_packs/scripts/main.js", "resource_packs/manifest.json"} {
		if _, ok := mcaddon[want]; !ok {
			t.Errorf(".mcaddon missing %q", want)
		}
	}

	mcworld := readZipMap(t, filepath.Join(root, "dist", "ts-addon-project-world-1.5.0.mcworld"))
	storageVer, _, gotLevelName := parseLevelDatHeaderAndName(t, mcworld["level.dat"])
	if storageVer != 10 {
		t.Errorf("mcworld level.dat storageVersion=%d, want 10", storageVer)
	}
	if gotLevelName != "Automated World" {
		t.Errorf("mcworld level.dat LevelName=%q, want %q", gotLevelName, "Automated World")
	}
	if string(mcworld["levelname.txt"]) != "Automated World" {
		t.Errorf("mcworld levelname.txt=%q, want %q", string(mcworld["levelname.txt"]), "Automated World")
	}
	if _, ok := mcworld["behavior_packs/my-addon-1.2.3/scripts/main.js"]; !ok {
		t.Error("mcworld missing injected behavior pack")
	}

	// Original world/level.dat untouched
	gotOrigDat, err := os.ReadFile(filepath.Join(root, "world", "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotOrigDat, origWorldDat) {
		t.Error("original world/level.dat was modified!")
	}

	// 5. async cleanup
	if _, _, err := runCLI(t, "async"); err != nil {
		t.Fatalf("async failed: %v", err)
	}
	for _, p := range []string{bpLink, rpLink} {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected %q removed after async, lstat=%v", p, err)
		}
	}
}

func TestE2E_PureJSFlatRootNoSrcNoTsconfig(t *testing.T) {
	root := filepath.Join(t.TempDir(), "flat-js")
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	// Pure JS flat-root RP directly in project root (no src/, no tsconfig.json)
	writeTestFile(t, filepath.Join(root, "manifest.json"), []byte(
		makeRPManifest("Flat JS RP", "22222222-2222-4222-8222-222222222211", "22222222-2222-4222-8222-222222222212"),
	))
	writeTestFile(t, filepath.Join(root, "ui", "helper.js"), []byte(`console.log("rp-js-kept");`))

	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("flat-root build failed: %v", err)
	}
	rpHelper := filepath.Join(root, "build", "flat-js", "resource_packs", "ui", "helper.js")
	if _, err := os.Stat(rpHelper); err != nil {
		t.Fatalf("expected RP .js preserved in build output: %v", err)
	}

	if _, _, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("flat-root sync failed: %v", err)
	}
	rpLink := filepath.Join(mojang, "development_resource_packs", "akhsync-flat-js")
	if _, err := os.Stat(filepath.Join(rpLink, "ui", "helper.js")); err != nil {
		t.Fatalf("expected synced RP helper.js accessible: %v", err)
	}

	if _, _, err := runCLI(t, "async"); err != nil {
		t.Fatalf("flat-root async failed: %v", err)
	}
	if _, err := os.Lstat(rpLink); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected flat-root RP link removed, err=%v", err)
	}
}

func TestE2E_MultiAddonAndMultiPack(t *testing.T) {
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	// 1. bp-only
	writeTestFile(t, filepath.Join(root, "src", "bp-only", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("BP Only", "31111111-1111-4111-8111-111111111111", "31111111-1111-4111-8111-111111111112", "", "", ""),
	))
	// 2. rp-only
	writeTestFile(t, filepath.Join(root, "src", "rp-only", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("RP Only", "32222222-2222-4222-8222-222222222211", "32222222-2222-4222-8222-222222222212"),
	))
	// 3. full-addon
	fullRP := "33333333-3333-4333-8333-333333333321"
	writeTestFile(t, filepath.Join(root, "src", "full-addon", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("Full", "33333333-3333-4333-8333-333333333311", "33333333-3333-4333-8333-333333333312", "", "", fullRP),
	))
	writeTestFile(t, filepath.Join(root, "src", "full-addon", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("Full RP", fullRP, "33333333-3333-4333-8333-333333333322"),
	))
	writeTestFile(t, filepath.Join(root, "src", "full-addon", "resource_packs", "keep.txt"), []byte("keep-rp"))
	// 4. multi-pack (2 BP + 2 RP linked in one dependency component)
	mpRP1 := "34444444-4444-4444-8444-444444444431"
	mpRP2 := "34444444-4444-4444-8444-444444444441"
	writeTestFile(t, filepath.Join(root, "src", "multi-pack", "bp_a", "manifest.json"), []byte(
		makeBPManifest("MP", "34444444-4444-4444-8444-444444444411", "34444444-4444-4444-8444-444444444412", "", "", mpRP1),
	))
	writeTestFile(t, filepath.Join(root, "src", "multi-pack", "bp_b", "manifest.json"), []byte(
		fmt.Sprintf(`{
  "format_version": 2,
  "header": {"name": "MP", "description": "bp2", "uuid": "34444444-4444-4444-8444-444444444421", "version": [1, 2, 3], "min_engine_version": [1, 20, 0]},
  "modules": [{"type": "data", "uuid": "34444444-4444-4444-8444-444444444422", "version": [1, 0, 0]}],
  "dependencies": [{"uuid": %q, "version": [1, 2, 3]}, {"uuid": %q, "version": [1, 2, 3]}]
}`, mpRP1, mpRP2),
	))
	writeTestFile(t, filepath.Join(root, "src", "multi-pack", "rp_a", "manifest.json"), []byte(
		makeRPManifest("MP", mpRP1, "34444444-4444-4444-8444-444444444432"),
	))
	writeTestFile(t, filepath.Join(root, "src", "multi-pack", "rp_b", "manifest.json"), []byte(
		makeRPManifest("MP", mpRP2, "34444444-4444-4444-8444-444444444442"),
	))

	// Build all
	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("build all failed: %v", err)
	}
	// Build full-addon --only behavior -> sibling RP preserved!
	if _, _, err := runCLI(t, "build", "full-addon", "--only", "behavior"); err != nil {
		t.Fatalf("build full-addon --only behavior failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "full-addon", "resource_packs", "keep.txt")); err != nil {
		t.Fatalf("sibling resource_packs wiped by --only behavior: %v", err)
	}

	// Sync all -> -2 links created, no dangling links for single-pack addons
	if _, _, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("sync all failed: %v", err)
	}
	for _, wantLink := range []string{
		filepath.Join(mojang, "development_behavior_packs", "akhsync-bp-only"),
		filepath.Join(mojang, "development_resource_packs", "akhsync-rp-only"),
		filepath.Join(mojang, "development_behavior_packs", "akhsync-full-addon"),
		filepath.Join(mojang, "development_resource_packs", "akhsync-full-addon"),
		filepath.Join(mojang, "development_behavior_packs", "akhsync-multi-pack"),
		filepath.Join(mojang, "development_behavior_packs", "akhsync-multi-pack-2"),
		filepath.Join(mojang, "development_resource_packs", "akhsync-multi-pack"),
		filepath.Join(mojang, "development_resource_packs", "akhsync-multi-pack-2"),
	} {
		if _, err := os.Stat(wantLink); err != nil {
			t.Errorf("expected live link %q: %v", wantLink, err)
		}
	}
	for _, noLink := range []string{
		filepath.Join(mojang, "development_resource_packs", "akhsync-bp-only"),
		filepath.Join(mojang, "development_behavior_packs", "akhsync-rp-only"),
	} {
		if _, err := os.Lstat(noLink); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("unexpected dangling link %q: %v", noLink, err)
		}
	}

	// dist -t addon -> 4 .mcaddon files
	if _, _, err := runCLI(t, "dist", "-t", "addon"); err != nil {
		t.Fatalf("dist -t addon failed: %v", err)
	}
	for _, name := range []string{
		"bp-only-1.2.3.mcaddon",
		"rp-only-1.2.3.mcaddon",
		"full-addon-1.2.3.mcaddon",
		"multi-pack-1.2.3.mcaddon",
	} {
		if _, err := os.Stat(filepath.Join(root, "dist", name)); err != nil {
			t.Errorf("expected dist/%s: %v", name, err)
		}
	}

	// dist full-addon -t addon --only behavior
	if _, _, err := runCLI(t, "dist", "full-addon", "-t", "addon", "--only", "behavior"); err != nil {
		t.Fatalf("dist full-addon --only behavior failed: %v", err)
	}
	fullOnlyBP := readZipMap(t, filepath.Join(root, "dist", "full-addon-1.2.3.mcaddon"))
	if _, ok := fullOnlyBP["behavior_packs/manifest.json"]; !ok {
		t.Error("expected behavior_packs/manifest.json")
	}
	for k := range fullOnlyBP {
		if strings.HasPrefix(k, "resource_packs/") {
			t.Errorf("unexpected resource pack entry %q", k)
		}
	}

	// async cleanup
	if _, _, err := runCLI(t, "async"); err != nil {
		t.Fatalf("async all failed: %v", err)
	}
}

func TestE2E_BOMJSONCMixedCaseAndV1Legacy(t *testing.T) {
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	// UTF-8 BOM akhsync.config.json
	writeConfigJSON(t, root, mojang, true)
	t.Chdir(root)

	// Addon 1: UTF-8 BOM + JSONC + mixed-case Manifest.json + "Script" + .mjs entry
	bom := []byte{0xEF, 0xBB, 0xBF}
	jsoncManifest := `// JSONC comment
{
  "format_version": 2,
  /* block comment */
  "header": {
    "name": "Mixed Case",
    "description": "bom",
    "uuid": "41111111-1111-4111-8111-111111111111",
    "version": [1, 0, 0],
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    {"type": "Script", "language": "javascript", "uuid": "41111111-1111-4111-8111-111111111112", "version": [1, 0, 0], "entry": "scripts/entry.mjs"}
  ]
}`
	writeTestFile(t, filepath.Join(root, "src", "bom-addon", "behavior_packs", "Manifest.json"), append(bom, []byte(jsoncManifest)...))
	writeTestFile(t, filepath.Join(root, "src", "bom-addon", "behavior_packs", "scripts", "entry.mts"), []byte(`export const ok: boolean = true; console.log(ok);`))

	// Addon 2: v1 client_data / javascript legacy module
	v1Manifest := `{
  "format_version": 1,
  "header": {
    "name": "Legacy V1",
    "description": "v1",
    "uuid": "42222222-2222-4222-8222-222222222211",
    "version": [1, 0, 0]
  },
  "modules": [
    {"type": "client_data", "uuid": "42222222-2222-4222-8222-222222222212", "version": [1, 0, 0]},
    {"type": "javascript", "uuid": "42222222-2222-4222-8222-222222222213", "version": [1, 0, 0], "entry": "scripts/legacy.js"}
  ]
}`
	writeTestFile(t, filepath.Join(root, "src", "v1-addon", "behavior_packs", "manifest.json"), []byte(v1Manifest))
	writeTestFile(t, filepath.Join(root, "src", "v1-addon", "behavior_packs", "scripts", "legacy.ts"), []byte(`console.log("v1-compiled");`))

	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("build BOM/JSONC/v1 failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "build", "bom-addon", "behavior_packs", "scripts", "entry.mjs")); err != nil {
		t.Errorf("expected preserved .mjs output: %v", err)
	}
	legacyBytes, err := os.ReadFile(filepath.Join(root, "build", "v1-addon", "behavior_packs", "scripts", "legacy.js"))
	if err != nil {
		t.Fatalf("expected compiled v1 legacy.js: %v", err)
	}
	if !strings.Contains(string(legacyBytes), "v1-compiled") {
		t.Errorf("unexpected v1 legacy.js content: %s", string(legacyBytes))
	}
}

func TestE2E_CustomNestedPacksAndWorldDuplicateUUID(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fantasy-proj")
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	bpUUID := "51111111-1111-4111-8111-111111111111"
	rpUUID := "51111111-1111-4111-8111-111111111121"
	bpMan := makeBPManifest("Fantasy BP", bpUUID, "51111111-1111-4111-8111-111111111112", "", "", rpUUID)
	rpMan := makeRPManifest("Fantasy RP", rpUUID, "51111111-1111-4111-8111-111111111122")

	writeTestFile(t, filepath.Join(root, "packs", "fantasy-pack", "bp", "manifest.json"), []byte(bpMan))
	writeTestFile(t, filepath.Join(root, "packs", "fantasy-pack", "rp", "manifest.json"), []byte(rpMan))

	// Place a duplicate-UUID copy inside world/behavior_packs!
	writeTestFile(t, filepath.Join(root, "world", "level.dat"), buildBedrockLevelDat(10, "Fantasy World"))
	writeTestFile(t, filepath.Join(root, "world", "db", "CURRENT"), []byte("ok\n"))
	writeTestFile(t, filepath.Join(root, "world", "behavior_packs", "installed_bp", "manifest.json"), []byte(bpMan))
	if err := os.MkdirAll(filepath.Join(root, "world", "resource_packs"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("build with duplicate UUID in world/ failed: %v", err)
	}
	if _, _, err := runCLI(t, "dist", "-t", "addon,world"); err != nil {
		t.Fatalf("dist -t addon,world with duplicate UUID in world/ failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "dist", "fantasy-pack-1.2.3.mcaddon")); err != nil {
		t.Errorf("expected fantasy-pack .mcaddon: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "dist", "fantasy-proj-world-1.2.3.mcworld")); err != nil {
		t.Errorf("expected fantasy-proj .mcworld: %v", err)
	}
}

func TestE2E_SafetyAndNegativeCases(t *testing.T) {
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	writeTestFile(t, filepath.Join(root, "src", "addon-safe", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("Safe", "61111111-1111-4111-8111-111111111111", "61111111-1111-4111-8111-111111111112", "", "", ""),
	))

	// 1. sync --no-build fails when build/ is missing
	if _, _, err := runCLI(t, "sync", "--no-build"); err == nil {
		t.Fatal("expected sync --no-build to fail when build/ is missing")
	}

	// Build once so build/addon-safe/behavior_packs exists
	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	// 2. Real directory at akhsync-addon-safe refuses sync and async with ErrNotLink, preserving user file
	bpMount := filepath.Join(mojang, "development_behavior_packs", "akhsync-addon-safe")
	userFile := filepath.Join(bpMount, "user-data.txt")
	writeTestFile(t, userFile, []byte("do-not-delete"))

	if _, _, err := runCLI(t, "sync", "--no-build"); !errors.Is(err, link.ErrNotLink) {
		t.Fatalf("sync over real dir expected ErrNotLink, got: %v", err)
	}
	if _, _, err := runCLI(t, "async"); !errors.Is(err, link.ErrNotLink) {
		t.Fatalf("async over real dir expected ErrNotLink, got: %v", err)
	}
	if b, err := os.ReadFile(userFile); err != nil || string(b) != "do-not-delete" {
		t.Fatalf("user file in real dir damaged: err=%v content=%q", err, string(b))
	}
	if err := os.RemoveAll(bpMount); err != nil {
		t.Fatal(err)
	}

	// 3. Cross-platform broken/dangling link recovers on sync and removes cleanly on async
	ephemeral := filepath.Join(t.TempDir(), "ephemeral-target")
	if err := os.MkdirAll(ephemeral, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := junction.Create(ephemeral, bpMount); err != nil {
		t.Fatalf("junction.Create broken seed: %v", err)
	}
	if err := os.RemoveAll(ephemeral); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLI(t, "sync", "--no-build"); err != nil {
		t.Fatalf("sync failed to recover broken link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bpMount, "manifest.json")); err != nil {
		t.Fatalf("recovered link not live: %v", err)
	}
	// Break link again and verify async removes it cleanly
	if err := os.RemoveAll(filepath.Join(root, "build", "addon-safe", "behavior_packs")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLI(t, "async"); err != nil {
		t.Fatalf("async failed on broken link: %v", err)
	}
	if _, err := os.Lstat(bpMount); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("broken link still exists after async: %v", err)
	}

	// 4. Nonexistent addon & path traversal fail
	if _, _, err := runCLI(t, "sync", "does-not-exist"); err == nil {
		t.Error("expected error for nonexistent addon")
	}
	if _, _, err := runCLI(t, "sync", "../escape"); err == nil {
		t.Error("expected error for ../escape traversal")
	}

	// 5. Invalid dist flags preserve existing dist/keep-me.txt
	keepPath := filepath.Join(root, "dist", "keep-me.txt")
	writeTestFile(t, keepPath, []byte("preserved"))
	for _, badArgs := range [][]string{
		{"dist", "--type="},
		{"dist", "--type", "bogus"},
		{"dist", "--set-version", "1.0.0-../../evil"},
		{"dist", "--only", "invalid"},
		{"dist", "-t", "world"}, // world/ does not exist
	} {
		if _, _, err := runCLI(t, badArgs...); err == nil {
			t.Errorf("expected error for %v", badArgs)
		}
		if b, err := os.ReadFile(keepPath); err != nil || string(b) != "preserved" {
			t.Fatalf("dist/keep-me.txt wiped by failed %v: err=%v content=%q", badArgs, err, string(b))
		}
	}

	// 6. Missing declared script entry fails build cleanly
	badRoot := t.TempDir()
	writeConfigJSON(t, badRoot, mojang, false)
	t.Chdir(badRoot)
	writeTestFile(t, filepath.Join(badRoot, "src", "missing-script", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("MissingScript", "62222222-2222-4222-8222-222222222211", "62222222-2222-4222-8222-222222222212", "62222222-2222-4222-8222-222222222213", "scripts/missing.js", ""),
	))
	if _, _, err := runCLI(t, "build"); err == nil {
		t.Fatal("expected build to fail when declared script entry is missing")
	}
}

func TestE2E_WatchRebuildAndCleanContextCancel(t *testing.T) {
	root := t.TempDir()
	mojang := filepath.Join(t.TempDir(), "com.mojang")
	if err := os.MkdirAll(mojang, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfigJSON(t, root, mojang, false)
	t.Chdir(root)

	writeTestFile(t, filepath.Join(root, "src", "watch-addon", "behavior_packs", "manifest.json"), []byte(
		makeBPManifest("Watch", "71111111-1111-4111-8111-111111111111", "71111111-1111-4111-8111-111111111112", "71111111-1111-4111-8111-111111111113", "scripts/main.js", ""),
	))
	depPath := filepath.Join(root, "src", "watch-addon", "behavior_packs", "scripts", "dep.ts")
	writeTestFile(t, depPath, []byte(`export const MSG = "INITIAL_WATCH_MARKER";`))
	writeTestFile(t, filepath.Join(root, "src", "watch-addon", "behavior_packs", "scripts", "main.ts"), []byte(`import { MSG } from "./dep"; console.log(MSG);`))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		var outBuf, errBuf bytes.Buffer
		cmd := NewRootCmd()
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{"watch", "-d"})
		errCh <- cmd.ExecuteContext(ctx)
	}()

	builtBPDir := filepath.Join(root, "build", "watch-addon", "behavior_packs")
	builtMainJS := filepath.Join(builtBPDir, "scripts", "main.js")
	bpLink := filepath.Join(mojang, "development_behavior_packs", "akhsync-watch-addon")

	waitUntil := func(timeout time.Duration, desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			select {
			case err := <-errCh:
				t.Fatalf("watch exited early while waiting for %s: %v", desc, err)
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	// Wait for initial build + sync link.
	waitUntil(10*time.Second, "initial watch build and sync", func() bool {
		b, err := os.ReadFile(filepath.Join(bpLink, "scripts", "main.js"))
		return err == nil && strings.Contains(string(b), "INITIAL_WATCH_MARKER")
	})

	beforeInfo, err := os.Stat(builtBPDir)
	if err != nil {
		t.Fatalf("stat builtBPDir: %v", err)
	}

	// Give fsnotify a brief moment after initial link before editing.
	time.Sleep(150 * time.Millisecond)

	// Edit TS dependency file.
	writeTestFile(t, depPath, []byte(`export const MSG = "UPDATED_WATCH_MARKER";`))

	// Wait for rebuilt main.js with updated marker.
	waitUntil(10*time.Second, "rebuilt main.js after edit", func() bool {
		b, err := os.ReadFile(builtMainJS)
		return err == nil && strings.Contains(string(b), "UPDATED_WATCH_MARKER")
	})

	afterInfo, err := os.Stat(builtBPDir)
	if err != nil {
		t.Fatalf("stat builtBPDir after rebuild: %v", err)
	}
	if !os.SameFile(beforeInfo, afterInfo) {
		t.Error("build/watch-addon/behavior_packs directory identity changed during watch rebuild")
	}

	// Cancel context and assert clean nil return.
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("watch returned error on cancel: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for watch to exit after context cancel")
	}
}

func TestE2E_InitBuildAndDistNonInteractive(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)

	// 1. Run `akhsync init -y my-first-addon --no-git`
	if _, _, err := runCLI(t, "init", "-y", "my-first-addon", "--no-git"); err != nil {
		t.Fatalf("akhsync init -y failed: %v", err)
	}

	projDir := filepath.Join(workspace, "my-first-addon")
	if _, err := os.Stat(filepath.Join(projDir, "akhsync.config.json")); err != nil {
		t.Fatalf("akhsync.config.json missing after init: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "tsconfig.json")); err != nil {
		t.Fatalf("tsconfig.json missing after TS init: %v", err)
	}

	// 2. Chdir into generated project and run `akhsync build` then `akhsync dist -t addon`.
	t.Chdir(projDir)

	if _, _, err := runCLI(t, "build"); err != nil {
		t.Fatalf("akhsync build failed on freshly initialized project: %v", err)
	}
	builtJS := filepath.Join(projDir, "build", "my-first-addon", "behavior_packs", "scripts", "main.js")
	if _, err := os.Stat(builtJS); err != nil {
		t.Fatalf("expected compiled main.js at %q: %v", builtJS, err)
	}

	if _, _, err := runCLI(t, "dist", "-t", "addon"); err != nil {
		t.Fatalf("akhsync dist -t addon failed on freshly initialized project: %v", err)
	}
	mcaddonPath := filepath.Join(projDir, "dist", "my-first-addon-1.0.0.mcaddon")
	entries := readZipMap(t, mcaddonPath)
	if _, ok := entries["behavior_packs/manifest.json"]; !ok {
		t.Errorf("missing behavior_packs/manifest.json in .mcaddon: %v", entries)
	}
	if _, ok := entries["behavior_packs/scripts/main.js"]; !ok {
		t.Errorf("missing behavior_packs/scripts/main.js in .mcaddon: %v", entries)
	}
	if _, ok := entries["resource_packs/manifest.json"]; !ok {
		t.Errorf("missing resource_packs/manifest.json in .mcaddon: %v", entries)
	}
}

func TestE2E_InitInteractiveMode(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)

	origInteractive := isInteractiveInput
	isInteractiveInput = func(io.Reader) bool { return true }
	t.Cleanup(func() { isInteractiveInput = origInteractive })

	var outBuf, errBuf bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetIn(strings.NewReader("Cool Addon\nMy desc\njs\nbehavior\nn\n"))
	cmd.SetArgs([]string{"init", "interactive-proj"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("interactive init failed: %v (stderr=%s)", err, errBuf.String())
	}

	projDir := filepath.Join(workspace, "interactive-proj")
	// Must generate JS + BP-only + no git + no tsconfig.json.
	if _, err := os.Stat(filepath.Join(projDir, "tsconfig.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no tsconfig.json for js choice, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no .git for 'n' choice, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, "src", "Cool-Addon", "resource_packs")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no resource_packs for 'behavior' choice, stat err=%v", err)
	}
	mainJS := filepath.Join(projDir, "src", "Cool-Addon", "behavior_packs", "scripts", "main.js")
	if _, err := os.Stat(mainJS); err != nil {
		t.Fatalf("expected JS starter script at %q: %v", mainJS, err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(projDir, "src", "Cool-Addon", "behavior_packs", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.Contains(string(manifestBytes), `"Cool Addon"`) || !strings.Contains(string(manifestBytes), `"My desc"`) {
		t.Errorf("manifest missing prompted name/description:\n%s", string(manifestBytes))
	}

	// Verify conflicting --git and --no-git is rejected.
	if _, _, err := runCLI(t, "init", "-y", "bad-git-flags", "--git", "--no-git"); err == nil {
		t.Error("expected error when both --git and --no-git are passed")
	}
}
