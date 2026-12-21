package build

import (
	"akh_file_sync/internal/addon"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var scriptFilePattern = regexp.MustCompile(`(?i)\.(js|ts|mjs|mts|cjs|cts)$`)

type copyPackOptions struct {
	skipScripts  bool
	excludePaths []string
}

func isScriptFile(name string) bool {
	return scriptFilePattern.MatchString(filepath.Ext(name))
}

func canonicalPathKey(p string) string {
	cleaned := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func ensureWithinDir(baseDir, targetPath string) error {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return fmt.Errorf("failed to resolve base path %q: %w", baseDir, err)
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return fmt.Errorf("failed to resolve target path %q: %w", targetPath, err)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return fmt.Errorf("path %q escapes %q: %w", targetPath, baseDir, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q escapes %q", targetPath, baseDir)
	}
	return nil
}

func copyPack(srcDir string, distDir string, opts copyPackOptions) error {
	// If srcDir does not exist, skip copy.
	info, err := os.Stat(srcDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("pack source path %q is not a directory", srcDir)
	}

	absSrcRoot, err := filepath.Abs(srcDir)
	if err != nil {
		return fmt.Errorf("failed to resolve source directory %q: %w", srcDir, err)
	}
	realSrcRoot, err := filepath.EvalSymlinks(absSrcRoot)
	if err != nil {
		realSrcRoot = absSrcRoot
	}
	realSrcRoot = filepath.Clean(realSrcRoot)

	visited := map[string]bool{
		canonicalPathKey(realSrcRoot): true,
	}
	for _, ex := range opts.excludePaths {
		if strings.TrimSpace(ex) == "" {
			continue
		}
		if absEx, err := filepath.Abs(ex); err == nil {
			visited[canonicalPathKey(absEx)] = true
			if realEx, err := filepath.EvalSymlinks(absEx); err == nil {
				visited[canonicalPathKey(realEx)] = true
			}
		}
	}
	if absDst, err := filepath.Abs(distDir); err == nil {
		visited[canonicalPathKey(absDst)] = true
	}

	_, err = copyDirRecursive(realSrcRoot, realSrcRoot, distDir, visited, opts, true)
	return err
}

// copyDirRecursive copies entries from srcDir to dstDir in a single O(N) pass.
// Empty non-script directories are preserved; directories whose only contents are
// skipped script files are not created.
func copyDirRecursive(realSrcRoot, srcDir, dstDir string, visited map[string]bool, opts copyPackOptions, isRoot bool) (bool, error) {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return false, fmt.Errorf("failed to read directory %q: %w", srcDir, err)
	}

	if isRoot || len(entries) == 0 {
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return false, fmt.Errorf("failed to create directory %q: %w", dstDir, err)
		}
		if len(entries) == 0 {
			return true, nil
		}
	}

	dirCreated := isRoot
	ensureDstDir := func() error {
		if dirCreated {
			return nil
		}
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return fmt.Errorf("failed to create directory %q: %w", dstDir, err)
		}
		dirCreated = true
		return nil
	}

	keptAny := false
	skippedAny := false

	for _, e := range entries {
		name := e.Name()
		srcPath := filepath.Join(srcDir, name)
		dstPath := filepath.Join(dstDir, name)

		isLink := e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		isDir := e.IsDir() && !isLink
		targetPath := srcPath

		if isLink {
			resolved, evalErr := filepath.EvalSymlinks(srcPath)
			if evalErr != nil {
				return false, fmt.Errorf("broken symlink %q: %w", srcPath, evalErr)
			}
			resolved = filepath.Clean(resolved)
			if err := ensureWithinDir(realSrcRoot, resolved); err != nil {
				return false, fmt.Errorf("symlink %q points outside pack directory: %w", srcPath, err)
			}
			fi, statErr := os.Stat(resolved)
			if statErr != nil {
				return false, fmt.Errorf("failed to stat symlink target %q: %w", srcPath, statErr)
			}
			targetPath = resolved
			isDir = fi.IsDir()
		}

		if isDir {
			if addon.ShouldIgnoreDir(name) {
				skippedAny = true
				continue
			}

			visitKey := canonicalPathKey(targetPath)
			if visited[visitKey] {
				continue
			}
			visited[visitKey] = true

			childKept, err := copyDirRecursive(realSrcRoot, targetPath, dstPath, visited, opts, false)
			if err != nil {
				return false, err
			}
			if childKept {
				keptAny = true
			} else {
				skippedAny = true
			}
			continue
		}

		if addon.ShouldIgnorePackFile(name) {
			skippedAny = true
			continue
		}
		if opts.skipScripts && isScriptFile(name) {
			skippedAny = true
			continue
		}

		if err := ensureDstDir(); err != nil {
			return false, err
		}
		if err := copyFile(dstPath, targetPath); err != nil {
			return false, err
		}
		keptAny = true
	}

	if !keptAny && !skippedAny {
		if err := ensureDstDir(); err != nil {
			return false, err
		}
		return true, nil
	}
	return keptAny, nil
}

func copyFile(dst string, src string) (retErr error) {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	distFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		if retErr != nil {
			_ = os.Remove(dst)
		}
	}()

	_, copyErr := io.Copy(distFile, srcFile)
	closeErr := distFile.Close()
	if copyErr != nil {
		return errors.Join(copyErr, closeErr)
	}
	if closeErr != nil {
		return closeErr
	}

	return nil
}
