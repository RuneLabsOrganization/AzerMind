package agents

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var shimTarget = regexp.MustCompile(`(?i)"%~?dp0%?[\\/]([^"]+)"`)

func regular(path string) bool { st, err := os.Stat(path); return err == nil && st.Mode().IsRegular() }
func fromPath(id, path string) (string, []string, error) {
	resolved, err := exec.LookPath(path)
	// A configured script or npm shim does not need to be executable by itself.
	if err != nil && !regular(path) {
		return "", nil, err
	}
	if err != nil {
		resolved = path
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", nil, err
	}
	switch ext := strings.ToLower(filepath.Ext(resolved)); ext {
	case ".cmd", ".bat":
		source, err := os.ReadFile(resolved)
		if err != nil {
			return "", nil, err
		}
		for _, m := range shimTarget.FindAllStringSubmatch(string(source), -1) {
			candidate := filepath.Join(filepath.Dir(resolved), filepath.FromSlash(strings.ReplaceAll(m[1], "\\", "/")))
			if strings.EqualFold(filepath.Base(candidate), "node.exe") || !regular(candidate) {
				continue
			}
			pkg := filepath.Dir(filepath.Dir(candidate))
			arch, triple := "x64", "x86_64-pc-windows-msvc"
			if runtime.GOARCH == "arm64" {
				arch, triple = "arm64", "aarch64-pc-windows-msvc"
			}
			var native []string
			switch id {
			case "codex":
				native = []string{filepath.Join(filepath.Dir(pkg), "codex-win32-"+arch, "vendor", triple, "bin", "codex.exe"), filepath.Join(pkg, "vendor", triple, "bin", "codex.exe"), filepath.Join(pkg, "vendor", triple, "codex", "codex.exe")}
			case "grok":
				native = []string{filepath.Join(filepath.Dir(pkg), "grok-win32-"+arch, "bin", "grok.exe")}
			}
			for _, exe := range native {
				if regular(exe) {
					return exe, nil, nil
				}
			}
			if strings.EqualFold(filepath.Ext(candidate), ".exe") {
				return candidate, nil, nil
			}
			js, err := exec.LookPath("node")
			return js, []string{candidate}, err
		}
		return "", nil, fmt.Errorf("unsupported npm shim for %s; configure its native executable or JavaScript launcher", id)
	case ".js", ".cjs", ".mjs":
		js, err := exec.LookPath("node")
		return js, []string{resolved}, err
	}
	return resolved, nil, nil
}

// Resolve never evaluates a shell launcher or interpolates a prompt into shell code.
func Resolve(id, configured string) (string, []string, error) {
	if configured != "" {
		return fromPath(id, configured)
	}
	if id == "codex" && os.Getenv("CODEX_BIN") != "" {
		if exe, pre, err := fromPath(id, os.Getenv("CODEX_BIN")); err == nil {
			return exe, pre, nil
		}
	}
	home, _ := os.UserHomeDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	var candidate string
	switch id {
	case "claude":
		candidate = filepath.Join(home, ".local", "bin", "claude"+suffix)
	case "grok":
		g := os.Getenv("GROK_HOME")
		if g == "" {
			g = filepath.Join(home, ".grok")
		}
		candidate = filepath.Join(g, "bin", "grok"+suffix)
	case "agy":
		if base := os.Getenv("LOCALAPPDATA"); base != "" && runtime.GOOS == "windows" {
			candidate = filepath.Join(base, "agy", "bin", "agy.exe")
		}
	}
	if candidate != "" && regular(candidate) {
		return fromPath(id, candidate)
	}
	if runtime.GOOS == "windows" {
		if native, err := exec.LookPath(id + ".exe"); err == nil {
			return fromPath(id, native)
		}
		if shim, err := exec.LookPath(id + ".cmd"); err == nil {
			return fromPath(id, shim)
		}
		if base := os.Getenv("APPDATA"); base != "" {
			shim := filepath.Join(base, "npm", id+".cmd")
			if regular(shim) {
				return fromPath(id, shim)
			}
		}
	}
	return fromPath(id, id)
}
