// SPDX-License-Identifier: Apache-2.0

package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Paths are the directories Flowi keeps its own files in.
type Paths struct {
	ConfigDir string
}

// DiscoverPaths returns FLOWI_CONFIG_DIR if set, otherwise
// os.UserConfigDir()/flowi.
func DiscoverPaths(environ []string) (Paths, error) {
	if dir := lookupEnv(environ, "FLOWI_CONFIG_DIR"); dir != "" {
		return Paths{ConfigDir: dir}, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("finding user config directory (set FLOWI_CONFIG_DIR to override): %w", err)
	}
	return Paths{ConfigDir: filepath.Join(base, "flowi")}, nil
}

// UserDataDir returns the folder a freedesktop desktop keeps a user's data in: $XDG_DATA_HOME when it is an absolute path,
// else ~/.local/share. It is "" when there is no home folder. The system's trash lives under it on Linux.
// It is here because environment variables are read only in this package.
func UserDataDir() string {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" && filepath.IsAbs(x) {
		return x
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

// Editor returns the user's editor command: $VISUAL, then $EDITOR, then
// a platform default.
func Editor(environ []string) string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if v := lookupEnv(environ, name); v != "" {
			return v
		}
	}
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "vi"
}
