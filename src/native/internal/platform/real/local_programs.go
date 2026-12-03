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

// localProgramStopGrace is how long a stopped program has to exit after its input closes and its group is asked to
// terminate. The whole group is killed after it either way.
const localProgramStopGrace = 3 * time.Second

// processTree is every process a started program owns: a Unix process group or a Windows Job Object.
type processTree interface {
	terminate()
	kill()
	release()
}

// localPrograms starts approved tool server programs. Its login PATH lookup runs with a minimal environment, and a
// program gets an explicit environment, never the app's.
type localPrograms struct {
	userPath *userPathCache
}

// NewLocalPrograms returns the local program port.
func NewLocalPrograms() platform.LocalPrograms {
	return localPrograms{userPath: newMinimalUserPathCache()}
}

func (p localPrograms) Identify(ctx context.Context, command string, env map[string]string) (platform.ProgramIdentity, error) {
	lookPath := p.lookPath(ctx, env)
	if filepath.IsAbs(command) {
		return identifyProgram(ctx, command, lookPath)
	}
	if strings.ContainsAny(command, `/\`) {
		return platform.ProgramIdentity{}, fmt.Errorf("use an absolute path or a program name, not %q", command)
	}
	path, err := lookPath(command)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	return identifyProgram(ctx, path, lookPath)
}

// EnforcesIdentity reports whether this OS runs the program from the handle that was checked.
func (localPrograms) EnforcesIdentity(identity platform.ProgramIdentity) bool {
	return runsFromHandle(identity)
}

// lookPath resolves names on the PATH of the environment the program itself gets.
func (p localPrograms) lookPath(ctx context.Context, plan map[string]string) lookPathFunc {
	env := p.environment(ctx, plan)
	return func(name string) (string, error) { return commandPath(name, env) }
}

// Start opens the program, checks what it opened, and only then builds the environment and starts it, with the
// process creation admitted by the spec's gate. After the start it checks the running executable and, unless the
// program ran from the checked handle, the files again.
func (p localPrograms) Start(ctx context.Context, spec platform.LocalProgramSpec) (platform.LocalProgram, error) {
	if spec.RequireEnforcedIdentity && !runsFromHandle(spec.Identity) {
		return nil, platform.ErrIdentityNotEnforceable
	}
	lookPath := p.lookPath(ctx, spec.Env)
	opened, err := openProgram(ctx, spec.Identity.Path, lookPath, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", platform.ErrProgramChanged, err)
	}
	defer opened.close()
	if !opened.identity.Same(spec.Identity) {
		return nil, platform.ErrProgramChanged
	}
	cmd, ranFromHandle := programCommand(opened, spec.Args)
	cmd.Dir = spec.Dir
	cmd.Env = p.environment(ctx, spec.Env)
	cmd.WaitDelay = helperWaitDelay
	startInOwnProcessGroup(cmd)
	program, err := startThroughGate(spec.Gate, cmd)
	if err != nil {
		return nil, err
	}
	if err := verifyStartedProgram(ctx, cmd, spec.Identity, ranFromHandle, lookPath); err != nil {
		_ = program.Stop()
		return nil, err
	}
	return program, nil
}

// verifyStartedProgram refuses a started process whose executable is not the program or one of its interpreters, or
// whose files changed since the check.
func verifyStartedProgram(ctx context.Context, cmd *exec.Cmd, approved platform.ProgramIdentity, ranFromHandle bool, lookPath lookPathFunc) error {
	if executable, ok := runningExecutable(cmd); ok && !isApprovedExecutable(executable, approved) {
		return fmt.Errorf("%w: the system ran %s", platform.ErrProgramChanged, executable)
	}
	if ranFromHandle {
		return nil
	}
	current, err := identifyProgram(ctx, approved.Path, lookPath)
	if err != nil || !current.Same(approved) {
		return platform.ErrProgramChanged
	}
	return nil
}

func isApprovedExecutable(executable string, approved platform.ProgramIdentity) bool {
	if samePath(executable, approved.Path) {
		return true
	}
	for _, interpreter := range approved.Interpreters {
		if isApprovedExecutable(executable, interpreter) {
			return true
		}
	}
	return false
}

func samePath(a, b string) bool {
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (p localPrograms) environment(ctx context.Context, plan map[string]string) []string {
	home, _ := os.UserHomeDir()
	return explicitProgramEnvironment(runtime.GOOS, os.LookupEnv, p.userPath.get(ctx), home, plan)
}

// startThroughGate creates the process inside the gate, so a retirement either refuses it or waits until it exists.
func startThroughGate(gate platform.LaunchGate, cmd *exec.Cmd) (*localProgram, error) {
	if gate == nil {
		return startLocalProgram(cmd)
	}
	release, err := gate.Enter()
	if err != nil {
		return nil, err
	}
	defer release()
	return startLocalProgram(cmd)
}

func startLocalProgram(cmd *exec.Cmd) (*localProgram, error) {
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
	tree, err := adoptAndResumeProcessTree(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		closeAll(stdinWrite, stdoutRead)
		return nil, err
	}
	program := &localProgram{
		cmd:    cmd,
		tree:   tree,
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
	tree     processTree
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

// Stop closes the program's input, asks its tree to terminate, waits a grace period for the program, and then kills
// the whole tree whether or not the program has exited, so a child that ignores the request or left the program's
// pipes still ends.
func (p *localProgram) Stop() error {
	p.stopOnce.Do(func() {
		_ = p.stdin.Close()
		p.tree.terminate()
		p.exitedWithin(localProgramStopGrace)
		p.tree.kill()
		<-p.done
		p.tree.release()
		_ = p.stdout.Close()
	})
	return nil
}
