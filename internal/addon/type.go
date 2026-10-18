package addon

type AddonEntry struct {
	Dir      string
	Manifest Manifest
	Type     string
}

type Addon struct {
	Name     string
	Version  string
	Behavior []AddonBehavior
	Resource []AddonResource
}

type AddonBehavior struct {
	PackPath   string
	HasScripts bool
	UUID       string
	Manifest   Manifest
}

type AddonResource struct {
	PackPath string
	UUID     string
	Manifest Manifest
}
