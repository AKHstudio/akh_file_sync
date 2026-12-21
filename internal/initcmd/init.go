package initcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	maxAddonIDBytes = 128
	defaultAddonID  = "my-addon"
)

// Options configures scaffolding for `akhsync init`.
type Options struct {
	TargetDir   string
	Name        string
	AddonID     string
	Description string
	Lang        string // "ts" (default) or "js"
	Pack        string // "all" (default), "behavior", or "resource"
	GitInit     bool
	Force       bool
}

// Result reports the files and git repository state created by Run.
type Result struct {
	TargetDir      string
	AddonID        string
	CreatedFiles   []string
	GitInitialized bool
}

// DefaultOptions returns the standard defaults for a new project targeting targetDir.
func DefaultOptions(targetDir string) Options {
	if strings.TrimSpace(targetDir) == "" {
		targetDir = "."
	}
	name := defaultAddonID
	if abs, err := filepath.Abs(targetDir); err == nil {
		base := filepath.Base(filepath.Clean(abs))
		if base != "" && base != "." && base != ".." && base != string(filepath.Separator) && base != "/" {
			name = base
		}
	}
	return Options{
		TargetDir:   targetDir,
		Name:        name,
		Description: DefaultDescription,
		Lang:        "ts",
		Pack:        "all",
		GitInit:     true,
		Force:       false,
	}
}

// Run validates opts and scaffolds a ready-to-build v2 akhsync project.
func Run(opts Options) (Result, error) {
	targetDir := strings.TrimSpace(opts.TargetDir)
	if targetDir == "" {
		targetDir = "."
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return Result{}, fmt.Errorf("failed to resolve target directory %q: %w", opts.TargetDir, err)
	}
	absTarget = filepath.Clean(absTarget)

	lang := strings.ToLower(strings.TrimSpace(opts.Lang))
	if lang == "" {
		lang = "ts"
	}
	if lang != "ts" && lang != "js" {
		return Result{}, fmt.Errorf("invalid value %q for --lang: must be one of ts, js", opts.Lang)
	}

	pack := strings.ToLower(strings.TrimSpace(opts.Pack))
	if pack == "" {
		pack = "all"
	}
	if pack != "all" && pack != "behavior" && pack != "resource" {
		return Result{}, fmt.Errorf("invalid value %q for --pack: must be one of all, behavior, resource", opts.Pack)
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		base := filepath.Base(absTarget)
		if base != "" && base != "." && base != ".." && base != string(filepath.Separator) && base != "/" {
			name = base
		} else {
			name = defaultAddonID
		}
	}

	description := strings.TrimSpace(opts.Description)
	if description == "" {
		description = DefaultDescription
	}

	var addonID string
	if opts.AddonID != "" {
		if err := validateExplicitAddonID(opts.AddonID); err != nil {
			return Result{}, err
		}
		addonID = opts.AddonID
	} else {
		addonID = sanitizeAddonID(name)
		if addonID == "" {
			addonID = defaultAddonID
		}
	}

	if err := checkTargetDirectory(absTarget, opts.Force); err != nil {
		return Result{}, err
	}

	// Prepare all file contents before writing anything to disk.
	type plannedFile struct {
		relPath string
		content []byte
	}
	var files []plannedFile

	configBytes, err := renderConfigJSON()
	if err != nil {
		return Result{}, fmt.Errorf("failed to render akhsync.config.json: %w", err)
	}
	files = append(files, plannedFile{relPath: "akhsync.config.json", content: configBytes})

	includeBP := pack == "all" || pack == "behavior"
	includeRP := pack == "all" || pack == "resource"

	var rpHeaderUUID string
	if includeRP {
		rpHeaderUUID, err = NewUUIDv4()
		if err != nil {
			return Result{}, err
		}
		rpModUUID, err := NewUUIDv4()
		if err != nil {
			return Result{}, err
		}
		rpManifest, err := renderResourceManifest(name, description, rpHeaderUUID, rpModUUID)
		if err != nil {
			return Result{}, fmt.Errorf("failed to render resource manifest: %w", err)
		}
		files = append(files,
			plannedFile{
				relPath: filepath.Join("src", addonID, "resource_packs", "manifest.json"),
				content: rpManifest,
			},
			plannedFile{
				relPath: filepath.Join("src", addonID, "resource_packs", "texts", "en_US.lang"),
				content: renderLangFile(name, description),
			},
		)
	}

	if includeBP {
		bpHeaderUUID, err := NewUUIDv4()
		if err != nil {
			return Result{}, err
		}
		bpDataUUID, err := NewUUIDv4()
		if err != nil {
			return Result{}, err
		}
		bpScriptUUID, err := NewUUIDv4()
		if err != nil {
			return Result{}, err
		}
		bpManifest, err := renderBehaviorManifest(name, description, bpHeaderUUID, bpDataUUID, bpScriptUUID, rpHeaderUUID)
		if err != nil {
			return Result{}, fmt.Errorf("failed to render behavior manifest: %w", err)
		}
		scriptFile := "main.ts"
		if lang == "js" {
			scriptFile = "main.js"
		}
		files = append(files,
			plannedFile{
				relPath: filepath.Join("src", addonID, "behavior_packs", "manifest.json"),
				content: bpManifest,
			},
			plannedFile{
				relPath: filepath.Join("src", addonID, "behavior_packs", "scripts", scriptFile),
				content: renderStarterScript(name, lang),
			},
		)
	}

	if lang == "ts" {
		tsconfigBytes, err := renderTSConfig()
		if err != nil {
			return Result{}, fmt.Errorf("failed to render tsconfig.json: %w", err)
		}
		files = append(files, plannedFile{relPath: "tsconfig.json", content: tsconfigBytes})
	}

	pkgBytes, err := renderPackageJSON(sanitizeNpmName(name, addonID))
	if err != nil {
		return Result{}, fmt.Errorf("failed to render package.json: %w", err)
	}
	files = append(files,
		plannedFile{relPath: "package.json", content: pkgBytes},
		plannedFile{relPath: ".gitignore", content: renderGitignore()},
	)

	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		return Result{}, fmt.Errorf("failed to create target directory %q: %w", absTarget, err)
	}

	created := make([]string, 0, len(files))
	for _, f := range files {
		fullPath := filepath.Join(absTarget, f.relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return Result{}, fmt.Errorf("failed to create directory for %q: %w", f.relPath, err)
		}
		if err := os.WriteFile(fullPath, f.content, 0o644); err != nil {
			return Result{}, fmt.Errorf("failed to write %q: %w", f.relPath, err)
		}
		created = append(created, filepath.ToSlash(f.relPath))
	}

	gitInitialized := false
	if opts.GitInit {
		gitInitialized = maybeInitGit(absTarget)
	}

	return Result{
		TargetDir:      absTarget,
		AddonID:        addonID,
		CreatedFiles:   created,
		GitInitialized: gitInitialized,
	}, nil
}

func checkTargetDirectory(absTarget string, force bool) error {
	info, err := os.Stat(absTarget)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to inspect target directory %q: %w", absTarget, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target path %q already exists and is not a directory", absTarget)
	}
	if force {
		return nil
	}
	entries, err := os.ReadDir(absTarget)
	if err != nil {
		return fmt.Errorf("failed to read target directory %q: %w", absTarget, err)
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		return fmt.Errorf("target directory %q is not empty (use --force to overwrite)", absTarget)
	}
	return nil
}

func maybeInitGit(absTarget string) bool {
	if _, err := os.Stat(filepath.Join(absTarget, ".git")); err == nil {
		return false
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return false
	}
	cmd := exec.Command(gitBin, "init")
	cmd.Dir = absTarget
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

func validateExplicitAddonID(id string) error {
	if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) {
		return fmt.Errorf("invalid addon ID %q: must not be empty or have leading/trailing whitespace", id)
	}
	if id == "." || id == ".." || strings.ContainsAny(id, `/\`) || filepath.Base(id) != id || filepath.VolumeName(id) != "" {
		return fmt.Errorf("invalid addon ID %q: must be a single safe directory name", id)
	}
	if len(id) > maxAddonIDBytes {
		return fmt.Errorf("invalid addon ID %q: exceeds %d bytes", id, maxAddonIDBytes)
	}
	if strings.HasPrefix(id, ".") || strings.HasSuffix(id, ".") || strings.HasPrefix(id, "-") || strings.HasSuffix(id, "-") {
		return fmt.Errorf("invalid addon ID %q: must not start or end with '.' or '-'", id)
	}
	for _, r := range id {
		if !isSafeIDRune(r) {
			return fmt.Errorf("invalid addon ID %q: contains illegal character %q", id, r)
		}
	}
	if isWindowsReservedName(id) {
		return fmt.Errorf("invalid addon ID %q: Windows reserved device name", id)
	}
	return nil
}

func sanitizeAddonID(raw string) string {
	stripped := stripFormattingCodes(raw)
	var b strings.Builder
	b.Grow(len(stripped))
	lastHyphen := false
	for _, r := range stripped {
		if isSafeIDRune(r) {
			if r == '-' {
				if !lastHyphen {
					b.WriteRune('-')
					lastHyphen = true
				}
			} else {
				b.WriteRune(r)
				lastHyphen = false
			}
		} else if !lastHyphen {
			b.WriteRune('-')
			lastHyphen = true
		}
	}
	res := strings.Trim(b.String(), ".-")
	if len(res) > maxAddonIDBytes {
		res = truncateUTF8Bytes(res, maxAddonIDBytes)
		res = strings.Trim(res, ".-")
	}
	if res == "" || isWindowsReservedName(res) {
		return ""
	}
	return res
}

func sanitizeNpmName(name, fallbackID string) string {
	sanitize := func(s string) string {
		s = strings.ToLower(stripFormattingCodes(s))
		var b strings.Builder
		lastHyphen := false
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' {
				b.WriteRune(r)
				lastHyphen = false
			} else if !lastHyphen {
				b.WriteRune('-')
				lastHyphen = true
			}
		}
		res := strings.Trim(b.String(), ".-_")
		if len(res) > maxAddonIDBytes {
			res = strings.Trim(res[:maxAddonIDBytes], ".-_")
		}
		return res
	}
	if n := sanitize(name); n != "" {
		return n
	}
	if n := sanitize(fallbackID); n != "" {
		return n
	}
	return defaultAddonID
}

func stripFormattingCodes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	skipNext := false
	for _, r := range s {
		if skipNext {
			skipNext = false
			continue
		}
		if r == '§' {
			skipNext = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isSafeIDRune(r rune) bool {
	if unicode.IsControl(r) || unicode.IsSpace(r) {
		return false
	}
	switch r {
	case ':', '/', '\\', '*', '?', '"', '<', '>', '|':
		return false
	case '_', '-', '.':
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isWindowsReservedName(name string) bool {
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	lastValid := 0
	for i := range s {
		if i > maxBytes {
			break
		}
		lastValid = i
	}
	return s[:lastValid]
}
