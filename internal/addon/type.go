package addon

type AddonEntry struct {
	Dir      string
	Manifest Manifest
	Type     string
}

type Addon struct {
	Name     string
	Version  string
	Behavior []struct {
		Has        bool
		HasScripts bool
		PackPath   string
		UUID       string
		Manifest   Manifest
	}
	Resource []struct {
		Has      bool
		PackPath string
		UUID     string
		Manifest Manifest
	}
}
