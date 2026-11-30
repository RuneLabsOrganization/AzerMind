package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

type CaptureConfig struct {
	Enabled        *bool  `json:"enabled"`
	ProcessName    string `json:"processName"`
	CellPx         int    `json:"cellPx"`
	CellsPerRow    int    `json:"cellsPerRow"`
	MaxRows        int    `json:"maxRows"`
	IntervalMs     int    `json:"intervalMs"`
	Python         string `json:"python"`
	WindowName     string `json:"windowName"`
	KeepComposited bool   `json:"keepComposited"`
}

// DiscoverSavedVariables resolves an unambiguous account after the first login.
// The game may create the returned file only on the next logout or UI reload.
func DiscoverSavedVariables(addonDir string) string {
	if addonDir == "" {
		return ""
	}
	base := filepath.Join(filepath.Dir(filepath.Dir(addonDir)), "WTF", "Account")
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	var account string
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "SavedVariables" {
			continue
		}
		if account != "" {
			return ""
		}
		account = entry.Name()
	}
	if account == "" {
		return ""
	}
	return filepath.Join(base, account, "SavedVariables", "AzerMind.lua")
}

// SavedVariables may contain the player's entire chat history. Read only when
// the game flushes a different file, and retry a transient read on the next poll.
type OutboxReader struct {
	file    string
	modTime time.Time
	size    int64
}

func (r *OutboxReader) Poll(file, addonDir string, submit func(protocol.Job)) {
	if file == "" {
		file = DiscoverSavedVariables(addonDir)
	}
	if file == "" {
		return
	}
	st, err := os.Stat(file)
	if err != nil || !st.Mode().IsRegular() || (r.file == file && r.modTime.Equal(st.ModTime()) && r.size == st.Size()) {
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	r.file, r.modTime, r.size = file, st.ModTime(), st.Size()
	if job, ok := protocol.ParseOutbox(string(b)); ok {
		submit(job)
	}
}
func RunCapture(ctx context.Context, cap CaptureConfig, bridgeDir, addonDir string, submit func(protocol.Job)) {
	if cap.Enabled != nil && !*cap.Enabled {
		return
	}
	assembler := protocol.NewAssembler()
	for ctx.Err() == nil {
		var program string
		var args []string
		common := []string{"--cell", strconv.Itoa(cap.CellPx), "--cells", strconv.Itoa(cap.CellsPerRow), "--max-rows", strconv.Itoa(cap.MaxRows), "--interval-ms", strconv.Itoa(cap.IntervalMs), "--process-name", cap.ProcessName}
		switch runtime.GOOS {
		case "windows":
			program = "powershell.exe"
			args = []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(bridgeDir, "capture.ps1"), "-Cell", strconv.Itoa(cap.CellPx), "-Cells", strconv.Itoa(cap.CellsPerRow), "-MaxRows", strconv.Itoa(cap.MaxRows), "-IntervalMs", strconv.Itoa(cap.IntervalMs), "-ProcessName", cap.ProcessName, "-ClientFolder", filepath.Base(filepath.Dir(filepath.Dir(addonDir)))}
		case "darwin":
			program = cap.Python
			args = append([]string{filepath.Join(bridgeDir, "capture_mac.py")}, common...)
			if cap.WindowName != "" {
				args = append(args, "--window-name", cap.WindowName)
			}
		case "linux":
			program = cap.Python
			args = append([]string{filepath.Join(bridgeDir, "capture_x11.py")}, common...)
			if cap.WindowName != "" {
				args = append(args, "--window-name", cap.WindowName)
			}
			if cap.KeepComposited {
				args = append(args, "--keep-composited")
			}
		default:
			return
		}
		cmd := exec.CommandContext(ctx, program, args...)
		stdout, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			scan := bufio.NewScanner(stdout)
			scan.Buffer(make([]byte, 16384), 131072)
			for scan.Scan() {
				var ev struct {
					ID    *int   `json:"id"`
					Text  string `json:"text"`
					Info  string `json:"info"`
					Warn  string `json:"warn"`
					Error string `json:"error"`
				}
				if json.Unmarshal(scan.Bytes(), &ev) != nil {
					continue
				}
				if ev.ID == nil {
					continue
				}
				if payload, ok := assembler.Add(ev.Text); ok {
					for _, job := range protocol.JobsFromStrip(*ev.ID, payload) {
						submit(job)
					}
				}
			}
			err = cmd.Wait()
		}
		if ctx.Err() != nil {
			return
		}
		fmt.Fprintln(os.Stderr, "capture helper stopped; restarting in five seconds")
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
