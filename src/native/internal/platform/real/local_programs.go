package real

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// localProgramStopGrace is how long a stopped program's process group has to exit before it is killed.
const localProgramStopGrace = 3 * time.Second

// localPrograms starts approved tool server programs. It shares the login PATH lookup with commands but not its
// environment merge: a local program gets an explicit environment, never the app's.
type localPrograms struct {
	userPath *userPathCache
}

// NewLocalPrograms returns the local program port.
func NewLocalPrograms() platform.LocalPrograms {
	return localPrograms{userPath: newUserPathCache()}
}

func (p localPrograms) Identify(ctx context.Context, command string) (platform.ProgramIdentity, error) {
	if filepath.IsAbs(command) {
		return identifyProgram(command)
	}
	if strings.ContainsAny(command, `/\`) {
		return platform.ProgramIdentity{}, fmt.Errorf("use an absolute path or a program name, not %q", command)
	}
	path, err := commandPath(command, p.environment(ctx, nil))
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	return identifyProgram(path)
}

func (p localPrograms) Start(ctx context.Context, spec platform.LocalProgramSpec) (platform.LocalProgram, error) {
	current, err := identifyProgram(spec.Identity.Path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", platform.ErrProgramChanged, err)
	}
	if !current.Same(spec.Identity) {
		return nil, platform.ErrProgramChanged
	}
	cmd := exec.Command(spec.Identity.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = p.environment(ctx, spec.Env)
	cmd.WaitDelay = helperWaitDelay
	startInOwnProcessGroup(cmd)
	return startLocalProgram(cmd)
}

func (p localPrograms) environment(ctx context.Context, plan map[string]string) []string {
	home, _ := os.UserHomeDir()
	return explicitProgramEnvironment(runtime.GOOS, os.LookupEnv, p.userPath.get(ctx), home, plan)
}

func startLocalProgram(cmd *exec.Cmd) (platform.LocalProgram, error) {
	stdinRead, stdinWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		closeAll(stdinRead, stdinWrite)
		return nil, err
	}
	stderr := platform.NewStderrRing(platform.LocalProgramStderrBytes)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdinRead, stdoutWrite, stderr
	if err := cmd.Start(); err != nil {
		closeAll(stdinRead, stdinWrite, stdoutRead, stdoutWrite)
		return nil, err
	}
	closeAll(stdinRead, stdoutWrite)
	program := &localProgram{
		cmd:    cmd,
		stdin:  stdinWrite,
		stdout: platform.LineFrameLimitedReader(stdoutRead, platform.MaxLocalProgramFrameBytes),
		stderr: stderr,
		done:   make(chan struct{}),
	}
	go program.waitForExit()
	return program, nil
}

func closeAll(closers ...io.Closer) {
	for _, closer := range closers {
		_ = closer.Close()
	}
}

type localProgram struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	stderr   *platform.StderrRing
	done     chan struct{}
	stopOnce sync.Once
}

func (p *localProgram) Stdin() io.WriteCloser { return p.stdin }

func (p *localProgram) Stdout() io.ReadCloser { return p.stdout }

func (p *localProgram) StderrTail() []byte { return p.stderr.Tail() }

func (p *localProgram) Done() <-chan struct{} { return p.done }

func (p *localProgram) waitForExit() {
	_ = p.cmd.Wait()
	close(p.done)
}

func (p *localProgram) exitedWithin(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-p.done:
		return true
	case <-timer.C:
		return false
	}
}

// Stop closes the program's input, asks its process group to terminate and kills the group after a grace period.
func (p *localProgram) Stop() error {
	p.stopOnce.Do(func() {
		_ = p.stdin.Close()
		terminateProcessGroup(p.cmd)
		if !p.exitedWithin(localProgramStopGrace) {
			killProcessGroup(p.cmd)
			<-p.done
		}
		_ = p.stdout.Close()
	})
	return nil
}
