package addon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"
)

// ADDON_BASE_FILE_NAME is the standard manifest filename for Minecraft Bedrock packs.
const ADDON_BASE_FILE_NAME = "manifest.json"

// ShouldIgnoreDir reports whether a directory name should be skipped during addon discovery
// and pack file copying.
//
// Dot-prefixed directories (such as .git, .vscode, .github) are ignored, while "." and ".."
// are not. Common build/dependency directories (node_modules, build, dist) are also ignored.
func ShouldIgnoreDir(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "build", "dist":
		return true
	default:
		return false
	}
}

// ShouldIgnorePackFile reports whether a repository or development file name should be excluded
// when copying or packaging a flat-root addon pack.
func ShouldIgnorePackFile(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	lower := strings.ToLower(name)
	switch lower {
	case "license",
		"package.json",
		"package-lock.json",
		"pnpm-lock.yaml",
		"yarn.lock",
		"tsconfig.json",
		"go.mod",
		"go.sum":
		return true
	}
	if strings.HasSuffix(lower, ".md") {
		return true
	}
	if strings.HasPrefix(lower, "license.") ||
		strings.HasPrefix(lower, "akhsync.config.") ||
		strings.HasPrefix(lower, "eslint.config.") ||
		strings.HasPrefix(lower, "vitest.config.") {
		return true
	}
	if strings.HasPrefix(lower, "esbuild.") && strings.HasSuffix(lower, ".js") && len(lower) > len("esbuild.")+len(".js") {
		return true
	}
	return false
}

// SearchAddons recursively scans rootPath for Minecraft Bedrock behavior and resource packs,
// validates their manifests, and groups packs into Addons strictly by their undirected UUID
// dependency graph.
func SearchAddons(rootPath string) ([]Addon, error) {
	return SearchAddonsWithOptions(rootPath, SearchOptions{})
}

// SearchAddonsWithOptions recursively scans rootPath for Minecraft Bedrock behavior and
// resource packs with additional discovery options (such as custom ignored directories).
func SearchAddonsWithOptions(rootPath string, opts SearchOptions) ([]Addon, error) {
	if strings.TrimSpace(rootPath) == "" {
		return nil, fmt.Errorf("missing path %q: %w", rootPath, fs.ErrNotExist)
	}

	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path %q: %w", rootPath, err)
	}
	absRoot = filepath.Clean(absRoot)

	info, err := os.Stat(absRoot)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("missing path %q: %w", rootPath, err)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat %q: %w", rootPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", rootPath)
	}

	visited := newDirVisitSet()
	visited.hasOrAdd(absRoot, info)

	ignore := newDirIgnoreMatcher(opts.IgnoreDirs)
	var pendingLinks []string
	entries, err := scanAddonEntries(absRoot, absRoot, visited, ignore, &pendingLinks)
	if err != nil {
		return nil, err
	}

	// Process symlinks and junctions only after real directories have been walked so
	// canonical real pack paths always take precedence over aliases.
	for i := 0; i < len(pendingLinks); i++ {
		linkPath := pendingLinks[i]
		targetInfo, statErr := os.Stat(linkPath)
		if statErr != nil || !targetInfo.IsDir() {
			continue
		}
		realPath, evalErr := filepath.EvalSymlinks(linkPath)
		if evalErr != nil {
			realPath = linkPath
		}
		if ignore.matchesTarget(realPath, targetInfo) {
			continue
		}
		if visited.hasOrAdd(realPath, targetInfo) {
			continue
		}

		subFound, subErr := scanAddonEntries(absRoot, linkPath, visited, ignore, &pendingLinks)
		if subErr != nil {
			return nil, subErr
		}
		entries = append(entries, subFound...)
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("%w in %q", ErrNoAddonsFound, absRoot)
	}

	return groupAddonEntries(entries, absRoot)
}

type dirVisitSet struct {
	infos []fs.FileInfo
	keys  map[string]bool
}

func newDirVisitSet() *dirVisitSet {
	return &dirVisitSet{keys: make(map[string]bool)}
}

// hasOrAdd reports whether a directory has already been visited (using os.SameFile
// when statInfo is available so Windows NTFS junctions, symlinks, and 8.3 short paths
// all resolve to the same directory identity) and records it if not.
func (v *dirVisitSet) hasOrAdd(path string, statInfo fs.FileInfo) bool {
	if statInfo != nil {
		for _, prev := range v.infos {
			if os.SameFile(prev, statInfo) {
				return true
			}
		}
		v.infos = append(v.infos, statInfo)
		return false
	}
	key := canonicalVisitKey(path)
	if v.keys[key] {
		return true
	}
	v.keys[key] = true
	return false
}

type dirIgnoreMatcher struct {
	names    map[string]struct{}
	relPaths map[string]struct{}
	absPaths map[string]struct{}
	absInfos []fs.FileInfo
}

func newDirIgnoreMatcher(dirs []string) dirIgnoreMatcher {
	var m dirIgnoreMatcher
	for _, raw := range dirs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "." || trimmed == ".." {
			continue
		}
		if filepath.IsAbs(trimmed) {
			if m.absPaths == nil {
				m.absPaths = make(map[string]struct{})
			}
			cleaned := filepath.Clean(trimmed)
			m.absPaths[canonicalVisitKey(cleaned)] = struct{}{}
			if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
				m.absPaths[canonicalVisitKey(resolved)] = struct{}{}
			}
			if fi, err := os.Stat(cleaned); err == nil {
				m.absInfos = append(m.absInfos, fi)
			}
			continue
		}
		normalized := strings.Trim(strings.ReplaceAll(trimmed, `\`, "/"), "/")
		if normalized == "" || normalized == "." || normalized == ".." {
			continue
		}
		if strings.Contains(normalized, "/") {
			if m.relPaths == nil {
				m.relPaths = make(map[string]struct{})
			}
			cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(normalized)))
			m.relPaths[strings.ToLower(cleaned)] = struct{}{}
		} else {
			if m.names == nil {
				m.names = make(map[string]struct{})
			}
			m.names[strings.ToLower(normalized)] = struct{}{}
		}
	}
	return m
}

func (m dirIgnoreMatcher) matches(absRoot, subPath, name string) bool {
	if len(m.names) > 0 {
		if _, ok := m.names[strings.ToLower(name)]; ok {
			return true
		}
	}
	if len(m.relPaths) > 0 {
		if rel, err := filepath.Rel(absRoot, subPath); err == nil {
			key := strings.ToLower(filepath.ToSlash(filepath.Clean(rel)))
			if _, ok := m.relPaths[key]; ok {
				return true
			}
		}
	}
	return m.matchesAbs(subPath)
}

func (m dirIgnoreMatcher) matchesTarget(path string, targetInfo fs.FileInfo) bool {
	if m.matchesAbs(path) {
		return true
	}
	if targetInfo != nil {
		for _, prev := range m.absInfos {
			if os.SameFile(prev, targetInfo) {
				return true
			}
		}
	}
	return false
}

func (m dirIgnoreMatcher) matchesAbs(path string) bool {
	if len(m.absPaths) == 0 {
		return false
	}
	_, ok := m.absPaths[canonicalVisitKey(path)]
	return ok
}

func canonicalVisitKey(path string) string {
	cleaned := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

// isBedrockWorldDir reports whether dir looks like a Minecraft Bedrock world save
// directory (contains both a level.dat file and a db/ directory).
func isBedrockWorldDir(dir string, entries []fs.DirEntry) bool {
	var hasLevelDat, hasDBDir bool
	for _, e := range entries {
		name := e.Name()
		if !hasLevelDat && strings.EqualFold(name, "level.dat") {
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
		if hasLevelDat && hasDBDir {
			return true
		}
	}
	return false
}

func scanAddonEntries(absRoot, currentDir string, visited *dirVisitSet, ignore dirIgnoreMatcher, pendingLinks *[]string) ([]AddonEntry, error) {
	dirEntries, err := os.ReadDir(currentDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %q: %w", currentDir, err)
	}

	// Look for manifest.json (case-insensitive, preferring exact match if multiple exist on case-sensitive FS).
	manifestPath, err := findManifestFile(currentDir, dirEntries)
	if err != nil {
		return nil, err
	}
	hasSkippedManifest := false
	if manifestPath != "" {
		manifest, loadErr := LoadManifest(manifestPath)
		if loadErr != nil {
			// If a directory contains a non-Minecraft JSON file named manifest.json (e.g., a PWA web manifest),
			// skip it and continue searching subdirectories. Broken Minecraft manifests or invalid JSON still fail.
			if !errors.Is(loadErr, ErrInvalidManifest) || !isNonMinecraftJSON(manifestPath) {
				return nil, loadErr
			}
		} else {
			packType, skip, classErr := classifyPackType(manifest, manifestPath)
			if classErr != nil {
				return nil, classErr
			}
			if !skip {
				relPath, relErr := filepath.Rel(absRoot, currentDir)
				if relErr != nil {
					return nil, fmt.Errorf("failed to compute relative path for %q: %w", currentDir, relErr)
				}
				return []AddonEntry{{
					Dir:      currentDir,
					RelPath:  filepath.Clean(relPath),
					Manifest: manifest,
					Type:     packType,
				}}, nil
			}
			// Supported non-BP/RP pack types (e.g., world_template) are skipped as packs,
			// but subdirectories are still searched because world templates can contain BP/RP packs.
			hasSkippedManifest = true
		}
	}

	// Skip Bedrock world save directories (level.dat + db/ without a world_template manifest)
	// so installed packs inside world/behavior_packs or world/resource_packs are not treated as source addons.
	if !hasSkippedManifest && currentDir != absRoot && isBedrockWorldDir(currentDir, dirEntries) {
		return nil, nil
	}

	var found []AddonEntry
	for _, e := range dirEntries {
		if ShouldIgnoreDir(e.Name()) {
			continue
		}

		subPath := filepath.Join(currentDir, e.Name())
		if ignore.matches(absRoot, subPath, e.Name()) {
			continue
		}

		isLink := e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		if isLink {
			fi, statErr := os.Stat(subPath)
			if statErr != nil || !fi.IsDir() {
				continue
			}
			*pendingLinks = append(*pendingLinks, subPath)
			continue
		}
		if !e.IsDir() {
			continue
		}

		targetInfo, statErr := os.Stat(subPath)
		if statErr != nil {
			if errors.Is(statErr, fs.ErrNotExist) {
				continue
			}
			targetInfo = nil
		} else if !targetInfo.IsDir() {
			continue
		}

		realPath, evalErr := filepath.EvalSymlinks(subPath)
		if evalErr != nil {
			if errors.Is(evalErr, fs.ErrNotExist) {
				continue
			}
			realPath = subPath
		}
		if ignore.matchesTarget(realPath, targetInfo) {
			continue
		}

		if visited.hasOrAdd(realPath, targetInfo) {
			continue
		}

		subFound, subErr := scanAddonEntries(absRoot, subPath, visited, ignore, pendingLinks)
		if subErr != nil {
			return nil, subErr
		}
		found = append(found, subFound...)
	}

	return found, nil
}

func findManifestFile(dir string, entries []fs.DirEntry) (string, error) {
	var fallback string
	for _, e := range entries {
		if !strings.EqualFold(e.Name(), ADDON_BASE_FILE_NAME) {
			continue
		}
		candidate := filepath.Join(dir, e.Name())
		fi, err := os.Stat(candidate)
		if err != nil {
			return "", fmt.Errorf("failed to stat manifest file %q: %w", candidate, err)
		}
		if fi.IsDir() {
			continue
		}
		if !fi.Mode().IsRegular() {
			return "", fmt.Errorf("manifest path %q is not a regular file", candidate)
		}
		if e.Name() == ADDON_BASE_FILE_NAME {
			return candidate, nil
		}
		if fallback == "" {
			fallback = candidate
		}
	}
	return fallback, nil
}

// isNonMinecraftJSON reports whether manifestPath contains a non-empty JSON object
// that has none of the core Minecraft manifest top-level fields (format_version, header, modules).
// This allows web/PWA manifest.json files at repository roots to be skipped while still
// reporting errors on malformed or incomplete Minecraft manifests.
func isNonMinecraftJSON(manifestPath string) bool {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}
	data = bytes.TrimPrefix(data, utf8BOM)
	data = stripJSONComments(data)
	data = bytes.TrimSpace(data)

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || len(obj) == 0 {
		return false
	}
	for k := range obj {
		switch strings.ToLower(k) {
		case "format_version", "header", "modules":
			return false
		}
	}
	return true
}

func classifyPackType(manifest Manifest, manifestPath string) (packType PackType, skip bool, err error) {
	var hasBehavior, hasResource, hasSkipped bool
	for _, m := range manifest.Modules {
		switch strings.ToLower(strings.TrimSpace(m.Type)) {
		case "data", "script", "javascript", "client_data":
			hasBehavior = true
		case "resources":
			hasResource = true
		case "world_template", "skin_pack", "persona_piece":
			hasSkipped = true
		}
	}

	if (hasBehavior && hasResource) || (hasSkipped && (hasBehavior || hasResource)) {
		return "", false, fmt.Errorf("%w in %q", ErrMixedPackType, manifestPath)
	}
	if hasBehavior {
		return PackTypeBehavior, false, nil
	}
	if hasResource {
		return PackTypeResource, false, nil
	}
	if hasSkipped {
		return "", true, nil
	}
	return "", false, fmt.Errorf("missing recognized pack module type in %q: requires 'data', 'script', 'javascript', 'client_data', or 'resources'", manifestPath)
}

func groupAddonEntries(entries []AddonEntry, absRoot string) ([]Addon, error) {
	n := len(entries)
	uuids := make([]string, n)
	uuidToIdx := make(map[string]int, n)
	scriptEntries := make([]string, n)
	hasScripts := make([]bool, n)

	for i, e := range entries {
		uuid := normalizeUUID(e.Manifest.Header.UUID)
		if prevIdx, exists := uuidToIdx[uuid]; exists {
			return nil, fmt.Errorf("%w: %s (%q and %q)", ErrDuplicateUUID, uuid, entries[prevIdx].Dir, e.Dir)
		}
		uuids[i] = uuid
		uuidToIdx[uuid] = i

		if e.Type == PackTypeBehavior {
			entryPath, hasScript, err := e.Manifest.ScriptEntry()
			if err != nil {
				return nil, fmt.Errorf("invalid script module in %q: %w", e.Dir, err)
			}
			scriptEntries[i] = entryPath
			hasScripts[i] = hasScript
		}
	}

	// Build undirected dependency graph connected components via Disjoint Set Union.
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	for i, e := range entries {
		for _, dep := range e.Manifest.Dependencies {
			depUUID := normalizeUUID(dep.UUID)
			if depUUID == "" {
				continue
			}
			if j, ok := uuidToIdx[depUUID]; ok {
				union(i, j)
			}
		}
	}

	compMap := make(map[int][]int)
	var compRoots []int
	for i := range entries {
		root := find(i)
		if _, exists := compMap[root]; !exists {
			compRoots = append(compRoots, root)
		}
		compMap[root] = append(compMap[root], i)
	}

	addons := make([]Addon, 0, len(compRoots))
	for _, root := range compRoots {
		idxs := compMap[root]
		var a Addon
		for _, idx := range idxs {
			e := entries[idx]
			switch e.Type {
			case PackTypeBehavior:
				a.Behavior = append(a.Behavior, AddonBehavior{
					PackPath:    e.Dir,
					RelPath:     e.RelPath,
					HasScripts:  hasScripts[idx],
					ScriptEntry: scriptEntries[idx],
					UUID:        uuids[idx],
					Manifest:    e.Manifest,
				})
			case PackTypeResource:
				a.Resource = append(a.Resource, AddonResource{
					PackPath: e.Dir,
					RelPath:  e.RelPath,
					UUID:     uuids[idx],
					Manifest: e.Manifest,
				})
			}
		}

		sort.Slice(a.Behavior, func(i, j int) bool {
			return filepath.ToSlash(a.Behavior[i].RelPath) < filepath.ToSlash(a.Behavior[j].RelPath)
		})
		sort.Slice(a.Resource, func(i, j int) bool {
			return filepath.ToSlash(a.Resource[i].RelPath) < filepath.ToSlash(a.Resource[j].RelPath)
		})

		if len(a.Behavior) > 0 {
			a.Name = a.Behavior[0].Manifest.Header.Name
			a.Version = a.Behavior[0].Manifest.Header.Version
		} else if len(a.Resource) > 0 {
			a.Name = a.Resource[0].Manifest.Header.Name
			a.Version = a.Resource[0].Manifest.Header.Version
		}

		addons = append(addons, a)
	}

	sort.Slice(addons, func(i, j int) bool {
		return firstRelPath(addons[i]) < firstRelPath(addons[j])
	})

	usedIDs := make(map[string]struct{}, len(addons))
	for i := range addons {
		baseID := deriveAddonID(addons[i], absRoot)
		addons[i].ID = makeUniqueID(baseID, usedIDs)
	}

	return addons, nil
}

func normalizeUUID(u string) string {
	return strings.ToLower(strings.TrimSpace(u))
}

func firstRelPath(a Addon) string {
	if len(a.Behavior) > 0 {
		return filepath.ToSlash(a.Behavior[0].RelPath)
	}
	if len(a.Resource) > 0 {
		return filepath.ToSlash(a.Resource[0].RelPath)
	}
	return ""
}

func isGenericPackDirName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "behavior_packs",
		"behaviour_packs",
		"resource_packs",
		"behavior_pack",
		"behaviour_pack",
		"resource_pack",
		"bp",
		"rp",
		"packs",
		"src":
		return true
	default:
		return false
	}
}

func splitRelSegments(relPath string) []string {
	cleaned := filepath.ToSlash(filepath.Clean(relPath))
	if cleaned == "." || cleaned == "" {
		return nil
	}
	return strings.Split(cleaned, "/")
}

func deriveAddonID(a Addon, absRoot string) string {
	var repRelPath, repUUID string
	if len(a.Behavior) > 0 {
		repRelPath = a.Behavior[0].RelPath
		repUUID = a.Behavior[0].UUID
	} else if len(a.Resource) > 0 {
		repRelPath = a.Resource[0].RelPath
		repUUID = a.Resource[0].UUID
	}

	allRelPaths := make([]string, 0, len(a.Behavior)+len(a.Resource))
	for _, b := range a.Behavior {
		allRelPaths = append(allRelPaths, b.RelPath)
	}
	for _, r := range a.Resource {
		allRelPaths = append(allRelPaths, r.RelPath)
	}

	// 1. If all packs share a non-"." relative directory ancestor, use the deepest non-generic shared segment.
	if len(allRelPaths) > 1 {
		if shared := sharedNonGenericDir(allRelPaths); shared != "" {
			return sanitizeOrFallback(shared, a.Name, repUUID)
		}
	}

	// 2. Single flat-root pack (RelPath == "."): derive from absRoot basename, skipping generic names like "src".
	if len(allRelPaths) == 1 && filepath.Clean(repRelPath) == "." {
		if id := deriveFromRootDir(absRoot); id != "" {
			return id
		}
		return sanitizeOrFallback(a.Name, "", repUUID)
	}

	// 3. Representative pack's relative path segments (innermost non-generic segment first).
	if segs := splitRelSegments(repRelPath); len(segs) > 0 {
		for i := len(segs) - 1; i >= 0; i-- {
			if isGenericPackDirName(segs[i]) {
				continue
			}
			return sanitizeOrFallback(segs[i], a.Name, repUUID)
		}
	}

	// All relative segments were generic (e.g., "behavior_packs" directly under root):
	// fall back to the root directory name, then sanitized manifest Name, then short UUID.
	if id := deriveFromRootDir(absRoot); id != "" {
		return id
	}
	return sanitizeOrFallback(a.Name, "", repUUID)
}

func sanitizeOrFallback(primary, secondary, uuid string) string {
	if id := sanitizeAddonID(primary); id != "" {
		return id
	}
	if secondary != "" {
		if id := sanitizeAddonID(secondary); id != "" {
			return id
		}
	}
	return shortUUID(uuid)
}

func sharedNonGenericDir(relPaths []string) string {
	var common []string
	for i, rp := range relPaths {
		segs := splitRelSegments(rp)
		if len(segs) == 0 {
			return ""
		}
		if i == 0 {
			common = append([]string(nil), segs...)
			continue
		}
		limit := len(common)
		if len(segs) < limit {
			limit = len(segs)
		}
		matchLen := 0
		for matchLen < limit && common[matchLen] == segs[matchLen] {
			matchLen++
		}
		common = common[:matchLen]
		if len(common) == 0 {
			return ""
		}
	}
	for i := len(common) - 1; i >= 0; i-- {
		if !isGenericPackDirName(common[i]) {
			return common[i]
		}
	}
	return ""
}

const maxAddonIDBytes = 128

func deriveFromRootDir(absRoot string) string {
	cur := filepath.Clean(absRoot)
	for {
		base := filepath.Base(cur)
		if !isUsableDirBase(base) {
			return ""
		}
		if !isGenericPackDirName(base) {
			return sanitizeAddonID(base)
		}
		parentDir := filepath.Dir(cur)
		if parentDir == cur {
			return ""
		}
		cur = parentDir
	}
}

func isUsableDirBase(base string) bool {
	return base != "" && base != "." && base != ".." && base != "/" && base != string(filepath.Separator)
}

// sanitizeAddonID strips Minecraft formatting codes (§x), replaces whitespace, symbols,
// control characters, and Windows-illegal filename characters with '-', collapses repeated
// hyphens, trims leading/trailing dots and hyphens, caps UTF-8 byte length to
// maxAddonIDBytes on a rune boundary, and rejects Windows reserved device names.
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
		} else {
			if !lastHyphen {
				b.WriteRune('-')
				lastHyphen = true
			}
		}
	}

	result := strings.Trim(b.String(), ".-")
	if len(result) > maxAddonIDBytes {
		result = truncateUTF8Bytes(result, maxAddonIDBytes)
		result = strings.Trim(result, ".-")
	}
	if result == "" || isWindowsReservedName(result) {
		return ""
	}
	return result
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
	if dotIdx := strings.IndexByte(base, '.'); dotIdx >= 0 {
		base = base[:dotIdx]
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

func shortUUID(uuid string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(uuid)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			if b.Len() == 8 {
				break
			}
		}
	}
	res := b.String()
	if res == "" {
		return "addon"
	}
	if isWindowsReservedName(res) {
		return "addon-" + res
	}
	return res
}

func makeUniqueID(base string, used map[string]struct{}) string {
	if _, exists := used[strings.ToLower(base)]; !exists {
		used[strings.ToLower(base)] = struct{}{}
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		key := strings.ToLower(candidate)
		if _, exists := used[key]; !exists {
			used[key] = struct{}{}
			return candidate
		}
	}
}
