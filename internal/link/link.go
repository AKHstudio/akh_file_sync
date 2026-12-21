package link

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	junction "github.com/nyaosorg/go-windows-junction"
)

var ErrNotLink = errors.New("not a link")

const PREFIX = "akhsync"

// createLink is a package variable to allow deterministic rollback testing.
var createLink = junction.Create

type linkAction int

const (
	actionCreate linkAction = iota
	actionReplace
	actionKeep
)

type linkPlan struct {
	target    string
	mountPt   string
	parentDir string
	action    linkAction
}

type rollbackEntry struct {
	mountPt   string
	replaced  bool
	oldTarget string
}

func linkExists(linkPath string) (bool, error) {
	if _, err := os.Lstat(linkPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to inspect %q: %w", linkPath, err)
	}
	return true, nil
}

func remove(linkPath string) error {
	ok, err := isLink(linkPath)
	if err != nil {
		return fmt.Errorf("failed to inspect %q: %w", linkPath, err)
	}
	if !ok {
		return fmt.Errorf("%q: %w", linkPath, ErrNotLink)
	}
	if err := os.Remove(linkPath); err != nil {
		return fmt.Errorf("failed to remove %q: %w", linkPath, err)
	}
	return nil
}

func validateOnlyOption(only string) (includeBP bool, includeRP bool, normalized string, err error) {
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

func validateSafeSegment(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		return fmt.Errorf("invalid addon name %q", name)
	}
	return nil
}

func normalizeRequestedAddons(requested []string) ([]string, error) {
	if len(requested) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, raw := range requested {
		trimmed := strings.TrimRight(raw, `/\`)
		if err := validateSafeSegment(trimmed); err != nil {
			return nil, fmt.Errorf("invalid addon name %q", raw)
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out, nil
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
		return fmt.Errorf("path %q escapes target directory %q", childPath, parentDir)
	}
	return nil
}

func packOutDir(buildDir, addonID string, packType addon.PackType, index int) string {
	var base string
	switch packType {
	case addon.PackTypeBehavior:
		base = "behavior_packs"
	case addon.PackTypeResource:
		base = "resource_packs"
	default:
		base = string(packType)
	}
	if index > 0 {
		base = fmt.Sprintf("%s_%d", base, index+1)
	}
	return filepath.Join(buildDir, addonID, base)
}

func linkName(addonID string, index int) string {
	if index == 0 {
		return fmt.Sprintf("%s-%s", PREFIX, addonID)
	}
	return fmt.Sprintf("%s-%s-%d", PREFIX, addonID, index+1)
}

func discoverAddons(cfg config.Config) ([]addon.Addon, error) {
	searchRoot := cfg.RootDir
	if strings.TrimSpace(searchRoot) == "" {
		searchRoot = cfg.SrcDir
	}
	var opts addon.SearchOptions
	if w := strings.TrimSpace(cfg.WorldDirName); w != "" {
		opts.IgnoreDirs = append(opts.IgnoreDirs, w)
	}
	if w := strings.TrimSpace(cfg.WorldDir); w != "" {
		opts.IgnoreDirs = append(opts.IgnoreDirs, w)
	}
	if b := strings.TrimSpace(cfg.BuildDir); b != "" {
		opts.IgnoreDirs = append(opts.IgnoreDirs, b)
	}
	if d := strings.TrimSpace(cfg.DistDir); d != "" {
		opts.IgnoreDirs = append(opts.IgnoreDirs, d)
	}
	if s := strings.TrimSpace(cfg.SyncTargetDir); s != "" {
		opts.IgnoreDirs = append(opts.IgnoreDirs, s)
	}
	return addon.SearchAddonsWithOptions(searchRoot, opts)
}

func filterAddons(discovered []addon.Addon, requested []string) ([]addon.Addon, error) {
	if len(requested) == 0 {
		return discovered, nil
	}
	byID := make(map[string]addon.Addon, len(discovered))
	for _, a := range discovered {
		byID[a.ID] = a
	}
	selected := make([]addon.Addon, 0, len(requested))
	for _, id := range requested {
		a, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("addon %q not found", id)
		}
		selected = append(selected, a)
	}
	return selected, nil
}

func normalizeLinkTarget(linkPath, rawTarget string) (string, error) {
	target := rawTarget
	if strings.HasPrefix(target, `\??\`) {
		target = strings.TrimPrefix(target, `\??\`)
	} else if strings.HasPrefix(target, `\\?\`) {
		target = strings.TrimPrefix(target, `\\?\`)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(linkPath), target)
	}
	return filepath.Abs(filepath.Clean(target))
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func isPathInside(baseDir, candidate string) bool {
	base := filepath.Clean(baseDir)
	cand := filepath.Clean(candidate)
	if runtime.GOOS == "windows" {
		base = strings.ToLower(base)
		cand = strings.ToLower(cand)
	}
	rel, err := filepath.Rel(base, cand)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func linkMatchesTarget(mountPt, expectedTarget string) (bool, error) {
	rawTarget, err := os.Readlink(mountPt)
	if err != nil {
		return false, err
	}
	resolvedTarget, err := normalizeLinkTarget(mountPt, rawTarget)
	if err != nil {
		return false, err
	}
	if !samePath(resolvedTarget, expectedTarget) {
		return false, nil
	}
	info, err := os.Stat(mountPt)
	if err != nil {
		return false, nil
	}
	return info.IsDir(), nil
}

func rollbackLinks(applied []rollbackEntry) {
	for i := len(applied) - 1; i >= 0; i-- {
		entry := applied[i]
		_ = remove(entry.mountPt)
		if entry.replaced && entry.oldTarget != "" {
			_ = createLink(entry.oldTarget, entry.mountPt)
		}
	}
}

func Link(cfg config.Config, opts build.Options) error {
	includeBP, includeRP, only, err := validateOnlyOption(opts.Only)
	if err != nil {
		return err
	}

	requested, err := normalizeRequestedAddons(opts.Addons)
	if err != nil {
		return err
	}

	if strings.TrimSpace(cfg.BuildDir) == "" {
		return errors.New("build directory is not configured")
	}
	absBuildDir, err := filepath.Abs(cfg.BuildDir)
	if err != nil {
		return fmt.Errorf("failed to resolve build directory %q: %w", cfg.BuildDir, err)
	}

	syncTargetDir, err := cfg.ResolveSyncTargetDir()
	if err != nil {
		return err
	}
	absSyncTargetDir, err := filepath.Abs(syncTargetDir)
	if err != nil {
		return fmt.Errorf("failed to resolve syncTargetDir %q: %w", syncTargetDir, err)
	}
	syncInfo, err := os.Stat(absSyncTargetDir)
	if err != nil {
		return fmt.Errorf("sync target directory %q is not accessible: %w", absSyncTargetDir, err)
	}
	if !syncInfo.IsDir() {
		return fmt.Errorf("sync target path %q is not a directory", absSyncTargetDir)
	}

	discovered, err := discoverAddons(cfg)
	if err != nil {
		return err
	}
	addons, err := filterAddons(discovered, requested)
	if err != nil {
		return err
	}
	if len(addons) == 0 {
		return addon.ErrNoAddonsFound
	}

	bpPath := filepath.Join(absSyncTargetDir, "development_behavior_packs")
	rpPath := filepath.Join(absSyncTargetDir, "development_resource_packs")

	plans := make([]linkPlan, 0, len(addons)*2)
	planPack := func(addonID string, packType addon.PackType, index int, parentDir string) error {
		if err := validateSafeSegment(addonID); err != nil {
			return err
		}
		target := packOutDir(absBuildDir, addonID, packType, index)
		if err := ensureSubpath(absBuildDir, target); err != nil {
			return err
		}
		targetInfo, err := os.Stat(target)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("built %s pack not found for addon %q at %q (run build first): %w", packType, addonID, target, err)
			}
			return fmt.Errorf("failed to access built %s pack %q: %w", packType, target, err)
		}
		if !targetInfo.IsDir() {
			return fmt.Errorf("built %s pack path %q is not a directory", packType, target)
		}

		mountPt := filepath.Join(parentDir, linkName(addonID, index))
		if err := ensureSubpath(parentDir, mountPt); err != nil {
			return err
		}

		exists, err := linkExists(mountPt)
		if err != nil {
			return err
		}
		action := actionCreate
		if exists {
			linkOK, err := isLink(mountPt)
			if err != nil {
				return fmt.Errorf("failed to inspect %q: %w", mountPt, err)
			}
			if !linkOK {
				return fmt.Errorf("%q: %w", mountPt, ErrNotLink)
			}
			matches, err := linkMatchesTarget(mountPt, target)
			if err == nil && matches {
				action = actionKeep
			} else {
				action = actionReplace
			}
		}

		plans = append(plans, linkPlan{
			target:    target,
			mountPt:   mountPt,
			parentDir: parentDir,
			action:    action,
		})
		return nil
	}

	totalMatched := 0
	for _, a := range addons {
		matched := 0
		if includeBP {
			for i := range a.Behavior {
				if err := planPack(a.ID, addon.PackTypeBehavior, i, bpPath); err != nil {
					return err
				}
				matched++
			}
		}
		if includeRP {
			for i := range a.Resource {
				if err := planPack(a.ID, addon.PackTypeResource, i, rpPath); err != nil {
					return err
				}
				matched++
			}
		}
		if matched == 0 && len(requested) > 0 {
			return fmt.Errorf("addon %q has no packs matching --only=%s", a.ID, only)
		}
		totalMatched += matched
	}
	if totalMatched == 0 {
		return fmt.Errorf("no packs found matching --only=%s", only)
	}

	createdParents := make(map[string]struct{}, 2)
	for _, p := range plans {
		if p.action == actionKeep {
			continue
		}
		if _, ok := createdParents[p.parentDir]; !ok {
			if err := os.MkdirAll(p.parentDir, 0o755); err != nil {
				return fmt.Errorf("failed to create %q: %w", p.parentDir, err)
			}
			createdParents[p.parentDir] = struct{}{}
		}
	}

	applied := make([]rollbackEntry, 0, len(plans))
	for _, p := range plans {
		switch p.action {
		case actionKeep:
			continue
		case actionCreate:
			if err := createLink(p.target, p.mountPt); err != nil {
				rollbackLinks(applied)
				return fmt.Errorf("failed to link %q -> %q: %w", p.mountPt, p.target, err)
			}
			applied = append(applied, rollbackEntry{mountPt: p.mountPt})
		case actionReplace:
			oldTarget, _ := os.Readlink(p.mountPt)
			if err := remove(p.mountPt); err != nil {
				rollbackLinks(applied)
				return err
			}
			if err := createLink(p.target, p.mountPt); err != nil {
				if oldTarget != "" {
					_ = createLink(oldTarget, p.mountPt)
				}
				rollbackLinks(applied)
				return fmt.Errorf("failed to link %q -> %q: %w", p.mountPt, p.target, err)
			}
			applied = append(applied, rollbackEntry{
				mountPt:   p.mountPt,
				replaced:  true,
				oldTarget: oldTarget,
			})
		}
	}

	return nil
}

type unlinkCandidate struct {
	mountPt   string
	parentDir string
}

func scanOrphanedLinks(parentDir, absBuildDir string, seen map[string]struct{}) ([]unlinkCandidate, error) {
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read %q: %w", parentDir, err)
	}

	prefix := PREFIX + "-"
	var orphans []unlinkCandidate
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		candidate := filepath.Join(parentDir, name)
		if _, already := seen[candidate]; already {
			continue
		}
		linkOK, err := isLink(candidate)
		if err != nil || !linkOK {
			continue
		}
		rawTarget, err := os.Readlink(candidate)
		if err != nil {
			continue
		}
		resolvedTarget, err := normalizeLinkTarget(candidate, rawTarget)
		if err != nil {
			continue
		}
		if isPathInside(absBuildDir, resolvedTarget) {
			seen[candidate] = struct{}{}
			orphans = append(orphans, unlinkCandidate{
				mountPt:   candidate,
				parentDir: parentDir,
			})
		}
	}
	return orphans, nil
}

func Unlink(cfg config.Config, opts build.Options) error {
	includeBP, includeRP, _, err := validateOnlyOption(opts.Only)
	if err != nil {
		return err
	}

	requested, err := normalizeRequestedAddons(opts.Addons)
	if err != nil {
		return err
	}

	syncTargetDir, err := cfg.ResolveSyncTargetDir()
	if err != nil {
		return err
	}
	absSyncTargetDir, err := filepath.Abs(syncTargetDir)
	if err != nil {
		return fmt.Errorf("failed to resolve syncTargetDir %q: %w", syncTargetDir, err)
	}

	var absBuildDir string
	if strings.TrimSpace(cfg.BuildDir) != "" {
		absBuildDir, err = filepath.Abs(cfg.BuildDir)
		if err != nil {
			return fmt.Errorf("failed to resolve build directory %q: %w", cfg.BuildDir, err)
		}
	}

	bpPath := filepath.Join(absSyncTargetDir, "development_behavior_packs")
	rpPath := filepath.Join(absSyncTargetDir, "development_resource_packs")

	discovered, discoverErr := discoverAddons(cfg)
	if discoverErr != nil && !errors.Is(discoverErr, addon.ErrNoAddonsFound) {
		return discoverErr
	}

	seen := make(map[string]struct{})
	var candidates []unlinkCandidate
	addCandidate := func(parentDir, name string) error {
		mountPt := filepath.Join(parentDir, name)
		if err := ensureSubpath(parentDir, mountPt); err != nil {
			return err
		}
		if _, dup := seen[mountPt]; dup {
			return nil
		}
		seen[mountPt] = struct{}{}
		candidates = append(candidates, unlinkCandidate{
			mountPt:   mountPt,
			parentDir: parentDir,
		})
		return nil
	}

	if len(requested) > 0 {
		addons, err := filterAddons(discovered, requested)
		if err != nil {
			return err
		}
		for _, a := range addons {
			if err := validateSafeSegment(a.ID); err != nil {
				return err
			}
			if includeBP {
				for i := range a.Behavior {
					if err := addCandidate(bpPath, linkName(a.ID, i)); err != nil {
						return err
					}
				}
			}
			if includeRP {
				for i := range a.Resource {
					if err := addCandidate(rpPath, linkName(a.ID, i)); err != nil {
						return err
					}
				}
			}
		}
	} else {
		for _, a := range discovered {
			if err := validateSafeSegment(a.ID); err != nil {
				return err
			}
			if includeBP {
				for i := range a.Behavior {
					if err := addCandidate(bpPath, linkName(a.ID, i)); err != nil {
						return err
					}
				}
			}
			if includeRP {
				for i := range a.Resource {
					if err := addCandidate(rpPath, linkName(a.ID, i)); err != nil {
						return err
					}
				}
			}
		}

		if absBuildDir != "" {
			if includeBP {
				orphans, err := scanOrphanedLinks(bpPath, absBuildDir, seen)
				if err != nil {
					return err
				}
				candidates = append(candidates, orphans...)
			}
			if includeRP {
				orphans, err := scanOrphanedLinks(rpPath, absBuildDir, seen)
				if err != nil {
					return err
				}
				candidates = append(candidates, orphans...)
			}
		}

		if len(discovered) == 0 && len(candidates) == 0 {
			if discoverErr != nil {
				return discoverErr
			}
			return addon.ErrNoAddonsFound
		}
	}

	// Pre-validate every existing mount point before removing anything so
	// encountering a non-link file/dir fails cleanly without partial unlinking.
	toRemove := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if err := ensureSubpath(c.parentDir, c.mountPt); err != nil {
			return err
		}
		exists, err := linkExists(c.mountPt)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		linkOK, err := isLink(c.mountPt)
		if err != nil {
			return fmt.Errorf("failed to inspect %q: %w", c.mountPt, err)
		}
		if !linkOK {
			return fmt.Errorf("%q: %w", c.mountPt, ErrNotLink)
		}
		toRemove = append(toRemove, c.mountPt)
	}

	for _, mountPt := range toRemove {
		if err := remove(mountPt); err != nil {
			return err
		}
	}

	return nil
}
