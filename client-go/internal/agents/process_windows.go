package agents

import (
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/platform/windows"
	"os/exec"
)

func startProcess(cmd *exec.Cmd) (process, error) { return windows.Start(cmd) }
