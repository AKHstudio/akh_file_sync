package addon

import "errors"

var (
	// ErrNoAddonsFound is returned when no valid behavior or resource packs are found under the root path.
	ErrNoAddonsFound = errors.New("no addons found")
	// ErrDuplicateUUID is returned when two or more discovered packs share the same header UUID.
	ErrDuplicateUUID = errors.New("duplicate pack uuid")
	// ErrMixedPackType is returned when a manifest combines incompatible pack module types.
	ErrMixedPackType = errors.New("mixed pack types in manifest")
)

// PackType identifies the category of a discovered Minecraft Bedrock pack.
type PackType string

const (
	// PackTypeBehavior represents a behavior pack (data and/or script modules).
	PackTypeBehavior PackType = "behavior"
	// PackTypeResource represents a resource pack (resources module).
	PackTypeResource PackType = "resource"
)

// PackFilter selects which pack types downstream commands operate on.
type PackFilter string

const (
	// FilterAll selects both behavior and resource packs.
	FilterAll PackFilter = "all"
	// FilterBehavior selects only behavior packs.
	FilterBehavior PackFilter = "behavior"
	// FilterResource selects only resource packs.
	FilterResource PackFilter = "resource"
)

// SearchOptions configures optional behavior for addon discovery.
type SearchOptions struct {
	// IgnoreDirs lists additional directory names, root-relative paths, or
	// absolute paths to skip during scanning (matched case-insensitively).
	IgnoreDirs []string
}

// AddonEntry represents a single discovered pack directory and its parsed manifest prior to grouping.
type AddonEntry struct {
	Dir      string
	RelPath  string
	Manifest Manifest
	Type     PackType
}

// Addon represents a logical addon consisting of one or more packs linked by UUID dependencies.
type Addon struct {
	ID       string
	Name     string
	Version  Version
	Behavior []AddonBehavior
	Resource []AddonResource
}

// AddonBehavior represents a discovered behavior pack belonging to an Addon.
type AddonBehavior struct {
	PackPath    string
	RelPath     string
	HasScripts  bool
	ScriptEntry string
	UUID        string
	Manifest    Manifest
}

// AddonResource represents a discovered resource pack belonging to an Addon.
type AddonResource struct {
	PackPath string
	RelPath  string
	UUID     string
	Manifest Manifest
}

// HasBehavior reports whether the addon contains at least one behavior pack.
func (a Addon) HasBehavior() bool {
	return len(a.Behavior) > 0
}

// HasResource reports whether the addon contains at least one resource pack.
func (a Addon) HasResource() bool {
	return len(a.Resource) > 0
}

// PackPaths returns all pack directory paths belonging to the addon,
// with behavior packs listed before resource packs.
func (a Addon) PackPaths() []string {
	paths := make([]string, 0, len(a.Behavior)+len(a.Resource))
	for _, b := range a.Behavior {
		paths = append(paths, b.PackPath)
	}
	for _, r := range a.Resource {
		paths = append(paths, r.PackPath)
	}
	return paths
}
