package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Exercise npm shim resolution as data, including the native package layout.
func TestShimChoosesProviderWithoutShell(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("needs Node executable")
	}
	dir := t.TempDir()
	launcher := filepath.Join(dir, "node_modules", "@openai", "codex", "bin", "codex.js")
	if err := os.MkdirAll(filepath.Dir(launcher), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte("// test"), 0600); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "codex.cmd")
	if err := os.WriteFile(shim, []byte(`"%dp0%\node.exe" "%dp0%\node_modules\@openai\codex\bin\codex.js" %*`), 0600); err != nil {
		t.Fatal(err)
	}
	_, prefix, err := Resolve("codex", shim)
	if err != nil || len(prefix) != 1 || prefix[0] != launcher {
		t.Fatal(prefix, err)
	}
	arch, triple := "x64", "x86_64-pc-windows-msvc"
	if runtime.GOARCH == "arm64" {
		arch, triple = "arm64", "aarch64-pc-windows-msvc"
	}
	native := filepath.Join(dir, "node_modules", "@openai", "codex-win32-"+arch, "vendor", triple, "bin", "codex.exe")
	if err := os.MkdirAll(filepath.Dir(native), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(native, nil, 0600); err != nil {
		t.Fatal(err)
	}
	file, prefix, err := Resolve("codex", shim)
	if err != nil || len(prefix) != 0 || file != native {
		t.Fatal(file, prefix, err)
	}
}
