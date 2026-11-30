package bridge

import (
	"os"
	"path/filepath"
)

// Published clients keep code in a versioned directory and settings in a
// stable directory. A source build continues to use the configured bridge dir.
func packagedDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "config.example.json")); err != nil {
		return ""
	}
	return dir
}

func CaptureDirectory(bridgeDir string) string {
	if dir := packagedDir(); dir != "" {
		return dir
	}
	return bridgeDir
}

func packagedPrimer(bridgeDir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if filepath.ToSlash(path) == "docs/WOW-ADDON-PRIMER.md" {
		if dir := packagedDir(); dir != "" {
			return filepath.Join(dir, "WOW-ADDON-PRIMER.md")
		}
	}
	return filepath.Join(filepath.Dir(bridgeDir), path)
}
