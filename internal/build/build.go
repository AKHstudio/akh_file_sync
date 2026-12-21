package build

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/ui"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	esbuild "github.com/evanw/esbuild/pkg/api"
)

type Options struct {
	Addons      []string // Empty means all discovered addons
	Development bool
	Only        string // "behavior" / "resource" / "all" ("" defaults to "all")
}

var scriptExtCandidates = []string{
	".ts", ".mts", ".cts", ".js", ".mjs", ".cjs",
}

// PackOutDir returns the canonical build output directory for a pack belonging
// to addonID at the given zero-based index for its PackType.
func PackOutDir(buildDir, addonID string, packType addon.PackType, index int) string {
	var base string
	switch packType {
	case addon.PackTypeBehavior:
		base = "behavior_packs"
	case addon.PackTypeResource:
		base = "resource_packs"
	default:
		base = string(packType) + "_packs"
	}
	if index > 0 {
		base = fmt.Sprintf("%s_%d", base, index+1)
	}
	return filepath.Join(buildDir, addonID, base)
}

// ResolveAddons discovers addons under cfg.RootDir (falling back to cfg.SrcDir
// if RootDir is empty) and filters them according to requested addon IDs.
func ResolveAddons(cfg config.Config, requested []string) ([]addon.Addon, error) {
	searchRoot := strings.TrimSpace(cfg.RootDir)
	if searchRoot == "" {
		searchRoot = strings.TrimSpace(cfg.SrcDir)
	}
	if searchRoot == "" {
		return nil, fmt.Errorf("missing project root directory")
	}

	normalizedRequested, err := normalizeRequestedAddons(requested)
	if err != nil {
		return nil, err
	}

	var ignoreDirs []string
	if w := strings.TrimSpace(cfg.WorldDirName); w != "" {
		ignoreDirs = append(ignoreDirs, w)
	}
	if w := strings.TrimSpace(cfg.WorldDir); w != "" {
		ignoreDirs = append(ignoreDirs, w)
	}
	if b := strings.TrimSpace(cfg.BuildDir); b != "" {
		ignoreDirs = append(ignoreDirs, b)
	}
	if d := strings.TrimSpace(cfg.DistDir); d != "" {
		ignoreDirs = append(ignoreDirs, d)
	}
	if s := strings.TrimSpace(cfg.SyncTargetDir); s != "" {
		ignoreDirs = append(ignoreDirs, s)
	}

	discovered, err := addon.SearchAddonsWithOptions(searchRoot, addon.SearchOptions{
		IgnoreDirs: ignoreDirs,
	})
	if err != nil {
		return nil, err
	}

	if len(normalizedRequested) == 0 {
		return discovered, nil
	}

	byID := make(map[string]addon.Addon, len(discovered))
	for _, a := range discovered {
		byID[a.ID] = a
	}

	selected := make([]addon.Addon, 0, len(normalizedRequested))
	for _, id := range normalizedRequested {
		a, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("addon %q not found", id)
		}
		selected = append(selected, a)
	}
	return selected, nil
}

func normalizeRequestedAddons(requested []string) ([]string, error) {
	if len(requested) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(requested))
	out := make([]string, 0, len(requested))
	for _, raw := range requested {
		trimmed := strings.TrimRight(raw, "/\\")
		if trimmed == "" || trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, "/\\") {
			return nil, fmt.Errorf("invalid addon name: %q", raw)
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out, nil
}

func normalizeOnlyFilter(only string) (addon.PackFilter, error) {
	switch only {
	case "", string(addon.FilterAll):
		return addon.FilterAll, nil
	case string(addon.FilterBehavior):
		return addon.FilterBehavior, nil
	case string(addon.FilterResource):
		return addon.FilterResource, nil
	default:
		return "", fmt.Errorf("invalid value %q for --only: must be one of behavior, resource, all", only)
	}
}

func resolveTsconfigPath(rootDir string) (string, error) {
	rootDir = strings.TrimSpace(rootDir)
	if rootDir == "" {
		return "", nil
	}
	candidate := filepath.Join(rootDir, "tsconfig.json")
	info, err := os.Stat(candidate)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to stat tsconfig.json %q: %w", candidate, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("tsconfig path %q is a directory", candidate)
	}
	return candidate, nil
}

// preparePackOutDir ensures packOutDir exists as a directory and removes ONLY
// its children in-place so existing junctions/symlinks targeting packOutDir
// remain intact across rebuilds.
func preparePackOutDir(packOutDir string) error {
	fi, err := os.Lstat(packOutDir)
	if errors.Is(err, fs.ErrNotExist) {
		if mkErr := os.MkdirAll(packOutDir, 0o755); mkErr != nil {
			return fmt.Errorf("failed to create build directory %q: %w", packOutDir, mkErr)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to stat build directory %q: %w", packOutDir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("build output path %q exists and is not a directory", packOutDir)
	}

	entries, err := os.ReadDir(packOutDir)
	if err != nil {
		return fmt.Errorf("failed to read build directory %q: %w", packOutDir, err)
	}
	for _, entry := range entries {
		child := filepath.Join(packOutDir, entry.Name())
		if err := os.RemoveAll(child); err != nil {
			return fmt.Errorf("failed to remove old build entry %q: %w", child, err)
		}
	}
	return nil
}

func resolveScriptSourcePath(packPath, scriptEntry string) (string, error) {
	rawPath := filepath.Join(packPath, filepath.FromSlash(scriptEntry))
	if err := ensureWithinDir(packPath, rawPath); err != nil {
		return "", fmt.Errorf("invalid script entry %q: %w", scriptEntry, err)
	}

	ext := filepath.Ext(rawPath)
	var candidates []string
	if scriptFilePattern.MatchString(ext) {
		base := strings.TrimSuffix(rawPath, ext)
		for _, candExt := range scriptExtCandidates {
			candidates = append(candidates, base+candExt)
		}
	} else {
		// Entry has no known script extension (e.g. "scripts/v1.0"):
		// check exact path first, then append script extensions without stripping ".0".
		candidates = append(candidates, rawPath)
		for _, candExt := range scriptExtCandidates {
			candidates = append(candidates, rawPath+candExt)
		}
	}

	for _, candidate := range candidates {
		if err := ensureWithinDir(packPath, candidate); err != nil {
			return "", fmt.Errorf("invalid script entry %q: %w", scriptEntry, err)
		}
		fi, err := os.Stat(candidate)
		if err == nil {
			if fi.IsDir() {
				continue
			}
			return candidate, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("failed to stat script entry %q: %w", candidate, err)
		}
	}

	return "", fmt.Errorf("script entry %q not found in behavior pack %q", scriptEntry, packPath)
}

// Run builds all selected addons and logs compiler warnings/errors via internal/ui.
func Run(cfg config.Config, opts Options) error {
	messages, err := RunWithMessages(cfg, opts)
	for _, message := range messages {
		if message.Kind == esbuild.WarningMessage {
			ui.Warn(message.Text)
		} else {
			ui.Error(message.Text)
		}
	}
	return err
}

// RunWithMessages builds all selected addons and returns esbuild diagnostics
// without emitting directly to internal/ui.
func RunWithMessages(cfg config.Config, opts Options) ([]Message, error) {
	filter, err := normalizeOnlyFilter(opts.Only)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(cfg.BuildDir) == "" {
		return nil, fmt.Errorf("build directory must not be empty")
	}

	addons, err := ResolveAddons(cfg, opts.Addons)
	if err != nil {
		return nil, err
	}

	tsconfigPath, err := resolveTsconfigPath(cfg.RootDir)
	if err != nil {
		return nil, err
	}

	buildBehavior := filter == addon.FilterAll || filter == addon.FilterBehavior
	buildResource := filter == addon.FilterAll || filter == addon.FilterResource

	var allMessages []Message

	copyExcludePaths := []string{cfg.BuildDir, cfg.DistDir, cfg.WorldDir, cfg.SyncTargetDir}

	for _, a := range addons {
		if buildBehavior {
			for i, bp := range a.Behavior {
				packOutDir := PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeBehavior, i)
				if err := ensureWithinDir(cfg.BuildDir, packOutDir); err != nil {
					return allMessages, err
				}
				if err := preparePackOutDir(packOutDir); err != nil {
					return allMessages, err
				}

				if err := copyPack(bp.PackPath, packOutDir, copyPackOptions{
					skipScripts:  bp.HasScripts,
					excludePaths: copyExcludePaths,
				}); err != nil {
					return allMessages, err
				}

				if !bp.HasScripts {
					continue
				}

				// Defense-in-depth validation of script entry path containment.
				validatedEntry, hasScript, entryErr := bp.Manifest.ScriptEntry()
				if entryErr != nil {
					return allMessages, fmt.Errorf("invalid script module in %q: %w", bp.PackPath, entryErr)
				}
				if !hasScript {
					continue
				}

				srcEntry, err := resolveScriptSourcePath(bp.PackPath, validatedEntry)
				if err != nil {
					return allMessages, err
				}

				outFile := filepath.Join(packOutDir, filepath.FromSlash(validatedEntry))
				if err := ensureWithinDir(packOutDir, outFile); err != nil {
					return allMessages, fmt.Errorf("script output %q escapes build directory: %w", outFile, err)
				}

				messages, err := compile(srcEntry, outFile, tsconfigPath, opts.Development)
				allMessages = append(allMessages, messages...)
				if err != nil {
					return allMessages, err
				}
			}
		}

		if buildResource {
			for i, rp := range a.Resource {
				packOutDir := PackOutDir(cfg.BuildDir, a.ID, addon.PackTypeResource, i)
				if err := ensureWithinDir(cfg.BuildDir, packOutDir); err != nil {
					return allMessages, err
				}
				if err := preparePackOutDir(packOutDir); err != nil {
					return allMessages, err
				}

				if err := copyPack(rp.PackPath, packOutDir, copyPackOptions{
					skipScripts:  false,
					excludePaths: copyExcludePaths,
				}); err != nil {
					return allMessages, err
				}
			}
		}
	}

	return allMessages, nil
}
