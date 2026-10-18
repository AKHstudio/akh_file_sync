package addon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const ADDON_BASE_FILE_NAME = "manifest.json"

var addonTypeMap = map[string]string{
	"data":      "behavior",
	"script":    "behavior",
	"resources": "resource",
}

func findAddonDirs(targetPath string) ([]string, error) {
	var foundDirs []string

	entries, err := os.ReadDir(targetPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %q: %w", targetPath, err)
	}
	// check exist manifest.json
	for _, e := range entries {
		if !e.IsDir() && e.Name() == ADDON_BASE_FILE_NAME {
			foundDirs := append(foundDirs, targetPath)
			return foundDirs, nil
		}
	}

	// if not exist manifest.json
	for _, e := range entries {
		if e.IsDir() {
			subPath := filepath.Join(targetPath, e.Name())
			subFound, err := findAddonDirs(subPath)
			if err != nil {
				return nil, err
			}
			foundDirs = append(foundDirs, subFound...)
		}
	}

	return foundDirs, nil
}

func createAddonEntries(addonDirs []string) ([]AddonEntry, error) {
	var addonEntries []AddonEntry

	for _, a := range addonDirs {
		manifestPath := filepath.Join(a, ADDON_BASE_FILE_NAME)
		manifest, err := LoadManifest(manifestPath)
		if err != nil {
			return nil, err
		}

		var flag string
		// pack flag
		for _, m := range manifest.Modules {
			if addonTypeMap[m.Type] != "" {
				flag = addonTypeMap[m.Type]
				break
			}
		}
		if flag == "" {
			return nil, fmt.Errorf("missing addon type from (%q). requires type ('data','script' or 'resources') in manifest.modules", manifestPath)
		}

		addonEntries = append(addonEntries, AddonEntry{Dir: a, Manifest: manifest, Type: flag})
	}

	return addonEntries, nil
}

func hasScript(manifest Manifest) bool {
	for _, m := range manifest.Modules {
		if m.Type == "script" {
			return true
		}
	}

	return false
}

func (a *Addon) addPack(e AddonEntry) {
	if e.Type == "resource" {
		a.Resource = append(a.Resource, AddonResource{PackPath: e.Dir, UUID: e.Manifest.Header.UUID, Manifest: e.Manifest})
	} else {
		a.Behavior = append(a.Behavior, AddonBehavior{PackPath: e.Dir, HasScripts: hasScript(e.Manifest), UUID: e.Manifest.Header.UUID, Manifest: e.Manifest})
	}
}

func SearchAddons(rootPath string) ([]Addon, error) {
	if info, err := os.Stat(rootPath); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("missing path %q: %w", rootPath, err)
	} else if err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", rootPath)
	}

	addonDirs, err := findAddonDirs(rootPath)
	if err != nil {
		return nil, err
	}
	if len(addonDirs) == 0 {
		return nil, fmt.Errorf("missing addon directory %q", rootPath)
	}

	addonEntries, err := createAddonEntries(addonDirs)
	if err != nil {
		return nil, err
	}

	byUUID := make(map[string]int, len(addonEntries))
	for i, e := range addonEntries {
		byUUID[e.Manifest.Header.UUID] = i
	}
	used := make([]bool, len(addonEntries))

	var order []int
	for i, e := range addonEntries {
		if e.Type != "resource" {
			order = append(order, i)
		}
	}
	for i, e := range addonEntries {
		if e.Type == "resource" {
			order = append(order, i)
		}
	}

	var addons []Addon
	for _, i := range order {
		if used[i] {
			continue
		}
		used[i] = true
		entry := addonEntries[i]
		addon := Addon{Name: entry.Manifest.Header.Name, Version: entry.Manifest.Header.Version}
		addon.addPack(entry)

		for _, d := range entry.Manifest.Dependencies {
			if d.UUID == "" {
				continue
			}
			if j, ok := byUUID[d.UUID]; ok && !used[j] {
				used[j] = true
				addon.addPack(addonEntries[j])
			}
		}
		addons = append(addons, addon)
	}

	return addons, nil
}
