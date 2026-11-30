package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("AZERMIND_OWNERSHIP_CLI") == "1" {
		os.Exit(run())
	}
	os.Exit(m.Run())
}

func TestDuplicateStartupPreservesState(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node fallback")
	}
	for _, owner := range []string{"Go", "Node"} {
		t.Run(owner, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "bridge")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join("..", "..", "..", "bridge")
			entries, err := os.ReadDir(src)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".js") {
					continue
				}
				b, err := os.ReadFile(filepath.Join(src, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, entry.Name()), b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			fixture := filepath.Join(root, "provider.cjs")
			code := `const fs=require('fs');fs.writeFileSync(process.env.MARKER,'ready');const stop=Date.now()+9000;const t=setInterval(()=>{if(fs.existsSync(process.env.RELEASE)||Date.now()>stop){clearInterval(t);console.log(JSON.stringify({type:'result',result:'test',session_id:'fixture'}))}},25);`
			if err := os.WriteFile(fixture, []byte(code), 0600); err != nil {
				t.Fatal(err)
			}
			addon := filepath.Join(root, "AddOns")
			if err := os.MkdirAll(filepath.Join(addon, "AzerMind"), 0700); err != nil {
				t.Fatal(err)
			}
			cfg := map[string]any{"addonDir": addon, "defaultCwd": root, "agent": "claude", "agents": map[string]any{"claude": map[string]any{"path": fixture}}, "slots": 1, "actMax": 1, "capture": map[string]bool{"enabled": false}, "gameTools": false}
			body, _ := json.Marshal(cfg)
			conf := filepath.Join(dir, "config.json")
			if err := os.WriteFile(conf, body, 0600); err != nil {
				t.Fatal(err)
			}
			marker, release := filepath.Join(root, "ready"), filepath.Join(root, "release")
			command := func(backend string, args ...string) *exec.Cmd {
				var cmd *exec.Cmd
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				t.Cleanup(cancel)
				if backend == "Go" {
					cmd = exec.CommandContext(ctx, os.Args[0], append([]string{"--config", conf}, args...)...)
				} else {
					cmd = exec.CommandContext(ctx, node, append([]string{filepath.Join(dir, "bridge.js")}, args...)...)
				}
				cmd.Env = append(os.Environ(), "AZERMIND_OWNERSHIP_CLI=1", "MARKER="+marker, "RELEASE="+release, "AZERMIND_PROJECT="+root)
				cmd.Dir = root
				return cmd
			}
			cmd := command(owner, "--inject", "hold")
			var log bytes.Buffer
			cmd.Stdout, cmd.Stderr = &log, &log
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = os.WriteFile(release, nil, 0600)
				if cmd.ProcessState == nil {
					cmd.Wait()
				}
			}()
			deadline := time.Now().Add(7 * time.Second)
			for {
				if _, err := os.Stat(marker); err == nil {
					break
				}
				if time.Now().After(deadline) {
					cmd.Process.Kill()
					cmd.Wait()
					t.Fatalf("owner did not start: %s", log.String())
				}
				time.Sleep(20 * time.Millisecond)
			}
			fingerprint := func() map[string][32]byte {
				out := map[string][32]byte{}
				for _, name := range []string{"state.json", "transcripts.json", "config.json", "bridge.log"} {
					if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
						out[name] = sha256.Sum256(b)
					}
				}
				return out
			}
			before := fingerprint()
			other := "Go"
			if owner == "Go" {
				other = "Node"
			}
			denied := command(other, "--once")
			output, err := denied.CombinedOutput()
			if err == nil || denied.ProcessState.ExitCode() != 2 || !strings.Contains(strings.ToLower(string(output)), "installation lock") {
				t.Fatalf("duplicate started: %v %s", err, output)
			}
			after := fingerprint()
			if len(before) != len(after) {
				t.Fatal("files created by failed start")
			}
			for name, sum := range before {
				if sum != after[name] {
					t.Fatalf("%s changed on failed start", name)
				}
			}
			if err := os.WriteFile(release, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("owner exit: %v %s", err, log.String())
			}
			if output, err := command(other, "--once").CombinedOutput(); err != nil {
				t.Fatalf("restart: %v %s", err, output)
			}
		})
	}
}
