//go:build windows

// Package windows owns child process lifetimes using documented Windows APIs.
package windows

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var createJob = kernel.NewProc("CreateJobObjectW")
var setJob = kernel.NewProc("SetInformationJobObject")
var initAttributes = kernel.NewProc("InitializeProcThreadAttributeList")
var updateAttribute = kernel.NewProc("UpdateProcThreadAttribute")
var deleteAttributes = kernel.NewProc("DeleteProcThreadAttributeList")

type basicLimits struct {
	ProcessTime, JobTime   int64
	Flags                  uint32
	MinWorking, MaxWorking uintptr
	Active                 uint32
	Affinity               uintptr
	Priority, Scheduling   uint32
}
type ioCounters struct{ ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes uint64 }
type extendedLimits struct {
	Basic                                          basicLimits
	IO                                             ioCounters
	ProcessMemory, JobMemory, PeakProcess, PeakJob uintptr
}
type startupInfoEx struct {
	syscall.StartupInfo
	Attributes uintptr
}

type Process struct {
	PID       int
	process   syscall.Handle
	job       syscall.Handle
	mu        sync.Mutex
	control   io.WriteCloser
	outputs   []*os.File
	copies    sync.WaitGroup
	copyDone  chan struct{}
	waitDelay time.Duration
	waitOnce  sync.Once
	code      int
	waitErr   error
	copyErr   error
}

func StartControlled(cmd *exec.Cmd) (*Process, error) {
	if cmd.Stdin != nil {
		return nil, fmt.Errorf("control channel requires unassigned stdin")
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = reader
	p, err := Start(cmd)
	reader.Close()
	if err != nil {
		writer.Close()
		return nil, err
	}
	p.control = writer
	return p, nil
}
func (p *Process) RequestStop() error {
	if p.control == nil {
		return fmt.Errorf("process has no control channel")
	}
	_, err := io.WriteString(p.control, "{\"version\":1,\"command\":\"stop\"}\n")
	return err
}

// Start consumes Cmd as a launch specification, not through Cmd.Start/Wait.
// JOB_LIST attaches the owned job during CreateProcess itself (Windows 10+).
// Child threads run normally; there is no suspension, thread enumeration or
// reopening of threads, and no unowned interval before job assignment.
func Start(cmd *exec.Cmd) (*Process, error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	if !filepath.IsAbs(cmd.Path) {
		return nil, fmt.Errorf("child executable must be absolute")
	}
	if cmd.SysProcAttr != nil {
		return nil, fmt.Errorf("process attributes are owned by the supervisor")
	}
	p := &Process{copyDone: make(chan struct{}), waitDelay: cmd.WaitDelay}
	if p.waitDelay <= 0 {
		p.waitDelay = time.Second
	}
	h, _, err := createJob.Call(0, 0)
	if h == 0 {
		return nil, fmt.Errorf("create job: %w", err)
	}
	p.job = syscall.Handle(h)
	fail := func(err error) (*Process, error) {
		p.Close()
		for _, r := range p.outputs {
			r.Close()
		}
		return nil, err
	}
	limits := extendedLimits{}
	limits.Basic.Flags = 0x2000 // KILL_ON_JOB_CLOSE
	ok, _, err := setJob.Call(h, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		return fail(fmt.Errorf("set job: %w", err))
	}
	streams := &stdio{owner: p}
	defer streams.closeInherited()
	input, err := streams.input(cmd.Stdin)
	if err != nil {
		return fail(err)
	}
	output, err := streams.output(cmd.Stdout)
	if err != nil {
		return fail(err)
	}
	stderr, err := streams.output(cmd.Stderr)
	if err != nil {
		return fail(err)
	}
	handles := []syscall.Handle{input, output, stderr}
	var size uintptr
	initAttributes.Call(0, 2, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return fail(fmt.Errorf("Windows process attributes unavailable"))
	}
	attributes := make([]byte, size)
	list := uintptr(unsafe.Pointer(&attributes[0]))
	ok, _, err = initAttributes.Call(list, 2, 0, uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return fail(err)
	}
	defer func() {
		deleteAttributes.Call(list)
		runtime.KeepAlive(attributes)
		runtime.KeepAlive(handles)
		runtime.KeepAlive(p)
	}()
	ok, _, err = updateAttribute.Call(list, 0, 0x2000D, uintptr(unsafe.Pointer(&p.job)), unsafe.Sizeof(p.job), 0, 0) // JOB_LIST
	if ok == 0 {
		return fail(fmt.Errorf("attach job at creation: %w", err))
	}
	ok, _, err = updateAttribute.Call(list, 0, 0x20002, uintptr(unsafe.Pointer(&handles[0])), uintptr(len(handles))*unsafe.Sizeof(handles[0]), 0, 0) // HANDLE_LIST
	if ok == 0 {
		return fail(err)
	}
	info := startupInfoEx{Attributes: list}
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = 0x100
	info.StdInput = input
	info.StdOutput = output
	info.StdErr = stderr
	app, err := syscall.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return fail(err)
	}
	args := cmd.Args
	if len(args) == 0 {
		args = []string{cmd.Path}
	}
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = syscall.EscapeArg(arg)
	}
	line, err := syscall.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return fail(err)
	}
	var cwd *uint16
	if cmd.Dir != "" {
		cwd, err = syscall.UTF16PtrFromString(cmd.Dir)
		if err != nil {
			return fail(err)
		}
	}
	env, err := environmentBlock(cmd.Env)
	if err != nil {
		return fail(err)
	}
	var created syscall.ProcessInformation
	err = syscall.CreateProcess(app, line, nil, nil, true, 0x80000|0x400|0x08000000, &env[0], cwd, &info.StartupInfo, &created)
	runtime.KeepAlive(env)
	if err != nil {
		return fail(err)
	}
	syscall.CloseHandle(created.Thread) // creation handle, never opened again
	p.PID = int(created.ProcessId)
	p.process = created.Process
	streams.closeInherited()
	for _, copyOutput := range streams.copiers {
		p.copies.Add(1)
		go func(copyOutput func()) { defer p.copies.Done(); copyOutput() }(copyOutput)
	}
	go func() { p.copies.Wait(); close(p.copyDone) }()
	return p, nil
}

func (p *Process) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job == 0 {
		return nil
	}
	err := syscall.CloseHandle(p.job)
	if err == nil {
		p.job = 0
	}
	return err
}
func (p *Process) Wait() (int, error) {
	p.waitOnce.Do(func() {
		_, p.waitErr = syscall.WaitForSingleObject(p.process, syscall.INFINITE)
		var code uint32
		if p.waitErr == nil {
			p.waitErr = syscall.GetExitCodeProcess(p.process, &code)
		}
		p.code = int(code)
		// Close the job before draining streams: surviving descendants must not keep
		// inherited stdout/stderr open after the bridge itself has exited.
		if err := p.Close(); p.waitErr == nil && err != nil {
			p.waitErr = err
		}
		timer := time.NewTimer(p.waitDelay)
		select {
		case <-p.copyDone:
		case <-timer.C:
			for _, r := range p.outputs {
				r.Close()
			}
			<-p.copyDone
			if p.waitErr == nil {
				p.waitErr = exec.ErrWaitDelay
			}
		}
		timer.Stop()
		p.mu.Lock()
		if p.waitErr == nil {
			p.waitErr = p.copyErr
		}
		p.mu.Unlock()
		for _, r := range p.outputs {
			r.Close()
		}
		if p.control != nil {
			p.control.Close()
		}
		syscall.CloseHandle(p.process)
	})
	return p.code, p.waitErr
}

type stdio struct {
	owner     *Process
	inherited []syscall.Handle
	copiers   []func()
	writes    sync.Mutex
}

func (s *stdio) duplicate(f *os.File) (syscall.Handle, error) {
	current, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var child syscall.Handle
	if err := syscall.DuplicateHandle(current, syscall.Handle(f.Fd()), current, &child, 0, true, syscall.DUPLICATE_SAME_ACCESS); err != nil {
		return 0, err
	}
	s.inherited = append(s.inherited, child)
	return child, nil
}
func (s *stdio) input(reader io.Reader) (syscall.Handle, error) {
	if reader == nil {
		f, err := os.Open(os.DevNull)
		if err != nil {
			return 0, err
		}
		defer f.Close()
		return s.duplicate(f)
	}
	f, ok := reader.(*os.File)
	if !ok {
		return 0, fmt.Errorf("supervised stdin must be a file or owned pipe")
	}
	return s.duplicate(f)
}
func (s *stdio) output(writer io.Writer) (syscall.Handle, error) {
	if writer == nil {
		f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			return 0, err
		}
		defer f.Close()
		return s.duplicate(f)
	}
	if f, ok := writer.(*os.File); ok {
		return s.duplicate(f)
	}
	reader, writeEnd, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	s.owner.outputs = append(s.owner.outputs, reader)
	handle, err := s.duplicate(writeEnd)
	writeEnd.Close()
	if err != nil {
		return 0, err
	}
	s.copiers = append(s.copiers, func() {
		_, err := io.Copy(lockedWriter{writer: writer, mu: &s.writes}, reader)
		if err != nil {
			s.owner.mu.Lock()
			if s.owner.copyErr == nil {
				s.owner.copyErr = err
			}
			s.owner.mu.Unlock()
		}
	})
	return handle, nil
}
func (s *stdio) closeInherited() {
	for _, h := range s.inherited {
		syscall.CloseHandle(h)
	}
	s.inherited = nil
}

type lockedWriter struct {
	writer io.Writer
	mu     *sync.Mutex
}

func (w lockedWriter) Write(bytes []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(bytes)
}

func environmentBlock(values []string) ([]uint16, error) {
	if values == nil {
		values = os.Environ()
	}
	entries := map[string]string{}
	for _, entry := range values {
		index := strings.IndexByte(entry, '=')
		if index == 0 {
			if n := strings.IndexByte(entry[1:], '='); n >= 0 {
				index = n + 1
			}
		}
		if index <= 0 || strings.ContainsRune(entry, 0) {
			return nil, fmt.Errorf("invalid child environment entry")
		}
		entries[strings.ToUpper(entry[:index])] = entry
	}
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := []uint16{}
	for _, key := range keys {
		encoded, err := syscall.UTF16FromString(entries[key])
		if err != nil {
			return nil, err
		}
		out = append(out, encoded...)
	}
	out = append(out, 0)
	if len(out) == 1 {
		out = append(out, 0)
	}
	return out, nil
}
