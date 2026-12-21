package dist

import (
	"akh_file_sync/internal/config"
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeScriptBPManifest(name, versionJSON, headerUUID, dataUUID, scriptUUID, depUUID string) string {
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
    "version": %s,
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    { "type": "data", "uuid": %q, "version": [1, 0, 0] },
    { "type": "script", "language": "javascript", "uuid": %q, "version": [1, 0, 0], "entry": "scripts/main.js" }
  ]%s
}`, name, headerUUID, versionJSON, dataUUID, scriptUUID, deps)
}

func makeRPManifest(name, versionJSON, headerUUID, modUUID string) string {
	return fmt.Sprintf(`{
  "format_version": 2,
  "header": {
    "name": %q,
    "description": "rp",
    "uuid": %q,
    "version": %s,
    "min_engine_version": [1, 20, 0]
  },
  "modules": [
    { "type": "resources", "uuid": %q, "version": [1, 0, 0] }
  ]
}`, name, headerUUID, versionJSON, modUUID)
}

// buildTestLevelDat constructs a valid Bedrock little-endian level.dat containing
// all NBT tag types 0..12 so tests verify lossless parsing and header rewriting.
func buildTestLevelDat(storageVersion uint32, levelName *string) []byte {
	var payload bytes.Buffer
	writeStr := func(s string) {
		_ = binary.Write(&payload, binary.LittleEndian, uint16(len(s)))
		payload.WriteString(s)
	}
	writeTagHeader := func(tagType byte, name string) {
		payload.WriteByte(tagType)
		writeStr(name)
	}

	// Root TAG_Compound with empty name.
	writeTagHeader(nbtTagCompound, "")

	// TAG_Byte (1)
	writeTagHeader(nbtTagByte, "ForceGameType")
	payload.WriteByte(1)

	// TAG_Short (2)
	writeTagHeader(nbtTagShort, "ShortVal")
	_ = binary.Write(&payload, binary.LittleEndian, int16(-42))

	// TAG_Int (3)
	writeTagHeader(nbtTagInt, "GameType")
	_ = binary.Write(&payload, binary.LittleEndian, int32(1))

	// TAG_Long (4)
	writeTagHeader(nbtTagLong, "LastPlayed")
	_ = binary.Write(&payload, binary.LittleEndian, int64(1700000000))

	// TAG_Float (5)
	writeTagHeader(nbtTagFloat, "RainLevel")
	_ = binary.Write(&payload, binary.LittleEndian, math.Float32bits(0.5))

	// TAG_Double (6)
	writeTagHeader(nbtTagDouble, "DoubleVal")
	_ = binary.Write(&payload, binary.LittleEndian, math.Float64bits(3.14159))

	// TAG_Byte_Array (7)
	writeTagHeader(nbtTagByteArray, "ByteArr")
	_ = binary.Write(&payload, binary.LittleEndian, int32(3))
	payload.Write([]byte{0x01, 0x02, 0x03})

	// TAG_String (8): LevelName (optional for missing-tag test)
	if levelName != nil {
		writeTagHeader(nbtTagString, "LevelName")
		writeStr(*levelName)
	}

	// TAG_List (9) of strings
	writeTagHeader(nbtTagList, "StrList")
	payload.WriteByte(nbtTagString)
	_ = binary.Write(&payload, binary.LittleEndian, int32(2))
	writeStr("one")
	writeStr("two")

	// Empty TAG_List (9) with TAG_End element type
	writeTagHeader(nbtTagList, "EmptyList")
	payload.WriteByte(nbtTagEnd)
	_ = binary.Write(&payload, binary.LittleEndian, int32(0))

	// Nested TAG_Compound (10)
	writeTagHeader(nbtTagCompound, "abilities")
	writeTagHeader(nbtTagByte, "mayfly")
	payload.WriteByte(1)
	payload.WriteByte(nbtTagEnd)

	// TAG_Int_Array (11)
	writeTagHeader(nbtTagIntArray, "IntArr")
	_ = binary.Write(&payload, binary.LittleEndian, int32(2))
	_ = binary.Write(&payload, binary.LittleEndian, int32(100))
	_ = binary.Write(&payload, binary.LittleEndian, int32(200))

	// TAG_Long_Array (12)
	writeTagHeader(nbtTagLongArray, "LongArr")
	_ = binary.Write(&payload, binary.LittleEndian, int32(1))
	_ = binary.Write(&payload, binary.LittleEndian, int64(999999999999))

	// End of root compound
	payload.WriteByte(nbtTagEnd)

	out := make([]byte, 8+payload.Len())
	binary.LittleEndian.PutUint32(out[0:4], storageVersion)
	binary.LittleEndian.PutUint32(out[4:8], uint32(payload.Len()))
	copy(out[8:], payload.Bytes())
	return out
}

func readZipEntries(t *testing.T, zipPath string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip %q: %v", zipPath, err)
	}
	defer r.Close()

	entries := make(map[string][]byte, len(r.File))
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %q: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %q: %v", f.Name, err)
		}
		entries[f.Name] = b
	}
	return entries
}

func newTestProject(t *testing.T) config.Config {
	t.Helper()
	root := filepath.Join(t.TempDir(), "sample-project")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return config.Config{
		RootDir:      root,
		SrcDir:       filepath.Join(root, "src"),
		BuildDir:     filepath.Join(root, "build"),
		DistDir:      filepath.Join(root, "dist"),
		WorldDir:     filepath.Join(root, "world"),
		WorldDirName: "world",
	}
}

func TestRun_McAddonLayoutAndAutoProductionBuild(t *testing.T) {
	cfg := newTestProject(t)

	// Custom directory layout WITHOUT src/ (Decision #3) and WITHOUT pre-existing build/ (BUG-12).
	rpUUID := "11111111-1111-4111-8111-111111111121"
	writeFile(t, filepath.Join(cfg.RootDir, "my-addon", "bp", "manifest.json"), []byte(
		makeScriptBPManifest("My Addon", "[2, 3, 4]", "11111111-1111-4111-8111-111111111111", "11111111-1111-4111-8111-111111111112", "11111111-1111-4111-8111-111111111113", rpUUID),
	))
	writeFile(t, filepath.Join(cfg.RootDir, "my-addon", "bp", "scripts", "main.ts"), []byte(`export const answer: number = 42; console.log(answer);`))
	writeFile(t, filepath.Join(cfg.RootDir, "my-addon", "rp", "manifest.json"), []byte(
		makeRPManifest("My Addon RP", "[2, 3, 4]", rpUUID, "11111111-1111-4111-8111-111111111122"),
	))
	writeFile(t, filepath.Join(cfg.RootDir, "my-addon", "rp", "textures", "icon.txt"), []byte("png"))

	err := Run(cfg, Options{
		Type: []string{"addon"},
		Only: "all",
	})
	if err != nil {
		t.Fatalf("dist.Run failed: %v", err)
	}

	// Version resolved from addon.Version ([2,3,4] -> "2.3.4"), per-addon .mcaddon emitted!
	mcaddonPath := filepath.Join(cfg.DistDir, "my-addon-2.3.4.mcaddon")
	entries := readZipEntries(t, mcaddonPath)

	// Pack directories MUST be at archive root, NOT nested under "my-addon/behavior_packs/..."!
	for _, want := range []string{
		"behavior_packs/manifest.json",
		"behavior_packs/scripts/main.js",
		"resource_packs/manifest.json",
		"resource_packs/textures/icon.txt",
	} {
		if _, ok := entries[want]; !ok {
			t.Errorf("missing expected archive entry %q; got keys: %v", want, keysOf(entries))
		}
	}
	for name := range entries {
		if strings.HasPrefix(name, "my-addon/") {
			t.Errorf("archive entry %q must not be nested under addon ID", name)
		}
		if strings.HasSuffix(name, ".ts") {
			t.Errorf("raw TypeScript file %q should not be packaged in .mcaddon", name)
		}
	}
}

func TestRun_OnlyFilter(t *testing.T) {
	cfg := newTestProject(t)

	rpUUID := "22222222-2222-4222-8222-222222222221"
	writeFile(t, filepath.Join(cfg.SrcDir, "pack", "behavior_packs", "manifest.json"), []byte(
		makeScriptBPManifest("Pack", "[1, 0, 0]", "22222222-2222-4222-8222-222222222211", "22222222-2222-4222-8222-222222222212", "22222222-2222-4222-8222-222222222213", rpUUID),
	))
	writeFile(t, filepath.Join(cfg.SrcDir, "pack", "behavior_packs", "scripts", "main.ts"), []byte(`console.log("hi");`))
	writeFile(t, filepath.Join(cfg.SrcDir, "pack", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("Pack RP", "[1, 0, 0]", rpUUID, "22222222-2222-4222-8222-222222222222"),
	))

	// --only behavior
	if err := Run(cfg, Options{Type: []string{"addon"}, Only: "behavior", SetVersion: "1.1.0"}); err != nil {
		t.Fatalf("dist --only behavior failed: %v", err)
	}
	bpEntries := readZipEntries(t, filepath.Join(cfg.DistDir, "pack-1.1.0.mcaddon"))
	if _, ok := bpEntries["behavior_packs/manifest.json"]; !ok {
		t.Errorf("expected behavior_packs/manifest.json in --only behavior archive")
	}
	for k := range bpEntries {
		if strings.HasPrefix(k, "resource_packs/") {
			t.Errorf("unexpected resource pack entry %q in --only behavior archive", k)
		}
	}

	// --only resource
	if err := Run(cfg, Options{Type: []string{"addon"}, Only: "resource", SetVersion: "1.2.0"}); err != nil {
		t.Fatalf("dist --only resource failed: %v", err)
	}
	rpEntries := readZipEntries(t, filepath.Join(cfg.DistDir, "pack-1.2.0.mcaddon"))
	if _, ok := rpEntries["resource_packs/manifest.json"]; !ok {
		t.Errorf("expected resource_packs/manifest.json in --only resource archive")
	}
	for k := range rpEntries {
		if strings.HasPrefix(k, "behavior_packs/") {
			t.Errorf("unexpected behavior pack entry %q in --only resource archive", k)
		}
	}
}

func TestRun_VersionResolutionFallbackToPackageJSONAndOverride(t *testing.T) {
	cfg := newTestProject(t)

	// Addon manifest with non-SemVer string version -> falls back to package.json version.
	writeFile(t, filepath.Join(cfg.RootDir, "package.json"), []byte(`{"name": "@scope/cool-project", "version": "3.4.5-beta.2"}`))
	writeFile(t, filepath.Join(cfg.SrcDir, "vertest", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("VerTest", `"dev"`, "33333333-3333-4333-8333-333333333311", "33333333-3333-4333-8333-333333333312"),
	))

	if err := Run(cfg, Options{Type: []string{"addon"}, Only: "all"}); err != nil {
		t.Fatalf("dist with package.json fallback failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.DistDir, "vertest-3.4.5-beta.2.mcaddon")); err != nil {
		t.Fatalf("expected package.json fallback version archive: %v", err)
	}

	// Explicit --set-version overrides both manifest and package.json.
	if err := Run(cfg, Options{Type: []string{"addon"}, Only: "all", SetVersion: "9.8.7-rc.1"}); err != nil {
		t.Fatalf("dist with explicit SetVersion failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.DistDir, "vertest-9.8.7-rc.1.mcaddon")); err != nil {
		t.Fatalf("expected explicit version archive: %v", err)
	}
}

func TestRun_WorldMcWorldPackagingAndNBTRewrite(t *testing.T) {
	cfg := newTestProject(t)

	// Use a scoped npm package name to also verify filename sanitization.
	writeFile(t, filepath.Join(cfg.RootDir, "package.json"), []byte(`{"name": "@org/my-pack", "version": "2.0.0"}`))

	rpUUID := "44444444-4444-4444-8444-444444444421"
	writeFile(t, filepath.Join(cfg.SrcDir, "hero", "behavior_packs", "manifest.json"), []byte(
		makeScriptBPManifest("Hero", "[2, 0, 0]", "44444444-4444-4444-8444-444444444411", "44444444-4444-4444-8444-444444444412", "44444444-4444-4444-8444-444444444413", rpUUID),
	))
	writeFile(t, filepath.Join(cfg.SrcDir, "hero", "behavior_packs", "scripts", "main.ts"), []byte(`console.log("hero");`))
	writeFile(t, filepath.Join(cfg.SrcDir, "hero", "resource_packs", "manifest.json"), []byte(
		makeRPManifest("Hero RP", "[2, 0, 0]", rpUUID, "44444444-4444-4444-8444-444444444422"),
	))

	oldName := "Original World Name"
	origLevelDat := buildTestLevelDat(10, &oldName)
	writeFile(t, filepath.Join(cfg.WorldDir, "level.dat"), origLevelDat)
	writeFile(t, filepath.Join(cfg.WorldDir, "levelname.txt"), []byte(oldName))
	writeFile(t, filepath.Join(cfg.WorldDir, "db", "CURRENT"), []byte("MANIFEST-000001\n"))
	if err := os.MkdirAll(filepath.Join(cfg.WorldDir, "behavior_packs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.WorldDir, "resource_packs"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := Run(cfg, Options{
		Type:         []string{"addon", "world"},
		SetVersion:   "2.1.0",
		SetWorldName: "{name} v{version}",
		Only:         "all",
	})
	if err != nil {
		t.Fatalf("dist addon+world failed: %v", err)
	}

	// Verify .mcaddon exists.
	if _, err := os.Stat(filepath.Join(cfg.DistDir, "hero-2.1.0.mcaddon")); err != nil {
		t.Fatalf("missing .mcaddon: %v", err)
	}

	// Verify sanitized .mcworld exists inside cfg.DistDir.
	mcworldPath := filepath.Join(cfg.DistDir, "@org-my-pack-world-2.1.0.mcworld")
	entries := readZipEntries(t, mcworldPath)

	for _, want := range []string{
		"level.dat",
		"levelname.txt",
		"db/CURRENT",
		"behavior_packs/hero-2.1.0/manifest.json",
		"behavior_packs/hero-2.1.0/scripts/main.js",
		"resource_packs/hero-2.1.0/manifest.json",
	} {
		if _, ok := entries[want]; !ok {
			t.Errorf("missing expected .mcworld entry %q; got keys: %v", want, keysOf(entries))
		}
	}

	wantWorldName := "sample-project v2.1.0"
	if got := string(entries["levelname.txt"]); got != wantWorldName {
		t.Errorf("archived levelname.txt = %q, want %q", got, wantWorldName)
	}

	// Binary verification of rewritten level.dat 8-byte LE header & NBT LevelName.
	rewrittenDat := entries["level.dat"]
	if len(rewrittenDat) < 8 {
		t.Fatalf("rewritten level.dat too short: %d bytes", len(rewrittenDat))
	}
	gotStorageVer := binary.LittleEndian.Uint32(rewrittenDat[0:4])
	gotDeclaredLen := binary.LittleEndian.Uint32(rewrittenDat[4:8])
	if gotStorageVer != 10 {
		t.Errorf("level.dat storage version = %d, want 10", gotStorageVer)
	}
	if int(gotDeclaredLen) != len(rewrittenDat)-8 {
		t.Errorf("level.dat header payloadLen = %d, actual payload = %d", gotDeclaredLen, len(rewrittenDat)-8)
	}
	scan, err := scanLevelDat(rewrittenDat)
	if err != nil {
		t.Fatalf("rewritten level.dat failed NBT scan: %v", err)
	}
	if !scan.foundLevelName || scan.levelName != wantWorldName {
		t.Errorf("rewritten LevelName = %q (found=%v), want %q", scan.levelName, scan.foundLevelName, wantWorldName)
	}

	// Original cfg.WorldDir must be 100% untouched (and no level.dat_old created).
	gotOrigDat, err := os.ReadFile(filepath.Join(cfg.WorldDir, "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotOrigDat, origLevelDat) {
		t.Error("original cfg.WorldDir/level.dat was modified!")
	}
	gotOrigTxt, err := os.ReadFile(filepath.Join(cfg.WorldDir, "levelname.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotOrigTxt) != oldName {
		t.Errorf("original levelname.txt modified: %q", string(gotOrigTxt))
	}
	if _, err := os.Stat(filepath.Join(cfg.WorldDir, "level.dat_old")); !os.IsNotExist(err) {
		t.Errorf("unexpected level.dat_old created in original world dir")
	}
}

func TestRewriteLevelDat_InsertsMissingLevelNameAndRejectsCorruptData(t *testing.T) {
	// Missing LevelName tag -> inserted cleanly, storageVersion 9 preserved.
	raw := buildTestLevelDat(9, nil)
	updated, err := rewriteLevelDatBytes(raw, "Inserted Name")
	if err != nil {
		t.Fatalf("rewriteLevelDatBytes failed: %v", err)
	}
	if got := binary.LittleEndian.Uint32(updated[0:4]); got != 9 {
		t.Errorf("storageVersion = %d, want 9", got)
	}
	if got := int(binary.LittleEndian.Uint32(updated[4:8])); got != len(updated)-8 {
		t.Errorf("declaredLen = %d, want %d", got, len(updated)-8)
	}
	scan, err := scanLevelDat(updated)
	if err != nil {
		t.Fatalf("scan updated level.dat failed: %v", err)
	}
	if !scan.foundLevelName || scan.levelName != "Inserted Name" {
		t.Errorf("LevelName = %q (found=%v), want %q", scan.levelName, scan.foundLevelName, "Inserted Name")
	}

	// Corrupt/truncated inputs return errors without panicking.
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"short header", []byte{1, 2, 3}},
		{"zero payload len", []byte{10, 0, 0, 0, 0, 0, 0, 0}},
		{"truncated payload", []byte{10, 0, 0, 0, 50, 0, 0, 0, 10, 0, 0}},
		{"wrong root tag", []byte{10, 0, 0, 0, 3, 0, 0, 0, 1, 0, 0}},
		{"unknown inner tag", []byte{10, 0, 0, 0, 6, 0, 0, 0, 10, 0, 0, 99, 0, 0}},
	} {
		if _, err := rewriteLevelDatBytes(tc.data, "X"); err == nil {
			t.Errorf("expected error for corrupt level.dat case %q", tc.name)
		}
	}
}

func TestRun_SecurityAndValidationErrorsPreserveExistingDistDir(t *testing.T) {
	setup := func(t *testing.T) (config.Config, string) {
		t.Helper()
		cfg := newTestProject(t)
		writeFile(t, filepath.Join(cfg.SrcDir, "good", "resource_packs", "manifest.json"), []byte(
			makeRPManifest("Good", "[1, 0, 0]", "55555555-5555-4555-8555-555555555511", "55555555-5555-4555-8555-555555555512"),
		))
		keepFile := filepath.Join(cfg.DistDir, "keep.txt")
		writeFile(t, keepFile, []byte("existing dist output"))
		return cfg, keepFile
	}

	assertKept := func(t *testing.T, keepFile string) {
		t.Helper()
		b, err := os.ReadFile(keepFile)
		if err != nil || string(b) != "existing dist output" {
			t.Fatalf("existing dist/ was wiped or corrupted on error: err=%v content=%q", err, string(b))
		}
	}

	t.Run("malicious --set-version path traversal rejected", func(t *testing.T) {
		cfg, keepFile := setup(t)
		for _, badVer := range []string{
			"1.0.0-../../pwned",
			"1.0.0-foo/bar",
			`1.0.0-foo\bar`,
			"1.0.0-bad:char",
			"1.0.0-space here",
			"not-a-version",
		} {
			if err := Run(cfg, Options{Type: []string{"addon"}, SetVersion: badVer}); err == nil {
				t.Errorf("expected error for malicious SetVersion %q", badVer)
			}
		}
		assertKept(t, keepFile)
	})

	t.Run("path traversal in Addons rejected", func(t *testing.T) {
		cfg, keepFile := setup(t)
		for _, badAddon := range []string{"../secret", "..", ".", "a/b", `a\b`} {
			if err := Run(cfg, Options{Type: []string{"addon"}, Addons: []string{badAddon}}); err == nil {
				t.Errorf("expected error for Addons=%q", badAddon)
			}
		}
		assertKept(t, keepFile)
	})

	t.Run("empty and invalid Type rejected without wiping dist", func(t *testing.T) {
		cfg, keepFile := setup(t)
		if err := Run(cfg, Options{Type: nil}); err == nil {
			t.Error("expected error for empty Type")
		}
		if err := Run(cfg, Options{Type: []string{"invalid"}}); err == nil {
			t.Error("expected error for invalid Type")
		}
		assertKept(t, keepFile)
	})

	t.Run("unknown addon and invalid Only rejected without wiping dist", func(t *testing.T) {
		cfg, keepFile := setup(t)
		if err := Run(cfg, Options{Type: []string{"addon"}, Addons: []string{"missing"}}); err == nil {
			t.Error("expected error for unknown addon")
		}
		if err := Run(cfg, Options{Type: []string{"addon"}, Only: "bogus"}); err == nil {
			t.Error("expected error for invalid Only")
		}
		assertKept(t, keepFile)
	})

	t.Run("missing world dir or incomplete world rejected without wiping dist", func(t *testing.T) {
		cfg, keepFile := setup(t)
		if err := Run(cfg, Options{Type: []string{"world"}}); err == nil {
			t.Error("expected error when world dir is missing")
		}
		assertKept(t, keepFile)

		// World dir exists with level.dat but missing db/
		name := "Incomplete"
		writeFile(t, filepath.Join(cfg.WorldDir, "level.dat"), buildTestLevelDat(10, &name))
		if err := Run(cfg, Options{Type: []string{"world"}}); err == nil {
			t.Error("expected error when world dir is missing db/")
		}
		assertKept(t, keepFile)
	})

	t.Run("symlink inside world dir rejected without wiping dist", func(t *testing.T) {
		cfg, keepFile := setup(t)
		name := "SymlinkWorld"
		writeFile(t, filepath.Join(cfg.WorldDir, "level.dat"), buildTestLevelDat(10, &name))
		writeFile(t, filepath.Join(cfg.WorldDir, "db", "CURRENT"), []byte("ok"))
		outside := filepath.Join(t.TempDir(), "secret.txt")
		writeFile(t, outside, []byte("secret"))
		if err := os.Symlink(outside, filepath.Join(cfg.WorldDir, "leak.txt")); err != nil {
			t.Fatal(err)
		}

		err := Run(cfg, Options{Type: []string{"world"}})
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("expected symlink rejection error, got: %v", err)
		}
		assertKept(t, keepFile)
	})

	t.Run("symlink inside archiveDir rejected cleanly", func(t *testing.T) {
		dir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside.txt")
		writeFile(t, outside, []byte("secret"))
		if err := os.Symlink(outside, filepath.Join(dir, "badlink")); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		err := archiveDir(zw, dir, dir)
		_ = zw.Close()
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("expected symlink error from archiveDir, got: %v", err)
		}
	})

	t.Run("dirExists returns error on regular file without panicking", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "not-a-dir")
		writeFile(t, f, []byte("hi"))
		if _, err := dirExists(f); err == nil {
			t.Fatal("expected error when path is a regular file")
		}
	})
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
