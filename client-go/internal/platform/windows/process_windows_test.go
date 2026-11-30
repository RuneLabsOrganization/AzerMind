//go:build windows

package windows

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func helper(mode, path string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcessHelper$", "--", mode, path)
	cmd.Env = append(os.Environ(), "AZERMIND_TEST_HELPER=1")
	return cmd
}
func TestProcessHelper(t *testing.T) {
	if os.Getenv("AZERMIND_TEST_HELPER") != "1" {
		return
	}
	args := os.Args[len(os.Args)-2:]
	switch args[0] {
	case "streams":
		fmt.Fprint(os.Stdout, "stdout:"+os.Getenv("AZERMIND_VALUE"))
		fmt.Fprint(os.Stderr, "stderr:"+args[1])
	case "exit":
		os.Exit(2)
	case "tree":
		cmd := helper("leaf", args[1])
		if err := cmd.Start(); err != nil {
			os.Exit(8)
		}
		if err := os.WriteFile(args[1], []byte(strconv.Itoa(cmd.Process.Pid)), 0600); err != nil {
			os.Exit(9)
		}
		time.Sleep(time.Hour)
	case "leaf":
		time.Sleep(time.Hour)
	}
	os.Exit(0)
}
func TestStreamsUnicodeEnvironmentAndArguments(t *testing.T) {
	cmd := helper("streams", `caminho com espaços\"終`)
	cmd.Env = append(cmd.Env, "AZERMIND_VALUE=old", "azermind_value=ação終")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	p, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	code, err := p.Wait()
	if err != nil || code != 0 {
		t.Fatalf("exit=%d err=%v", code, err)
	}
	for _, want := range []string{"stdout:ação終", `stderr:caminho com espaços\"終`} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q in %q", want, output.String())
		}
	}
}
func TestPresenceAllowsMultipleConfigurations(t *testing.T) {
	first, err := Presence()
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := Presence()
	if err != nil {
		t.Fatal(err)
	}
	second()
}
func TestExitCodeAndJobCleanup(t *testing.T) {
	p, err := Start(helper("exit", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	code, err := p.Wait()
	if err != nil || code != 2 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}
func TestLaunchFailure(t *testing.T) {
	if _, err := Start(exec.Command(filepath.Join(t.TempDir(), "missing.exe"))); err == nil {
		t.Fatal("missing executable started")
	}
}
func TestCloseKillsDescendants(t *testing.T) {
	file := filepath.Join(t.TempDir(), "child pid.txt")
	p, err := Start(helper("tree", file))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var data []byte
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err = os.ReadFile(file)
		if err == nil && len(data) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatal("child did not start")
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatal(err)
	}
	// Hold the process handle before shutdown so PID reuse cannot confuse the test.
	child, err := syscall.OpenProcess(0x00100000, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(child)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := syscall.WaitForSingleObject(child, 5000)
	if err != nil || result != syscall.WAIT_OBJECT_0 {
		t.Fatalf("descendant survived: result=%d err=%v", result, err)
	}
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
}
func TestLockRejectsDuplicateAndReleases(t *testing.T) {
	name := fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano())
	release, err := Lock(name)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(name); err == nil {
		other()
		release()
		t.Fatal("duplicate accepted")
	}
	release()
	again, err := Lock(name)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
