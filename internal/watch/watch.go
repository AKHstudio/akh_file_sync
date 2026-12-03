package watch

import (
	"akh_file_sync/internal/addon"
	"akh_file_sync/internal/build"
	"akh_file_sync/internal/config"
	"akh_file_sync/internal/link"
	"akh_file_sync/internal/ui"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	// DefaultDebounce is the default quiet window after the last filesystem
	// event before triggering a rebuild and sync.
	DefaultDebounce = 200 * time.Millisecond
)

// Options configures the file watcher and build/sync cycle.
type Options struct {
	Addons      []string
	Development bool
	Only        string // "all", "behavior", "resource" ("" defaults to "all")
	Debounce    time.Duration
	Cooldown    time.Duration

	// OnReady is invoked once initial build/sync and watch registration finish.
	OnReady func()
	// OnRebuild is invoked after each watch-triggered rebuild/sync completes.
	OnRebuild func(err error)
}

// Run performs an initial build and sync, then recursively watches project
// directories for changes and triggers debounced rebuilds until ctx is canceled.
func Run(ctx context.Context, cfg config.Config, opts Options) error {
	only, err := normalizeOnly(opts.Only)
	if err != nil {
		return err
	}

	syncTargetDir, err := cfg.ResolveSyncTargetDir()
	if err != nil {
		return err
	}

	// Validate addons upfront before starting the watcher loop.
	if _, err := build.ResolveAddons(cfg, opts.Addons); err != nil {
		return err
	}

	searchRoot := strings.TrimSpace(cfg.RootDir)
	if searchRoot == "" {
		searchRoot = strings.TrimSpace(cfg.SrcDir)
	}
	if searchRoot == "" {
		return fmt.Errorf("missing project root directory")
	}
	absSearchRoot, err := filepath.Abs(searchRoot)
	if err != nil {
		return fmt.Errorf("failed to resolve watch root %q: %w", searchRoot, err)
	}
	absSearchRoot = filepath.Clean(absSearchRoot)

	debounce := opts.Debounce
	if debounce <= 0 {
		debounce = DefaultDebounce
	}

	buildOpts := build.Options{
		Addons:      opts.Addons,
		Development: opts.Development,
		Only:        only,
	}

	if err := runBuildAndSync(cfg, buildOpts); err != nil {
		return err
	}
	ui.Success("initial build and sync completed; watching for changes...")

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create file watcher: %w", err)
	}
	defer watcher.Close()

	filter := newWatchFilter(absSearchRoot, cfg, syncTargetDir)
	if err := addRecursiveWatches(watcher, absSearchRoot, absSearchRoot, filter, make(map[string]bool)); err != nil {
		return err
	}

	if opts.OnReady != nil {
		opts.OnReady()
	}

	var (
		debounceTimer  *time.Timer
		timerCh        <-chan time.Time
		lastRebuildEnd time.Time
	)
	defer func() {
		if debounceTimer != nil {
			debounceTimer.Stop()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil

		case watchErr, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			ui.Error("watch error", "err", watchErr)

		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if event.Op == 0 || event.Op == fsnotify.Chmod {
				continue
			}
			if filter.shouldIgnorePath(event.Name) {
				continue
			}

			ui.Debug("watch event", "op", event.Op.String(), "path", event.Name)

			if event.Has(fsnotify.Create) {
				if fi, statErr := os.Stat(event.Name); statErr == nil && fi.IsDir() {
					if addErr := addRecursiveWatches(watcher, absSearchRoot, event.Name, filter, make(map[string]bool)); addErr != nil {
						ui.Warn("failed to watch newly created directory", "dir", event.Name, "err", addErr)
					}
				}
			}

			delay := debounce
			if opts.Cooldown > 0 && !lastRebuildEnd.IsZero() {
				if rem := opts.Cooldown - time.Since(lastRebuildEnd); rem > delay {
					delay = rem
				}
			}
			resetTimer(&debounceTimer, &timerCh, delay)

		case <-timerCh:
			timerCh = nil
			if ctx.Err() != nil {
				return nil
			}

			ui.Info("change detected; rebuilding and syncing...")
			rebuildErr := runBuildAndSync(cfg, buildOpts)
			lastRebuildEnd = time.Now()
			if rebuildErr != nil {
				ui.Error("rebuild failed", "err", rebuildErr)
			} else {
				ui.Success("rebuild and sync completed")
			}
			if opts.OnRebuild != nil {
				opts.OnRebuild(rebuildErr)
			}
		}
	}
}

func runBuildAndSync(cfg config.Config, opts build.Options) error {
	if err := build.Run(cfg, opts); err != nil {
		return err
	}
	if err := link.Link(cfg, opts); err != nil {
		return err
	}
	return nil
}

func normalizeOnly(only string) (string, error) {
	switch only {
	case "", string(addon.FilterAll):
		return string(addon.FilterAll), nil
	case string(addon.FilterBehavior):
		return string(addon.FilterBehavior), nil
	case string(addon.FilterResource):
		return string(addon.FilterResource), nil
	default:
		return "", fmt.Errorf("invalid value %q for --only: must be one of behavior, resource, all", only)
	}
}

func resetTimer(t **time.Timer, ch *<-chan time.Time, d time.Duration) {
	if *t == nil {
		*t = time.NewTimer(d)
	} else {
		if !(*t).Stop() {
			select {
			case <-(*t).C:
			default:
			}
		}
		(*t).Reset(d)
	}
	*ch = (*t).C
}

type watchFilter struct {
	rootDir      string
	worldDirName string
	excludedDirs []string
}

func newWatchFilter(absRoot string, cfg config.Config, syncTargetDir string) watchFilter {
	f := watchFilter{
		rootDir:      canonicalKey(absRoot),
		worldDirName: strings.ToLower(strings.TrimSpace(cfg.WorldDirName)),
	}

	candidates := []string{
		cfg.BuildDir,
		cfg.DistDir,
		cfg.WorldDir,
		syncTargetDir,
	}
	seen := make(map[string]struct{}, len(candidates)*2)
	addExcluded := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return
		}
		key := canonicalKey(abs)
		if key == f.rootDir {
			return
		}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			f.excludedDirs = append(f.excludedDirs, key)
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			rKey := canonicalKey(resolved)
			if rKey != f.rootDir {
				if _, ok := seen[rKey]; !ok {
					seen[rKey] = struct{}{}
					f.excludedDirs = append(f.excludedDirs, rKey)
				}
			}
		}
	}

	for _, c := range candidates {
		addExcluded(c)
	}
	return f
}

func (f watchFilter) shouldIgnoreDirName(name string) bool {
	if addon.ShouldIgnoreDir(name) {
		return true
	}
	if f.worldDirName != "" && strings.EqualFold(name, f.worldDirName) {
		return true
	}
	return false
}

func (f watchFilter) isUnderExcludedDir(absPath string) bool {
	key := canonicalKey(absPath)
	sep := string(filepath.Separator)
	for _, ex := range f.excludedDirs {
		if key == ex || strings.HasPrefix(key, ex+sep) {
			return true
		}
	}
	return false
}

func (f watchFilter) shouldIgnorePath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if f.isUnderExcludedDir(abs) {
		return true
	}

	key := canonicalKey(abs)
	if rel, err := filepath.Rel(f.rootDir, key); err == nil {
		cleaned := filepath.ToSlash(filepath.Clean(rel))
		if cleaned != "." && cleaned != "" && !strings.HasPrefix(cleaned, "../") && cleaned != ".." {
			for _, seg := range strings.Split(cleaned, "/") {
				if f.shouldIgnoreDirName(seg) {
					return true
				}
			}
		}
	}
	return false
}

func canonicalKey(p string) string {
	cleaned := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func isBedrockWorldDir(dir string, entries []fs.DirEntry) bool {
	var hasLevelDat, hasDBDir, hasManifest bool
	for _, e := range entries {
		name := e.Name()
		if strings.EqualFold(name, addon.ADDON_BASE_FILE_NAME) {
			if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
				hasManifest = true
			}
		} else if !hasLevelDat && strings.EqualFold(name, "level.dat") {
			if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
				hasLevelDat = true
			}
		} else if !hasDBDir && strings.EqualFold(name, "db") {
			if e.IsDir() {
				hasDBDir = true
			} else if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
				if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.IsDir() {
					hasDBDir = true
				}
			}
		}
	}
	return !hasManifest && hasLevelDat && hasDBDir
}

func addRecursiveWatches(watcher *fsnotify.Watcher, absRoot, currentDir string, filter watchFilter, watched map[string]bool) error {
	absDir, err := filepath.Abs(currentDir)
	if err != nil {
		return fmt.Errorf("failed to resolve directory %q: %w", currentDir, err)
	}
	absDir = filepath.Clean(absDir)

	if absDir != absRoot && filter.shouldIgnorePath(absDir) {
		return nil
	}

	realDir := absDir
	if resolved, evalErr := filepath.EvalSymlinks(absDir); evalErr == nil {
		realDir = filepath.Clean(resolved)
	}
	if absDir != absRoot && filter.isUnderExcludedDir(realDir) {
		return nil
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read directory %q: %w", absDir, err)
	}

	if absDir != absRoot && isBedrockWorldDir(absDir, entries) {
		return nil
	}

	key := canonicalKey(realDir)
	if watched[key] {
		return nil
	}
	if err := watcher.Add(absDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to watch directory %q: %w", absDir, err)
	}
	watched[key] = true

	for _, e := range entries {
		name := e.Name()
		if filter.shouldIgnoreDirName(name) {
			continue
		}
		subPath := filepath.Join(absDir, name)
		isLink := e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		if isLink {
			fi, statErr := os.Stat(subPath)
			if statErr != nil || !fi.IsDir() {
				continue
			}
		} else if !e.IsDir() {
			continue
		}

		if err := addRecursiveWatches(watcher, absRoot, subPath, filter, watched); err != nil {
			return err
		}
	}

	return nil
}
