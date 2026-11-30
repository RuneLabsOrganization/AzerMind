package ownership

import (
	"bufio"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise both runtime implementations on the same real OS kernel. The child
// runs the reservation only, without starting discovery or touching a game.
func TestNodeGoMutualExclusion(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node runtime unavailable")
	}
	dir := t.TempDir()
	script, _ := filepath.Abs("../../../bridge/ownership.js")
	run := func(hold bool) *exec.Cmd {
		code := "require(process.argv[1]).reserve(process.argv[2]).then(s=>{console.log('acquired');"
		if hold {
			code += "process.stdin.resume();process.stdin.on('end',()=>s.close());"
		} else {
			code += "s.close();"
		}
		code += "},e=>{console.error(e.message);process.exitCode=2});"
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		t.Cleanup(cancel)
		return exec.CommandContext(ctx, node, "-e", code, script, dir)
	}
	goOwner, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	output, err := run(false).CombinedOutput()
	goOwner.Close()
	if err == nil || !strings.Contains(string(output), "installation lock") {
		t.Fatalf("Go owner not respected: %v %s", err, output)
	}
	nodeOwner := run(true)
	stdout, _ := nodeOwner.StdoutPipe()
	control, _ := nodeOwner.StdinPipe()
	if err := nodeOwner.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close(); nodeOwner.Process.Kill() })
	if ready, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || !strings.Contains(ready, "acquired") {
		t.Fatalf("not ready: %q %v", ready, err)
	}
	if lock, err := Acquire(dir); err == nil {
		lock.Close()
		t.Fatal("Node owner not respected")
	}
	control.Close()
	if err := nodeOwner.Wait(); err != nil {
		t.Fatal(err)
	}
	after, err := Acquire(dir)
	if err != nil {
		t.Fatalf("reacquire: %v", err)
	}
	after.Close()
}
