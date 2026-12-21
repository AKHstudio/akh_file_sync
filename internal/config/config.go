package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type fileConfig struct {
	SyncTargetDir string
	WorldDirName  string
}

type Config struct {
	// Path of the directory to be synchronized.
	//
	// default: "<os.UserConfigDir()>/Minecraft Bedrock/Users/Shared/games/com.mojang"
	// (on Windows: "%AppData%\\Minecraft Bedrock\\Users\\Shared\\games\\com.mojang")
	SyncTargetDir string
	// Directory name of world.
	//
	// default: "world"
	WorldDirName string

	RootDir  string
	SrcDir   string
	BuildDir string
	DistDir  string
	WorldDir string

	syncTargetDirErr error
}

// GetConfig loads configuration for the current working directory.
func GetConfig() (Config, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("failed to get current directory: %w", err)
	}

	return LoadConfig(currentDir)
}

// LoadConfig loads configuration for rootDir. A src/ directory is not mandatory.
func LoadConfig(rootDir string) (Config, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return Config{}, fmt.Errorf("failed to resolve root directory %q: %w", rootDir, err)
	}

	jsonConfig, syncDirErr, err := loadConfig(absRoot)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		SyncTargetDir:    jsonConfig.SyncTargetDir,
		WorldDirName:     jsonConfig.WorldDirName,
		RootDir:          absRoot,
		SrcDir:           filepath.Join(absRoot, "src"),
		BuildDir:         filepath.Join(absRoot, "build"),
		DistDir:          filepath.Join(absRoot, "dist"),
		WorldDir:         filepath.Join(absRoot, jsonConfig.WorldDirName),
		syncTargetDirErr: syncDirErr,
	}

	return cfg, nil
}

// ResolveSyncTargetDir returns the configured SyncTargetDir, or lazily resolves the
// OS default when omitted. Use this in commands that require a sync target directory
// (sync, async, watch) so commands like build still work in headless environments.
func (c Config) ResolveSyncTargetDir() (string, error) {
	if strings.TrimSpace(c.SyncTargetDir) != "" {
		return c.SyncTargetDir, nil
	}
	if c.syncTargetDirErr != nil {
		return "", fmt.Errorf("failed to determine default syncTargetDir (set syncTargetDir in %s): %w", configFile, c.syncTargetDirErr)
	}
	dir, err := defaultSyncTargetDir()
	if err != nil {
		return "", fmt.Errorf("failed to determine default syncTargetDir (set syncTargetDir in %s): %w", configFile, err)
	}
	return dir, nil
}

// ValidateSrcDir verifies that SrcDir exists and is a directory without swallowing stat errors.
func (c Config) ValidateSrcDir() error {
	info, err := os.Stat(c.SrcDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("missing src directory %q: %w", c.SrcDir, err)
		}
		return fmt.Errorf("failed to access src directory %q: %w", c.SrcDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("src path %q is not a directory", c.SrcDir)
	}
	return nil
}
