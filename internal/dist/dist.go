package dist

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// VersionPattern validates strict SemVer (x.y.z or x.y.z-prerelease) without
// path separators or unsafe filename characters.
var VersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

type Options struct {
	Addons       []string // Empty means all discovered addons
	SetVersion   string   // Optional SemVer; empty resolves per-addon / package.json / "1.0.0"
	Type         []string // Non-empty subset of {"addon", "world"}
	SetWorldName string   // Template supporting {name} and {version}; empty defaults to "{name} {version}"
	Only         string   // "behavior" / "resource" / "all" ("" defaults to "all")
}

// ValidateVersion checks that v is a valid SemVer string safe for filenames.
func ValidateVersion(v string) error {
	if !VersionPattern.MatchString(v) {
		return fmt.Errorf("invalid --set-version %q: expected x.y.z or x.y.z-prerelease (alphanumeric, '.', '-')", v)
	}
	return nil
}

func validateTypes(types []string) (wantAddon bool, wantWorld bool, err error) {
	if len(types) == 0 {
		return false, false, errors.New("invalid --type: must specify at least one of world, addon")
	}
	for _, t := range types {
		switch t {
		case "addon":
			wantAddon = true
		case "world":
			wantWorld = true
		default:
			return false, false, fmt.Errorf("invalid value %q for --type: must be one of world, addon", t)
		}
	}
	return wantAddon, wantWorld, nil
}

func validateOnly(only string) (includeBP bool, includeRP bool, normalized string, err error) {
	if only == "" {
		only = "all"
	}
	switch only {
	case "all":
		return true, true, "all", nil
	case "behavior":
		return true, false, "behavior", nil
	case "resource":
		return false, true, "resource", nil
	default:
		return false, false, "", fmt.Errorf("invalid value %q for --only: must be one of behavior, resource, all", only)
	}
}

func dirExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to stat %q: %w", path, err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("path %q exists and is not a directory", path)
	}
	return true, nil
}

func ensureSubpath(parentDir, childPath string) error {
	absParent, err := filepath.Abs(parentDir)
	if err != nil {
		return fmt.Errorf("failed to resolve %q: %w", parentDir, err)
	}
	absChild, err := filepath.Abs(childPath)
	if err != nil {
		return fmt.Errorf("failed to resolve %q: %w", childPath, err)
	}
	rel, err := filepath.Rel(absParent, absChild)
	if err != nil {
		return fmt.Errorf("path %q escapes %q: %w", childPath, parentDir, err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("path %q escapes directory %q", childPath, parentDir)
	}
	return nil
}

func sanitizeFileName(raw, fallback string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Trim(strings.TrimSpace(b.String()), ".- ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return fallback
	}
	return cleaned
}

type packageJSONMeta struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func readPackageJSON(rootDir string) packageJSONMeta {
	if strings.TrimSpace(rootDir) == "" {
		return packageJSONMeta{}
	}
	raw, err := os.ReadFile(filepath.Join(rootDir, "package.json"))
	if err != nil {
		return packageJSONMeta{}
	}
	var meta packageJSONMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return packageJSONMeta{}
	}
	meta.Name = strings.TrimSpace(meta.Name)
	meta.Version = strings.TrimSpace(meta.Version)
	return meta
}

func resolveAddonVersion(a addon.Addon, pkgMeta packageJSONMeta, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := strings.TrimSpace(a.Version.String()); v != "" && VersionPattern.MatchString(v) {
		return v
	}
	if pkgMeta.Version != "" && VersionPattern.MatchString(pkgMeta.Version) {
		return pkgMeta.Version
	}
	return "1.0.0"
}

func resolveWorldVersion(addons []addon.Addon, pkgMeta packageJSONMeta, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if pkgMeta.Version != "" && VersionPattern.MatchString(pkgMeta.Version) {
		return pkgMeta.Version
	}
	if len(addons) == 1 {
		if v := strings.TrimSpace(addons[0].Version.String()); v != "" && VersionPattern.MatchString(v) {
			return v
		}
	}
	return "1.0.0"
}

func validateWorldDir(worldDir string) error {
	if strings.TrimSpace(worldDir) == "" {
		return errors.New("world directory is not configured")
	}
	ok, err := dirExists(worldDir)
	if err != nil {
		return fmt.Errorf("invalid world directory %q: %w", worldDir, err)
	}
	if !ok {
		return fmt.Errorf("world directory %q does not exist", worldDir)
	}

	levelDatPath := filepath.Join(worldDir, "level.dat")
	levelInfo, err := os.Stat(levelDatPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("world directory %q is missing required file level.dat", worldDir)
		}
		return fmt.Errorf("failed to access %q: %w", levelDatPath, err)
	}
	if levelInfo.IsDir() {
		return fmt.Errorf("world path %q is a directory, expected level.dat file", levelDatPath)
	}
	rawDat, err := os.ReadFile(levelDatPath)
	if err != nil {
		return fmt.Errorf("failed to read %q: %w", levelDatPath, err)
	}
	if _, err := scanLevelDat(rawDat); err != nil {
		return fmt.Errorf("invalid world level.dat %q: %w", levelDatPath, err)
	}

	dbPath := filepath.Join(worldDir, "db")
	dbOK, err := dirExists(dbPath)
	if err != nil {
		return fmt.Errorf("invalid world db directory %q: %w", dbPath, err)
	}
	if !dbOK {
		return fmt.Errorf("world directory %q is missing required directory db", worldDir)
	}

	for _, sub := range []string{"behavior_packs", "resource_packs"} {
		subPath := filepath.Join(worldDir, sub)
		if _, err := dirExists(subPath); err != nil {
			return fmt.Errorf("invalid world %s path %q: %w", sub, subPath, err)
		}
	}

	return nil
}

func copyFileNoSymlink(src, dst string, mode fs.FileMode) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open %q: %w", src, err)
	}
	defer srcFile.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("failed to create directory for %q: %w", dst, err)
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return fmt.Errorf("failed to create %q: %w", dst, err)
	}

	_, copyErr := io.Copy(dstFile, srcFile)
	closeErr := dstFile.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("failed to copy %q to %q: %w", src, dst, err)
	}
	return nil
}

func copyDirStrict(srcRoot, dstRoot string) error {
	absSrc, err := filepath.Abs(srcRoot)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return fmt.Errorf("failed to create %q: %w", dstRoot, err)
	}

	return filepath.WalkDir(absSrc, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed when staging dist files: %q", path)
		}

		rel, err := filepath.Rel(absSrc, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		if !fs.ValidPath(slashRel) {
			return fmt.Errorf("invalid relative path %q in %q", slashRel, absSrc)
		}

		dstPath := filepath.Join(dstRoot, rel)
		if err := ensureSubpath(dstRoot, dstPath); err != nil {
			return err
		}

		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported non-regular file in dist source: %q", path)
		}
		return copyFileNoSymlink(path, dstPath, info.Mode())
	})
}

func archiveDir(zipWriter *zip.Writer, sourceDir, relBaseDir string) error {
	absSource, err := filepath.Abs(sourceDir)
	if err != nil {
		return err
	}
	absBase, err := filepath.Abs(relBaseDir)
	if err != nil {
		return err
	}

	return filepath.WalkDir(absSource, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed in dist archive: %q", path)
		}

		if d.IsDir() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported non-regular file in dist archive: %q", path)
		}

		relPath, err := filepath.Rel(absBase, path)
		if err != nil {
			return err
		}
		zipPath := filepath.ToSlash(relPath)
		if !fs.ValidPath(zipPath) || strings.HasPrefix(zipPath, "../") || zipPath == ".." {
			return fmt.Errorf("invalid zip entry path %q", zipPath)
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = zipPath
		header.Method = zip.Deflate

		w, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, f)
		closeErr := f.Close()
		return errors.Join(copyErr, closeErr)
	})
}

func writeZipAtomic(stageRoot, destPath string, writeFn func(zw *zip.Writer) error) (retErr error) {
	tmpFile, err := os.CreateTemp(stageRoot, ".archive-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp archive: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		if retErr != nil {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	writeErr := writeFn(zw)
	zipCloseErr := zw.Close()
	fileCloseErr := tmpFile.Close()

	if err := errors.Join(writeErr, zipCloseErr, fileCloseErr); err != nil {
		return fmt.Errorf("failed to write archive %q: %w", filepath.Base(destPath), err)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("failed to create archive directory: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("failed to finalize archive %q: %w", destPath, err)
	}
	return nil
}

func moveFileSafe(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Fallback for cross-device moves (e.g. tmpfs staging -> disk dist/).
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	tmpDst, err := os.CreateTemp(filepath.Dir(dst), ".dist-commit-*.tmp")
	if err != nil {
		return err
	}
	tmpDstPath := tmpDst.Name()
	if err := tmpDst.Close(); err != nil {
		_ = os.Remove(tmpDstPath)
		return err
	}
	if err := copyFileNoSymlink(src, tmpDstPath, info.Mode()); err != nil {
		_ = os.Remove(tmpDstPath)
		return err
	}
	if err := os.Rename(tmpDstPath, dst); err != nil {
		_ = os.Remove(tmpDstPath)
		return err
	}
	_ = os.Remove(src)
	return nil
}

func commitStageOutputs(stageOut, absDistDir string) error {
	entries, err := os.ReadDir(stageOut)
	if err != nil {
		return fmt.Errorf("failed to read staged outputs: %w", err)
	}

	if err := os.RemoveAll(absDistDir); err != nil {
		return fmt.Errorf("failed to remove old dist %q: %w", absDistDir, err)
	}
	if err := os.MkdirAll(absDistDir, 0o755); err != nil {
		return fmt.Errorf("failed to create dist directory %q: %w", absDistDir, err)
	}

	for _, entry := range entries {
		src := filepath.Join(stageOut, entry.Name())
		dst := filepath.Join(absDistDir, entry.Name())
		if err := ensureSubpath(absDistDir, dst); err != nil {
			return err
		}
		if err := moveFileSafe(src, dst); err != nil {
			return fmt.Errorf("failed to commit dist output %q: %w", entry.Name(), err)
		}
	}
	return nil
}

func Run(cfg config.Config, opts Options) error {
	wantAddon, wantWorld, err := validateTypes(opts.Type)
	if err != nil {
		return err
	}

	includeBP, includeRP, only, err := validateOnly(opts.Only)
	if err != nil {
		return err
	}

	if opts.SetVersion != "" {
		if err := ValidateVersion(opts.SetVersion); err != nil {
			return err
		}
	}

	if strings.TrimSpace(cfg.DistDir) == "" {
		return errors.New("dist directory is not configured")
	}
	absDistDir, err := filepath.Abs(cfg.DistDir)
	if err != nil {
		return fmt.Errorf("failed to resolve dist directory %q: %w", cfg.DistDir, err)
	}

	addons, err := build.ResolveAddons(cfg, opts.Addons)
	if err != nil {
		return err
	}
	if len(addons) == 0 {
		return addon.ErrNoAddonsFound
	}

	// Verify requested addons / project have at least one pack matching --only before building or touching dist/.
	totalMatchingPacks := 0
	for _, a := range addons {
		matched := 0
		if includeBP {
			matched += len(a.Behavior)
		}
		if includeRP {
			matched += len(a.Resource)
		}
		if matched == 0 && len(opts.Addons) > 0 {
			return fmt.Errorf("addon %q has no packs matching --only=%s", a.ID, only)
		}
		totalMatchingPacks += matched
	}
	if totalMatchingPacks == 0 {
		return fmt.Errorf("no packs found matching --only=%s", only)
	}

	if wantWorld {
		if err := validateWorldDir(cfg.WorldDir); err != nil {
			return err
		}
	}

	// Build selected addons in production mode before archiving.
	addonIDs := make([]string, len(addons))
	for i, a := range addons {
		addonIDs[i] = a.ID
	}
	if err := build.Run(cfg, build.Options{
		Addons:      addonIDs,
		Development: false,
		Only:        only,
	}); err != nil {
		return fmt.Errorf("failed to build before dist: %w", err)
	}

	pkgMeta := readPackageJSON(cfg.RootDir)

	stageParent := filepath.Dir(absDistDir)
	if err := os.MkdirAll(stageParent, 0o755); err != nil {
		return fmt.Errorf("failed to prepare dist parent directory %q: %w", stageParent, err)
	}
	stageRoot, err := os.MkdirTemp(stageParent, ".akhsync-dist-stage-*")
	if err != nil {
		return fmt.Errorf("failed to create dist staging directory: %w", err)
	}
	defer os.RemoveAll(stageRoot)

	stageOut := filepath.Join(stageRoot, "out")
	if err := os.MkdirAll(stageOut, 0o755); err != nil {
		return fmt.Errorf("failed to create dist staging output directory: %w", err)
	}

	if wantAddon {
		for _, a := range addons {
			var packDirs []string
			if includeBP {
				for i := range a.Behavior {
					packDirs = append(packDirs, build.PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeBehavior, i))
				}
			}
			if includeRP {
				for i := range a.Resource {
					packDirs = append(packDirs, build.PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeResource, i))
				}
			}
			if len(packDirs) == 0 {
				continue
			}

			ver := resolveAddonVersion(a, pkgMeta, opts.SetVersion)
			archiveName := fmt.Sprintf("%s-%s.mcaddon", sanitizeFileName(a.ID, "addon"), ver)
			stageArchivePath := filepath.Join(stageOut, archiveName)
			if err := ensureSubpath(stageOut, stageArchivePath); err != nil {
				return err
			}
			if err := ensureSubpath(absDistDir, filepath.Join(absDistDir, archiveName)); err != nil {
				return err
			}

			addonBuildRoot := filepath.Join(cfg.BuildDir, a.ID)
			if err := writeZipAtomic(stageRoot, stageArchivePath, func(zw *zip.Writer) error {
				for _, packDir := range packDirs {
					exists, err := dirExists(packDir)
					if err != nil {
						return err
					}
					if !exists {
						return fmt.Errorf("built pack directory %q not found", packDir)
					}
					if err := archiveDir(zw, packDir, addonBuildRoot); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}

	if wantWorld {
		worldVer := resolveWorldVersion(addons, pkgMeta, opts.SetVersion)
		stagedWorld := filepath.Join(stageRoot, "world")

		if err := copyDirStrict(cfg.WorldDir, stagedWorld); err != nil {
			return fmt.Errorf("failed to stage world directory: %w", err)
		}

		// Compute and apply display LevelName inside staged world only.
		rootBaseName := filepath.Base(cfg.RootDir)
		if rootBaseName == "" || rootBaseName == "." || rootBaseName == string(filepath.Separator) {
			rootBaseName = "world"
		}
		worldNameTemplate := opts.SetWorldName
		if strings.TrimSpace(worldNameTemplate) == "" {
			worldNameTemplate = "{name} {version}"
		}
		worldDisplayName := strings.ReplaceAll(worldNameTemplate, "{name}", rootBaseName)
		worldDisplayName = strings.ReplaceAll(worldDisplayName, "{version}", worldVer)

		if err := rewriteLevelDatFile(filepath.Join(stagedWorld, "level.dat"), worldDisplayName); err != nil {
			return err
		}

		// Also update levelname.txt if present in the staged world.
		levelNameTxtPath := filepath.Join(stagedWorld, "levelname.txt")
		if info, err := os.Stat(levelNameTxtPath); err == nil && !info.IsDir() {
			if err := os.WriteFile(levelNameTxtPath, []byte(worldDisplayName), info.Mode().Perm()); err != nil {
				return fmt.Errorf("failed to update staged levelname.txt: %w", err)
			}
		}

		// Inject built packs into staged world's behavior_packs / resource_packs.
		worldBPDir := filepath.Join(stagedWorld, "behavior_packs")
		worldRPDir := filepath.Join(stagedWorld, "resource_packs")
		if err := os.MkdirAll(worldBPDir, 0o755); err != nil {
			return fmt.Errorf("failed to create staged world behavior_packs: %w", err)
		}
		if err := os.MkdirAll(worldRPDir, 0o755); err != nil {
			return fmt.Errorf("failed to create staged world resource_packs: %w", err)
		}

		for _, a := range addons {
			ver := resolveAddonVersion(a, pkgMeta, opts.SetVersion)
			safeAddon := sanitizeFileName(a.ID, "addon")
			if includeBP {
				for i := range a.Behavior {
					srcPack := build.PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeBehavior, i)
					exists, err := dirExists(srcPack)
					if err != nil {
						return err
					}
					if !exists {
						return fmt.Errorf("built behavior pack %q not found", srcPack)
					}
					destName := fmt.Sprintf("%s-%s", safeAddon, ver)
					if i > 0 {
						destName = fmt.Sprintf("%s-%s-%d", safeAddon, ver, i+1)
					}
					dstPack := filepath.Join(worldBPDir, destName)
					if err := ensureSubpath(worldBPDir, dstPack); err != nil {
						return err
					}
					if err := copyDirStrict(srcPack, dstPack); err != nil {
						return fmt.Errorf("failed to inject behavior pack into world: %w", err)
					}
				}
			}
			if includeRP {
				for i := range a.Resource {
					srcPack := build.PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeResource, i)
					exists, err := dirExists(srcPack)
					if err != nil {
						return err
					}
					if !exists {
						return fmt.Errorf("built resource pack %q not found", srcPack)
					}
					destName := fmt.Sprintf("%s-%s", safeAddon, ver)
					if i > 0 {
						destName = fmt.Sprintf("%s-%s-%d", safeAddon, ver, i+1)
					}
					dstPack := filepath.Join(worldRPDir, destName)
					if err := ensureSubpath(worldRPDir, dstPack); err != nil {
						return err
					}
					if err := copyDirStrict(srcPack, dstPack); err != nil {
						return fmt.Errorf("failed to inject resource pack into world: %w", err)
					}
				}
			}
		}

		worldArchiveBase := pkgMeta.Name
		if worldArchiveBase == "" {
			worldArchiveBase = rootBaseName
		}
		archiveName := fmt.Sprintf("%s-world-%s.mcworld", sanitizeFileName(worldArchiveBase, "world"), worldVer)
		stageArchivePath := filepath.Join(stageOut, archiveName)
		if err := ensureSubpath(stageOut, stageArchivePath); err != nil {
			return err
		}
		if err := ensureSubpath(absDistDir, filepath.Join(absDistDir, archiveName)); err != nil {
			return err
		}

		if err := writeZipAtomic(stageRoot, stageArchivePath, func(zw *zip.Writer) error {
			return archiveDir(zw, stagedWorld, stagedWorld)
		}); err != nil {
			return err
		}
	}

	return commitStageOutputs(stageOut, absDistDir)
}
