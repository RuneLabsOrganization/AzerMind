package agents

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type process interface {
	Close() error
	Wait() (int, error)
}

// Own all pipe ends explicitly. Waiting on a launcher before reading its output
// can deadlock, while draining first lets an orphan keep the stream open forever.
func runProcess(ctx context.Context, cmd *exec.Cmd, input string, consume func(io.Reader) error) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	in, send, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	defer send.Close()
	out, writeOut, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer out.Close()
	defer writeOut.Close()
	cmd.Stdin, cmd.Stdout = in, writeOut
	proc, err := startProcess(cmd)
	if err != nil {
		return 0, err
	}
	defer proc.Close()
	in.Close()
	writeOut.Close()
	go func() { _, _ = io.Copy(send, strings.NewReader(input)); send.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = proc.Close() })
	defer stop()
	parsed := make(chan error, 1)
	go func() {
		err := consume(out)
		if err != nil {
			_ = proc.Close()
		}
		parsed <- err
	}()
	code, err := proc.Wait()
	parseErr := <-parsed
	if ctx.Err() != nil {
		return code, ctx.Err()
	}
	if parseErr != nil {
		return code, parseErr
	}
	return code, err
}

type boundedBuffer struct {
	data  []byte
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if n >= b.limit {
		b.data = append(b.data[:0], p[n-b.limit:]...)
		return n, nil
	}
	if excess := len(b.data) + n - b.limit; excess > 0 {
		b.data = append(b.data[:0], b.data[excess:]...)
	}
	b.data = append(b.data, p...)
	return n, nil
}

// Probe runs discovery flags through exactly the launcher and lifetime handling
// used by chat. Never expose stderr, which can contain paths or credentials.
func Probe(ctx context.Context, id string, cfg Config, args ...string) ([]byte, error) {
	file, prefix, err := Resolve(id, cfg.Path)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(file, append(prefix, args...)...)
	var data []byte
	code, err := runProcess(ctx, cmd, "", func(r io.Reader) error {
		var err error
		data, err = io.ReadAll(io.LimitReader(r, 256*1024+1))
		if len(data) > 256*1024 {
			return fmt.Errorf("model catalog exceeds 256 KiB")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("model discovery exited with code %d", code)
	}
	return data, nil
}
