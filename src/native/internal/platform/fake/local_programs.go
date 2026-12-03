package fake

import (
	"context"
	"fmt"
	"io"
	"path"
	"strconv"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ProgramMain is the body of a fake program: it reads stdin and writes stdout until ctx ends or stdin closes.
type ProgramMain func(ctx context.Context, stdin io.Reader, stdout io.Writer, stderr io.Writer, env map[string]string)

// LocalPrograms is an in-memory platform.LocalPrograms. Install puts a program at a path; Replace puts another
// file at the same path, which changes its identity the way a reinstall does; Start runs the program's main in a
// goroutine connected through pipes, with the same line-frame limit as the real port.
//
// Unenforced makes EnforcesIdentity report false, as macOS, Windows and Linux scripts do, so credential-bearing
// starts are refused.
type LocalPrograms struct {
	Unenforced bool
	mu         sync.Mutex
	programs   map[string]*fakeProgramFile
	starts     []platform.LocalProgramSpec
	nextID     int
}

type fakeProgramFile struct {
	identity platform.ProgramIdentity
	main     ProgramMain
}

// NewLocalPrograms returns an empty set of fake programs.
func NewLocalPrograms() *LocalPrograms {
	return &LocalPrograms{programs: map[string]*fakeProgramFile{}}
}

// Install puts a program with main at the absolute path.
func (p *LocalPrograms) Install(programPath string, main ProgramMain) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.programs[programPath] = &fakeProgramFile{identity: p.newIdentityLocked(programPath), main: main}
}

// Replace puts a new file at the same path: same main, new identity.
func (p *LocalPrograms) Replace(programPath string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if program, ok := p.programs[programPath]; ok {
		program.identity = p.newIdentityLocked(programPath)
	}
}

func (p *LocalPrograms) newIdentityLocked(programPath string) platform.ProgramIdentity {
	p.nextID++
	id := strconv.Itoa(p.nextID)
	return platform.ProgramIdentity{
		Path:   programPath,
		File:   platform.FileIdentity{Device: rootDevice, ID: id, Size: int64(p.nextID)},
		SHA256: "fake-sha256-" + id,
	}
}

// Starts returns the specs of every program started so far.
func (p *LocalPrograms) Starts() []platform.LocalProgramSpec {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]platform.LocalProgramSpec(nil), p.starts...)
}

// EnforcesIdentity reports whether starts may carry credentials.
func (p *LocalPrograms) EnforcesIdentity(platform.ProgramIdentity) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.Unenforced
}

// Identify finds a program by absolute path, or by its base name as a PATH lookup would.
func (p *LocalPrograms) Identify(_ context.Context, command string, _ map[string]string) (platform.ProgramIdentity, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if program, ok := p.programs[command]; ok {
		return program.identity, nil
	}
	for programPath, program := range p.programs {
		if path.Base(programPath) == command {
			return program.identity, nil
		}
	}
	return platform.ProgramIdentity{}, fmt.Errorf("program %q not found", command)
}

// Start runs the program when the file at its path still has the identity in spec, with the process creation
// admitted by the spec's gate.
func (p *LocalPrograms) Start(ctx context.Context, spec platform.LocalProgramSpec) (platform.LocalProgram, error) {
	if spec.RequireEnforcedIdentity && !p.EnforcesIdentity(spec.Identity) {
		return nil, platform.ErrIdentityNotEnforceable
	}
	p.mu.Lock()
	program, ok := p.programs[spec.Identity.Path]
	if !ok || !program.identity.Same(spec.Identity) {
		p.mu.Unlock()
		return nil, platform.ErrProgramChanged
	}
	main := program.main
	p.mu.Unlock()
	release := func() {}
	if spec.Gate != nil {
		admitted, err := spec.Gate.Enter()
		if err != nil {
			return nil, err
		}
		release = admitted
	}
	defer release()
	p.mu.Lock()
	p.starts = append(p.starts, spec)
	p.mu.Unlock()
	return runFakeProgram(ctx, main, spec.Env), nil
}

func runFakeProgram(ctx context.Context, main ProgramMain, env map[string]string) *fakeProgram {
	stdinRead, stdinWrite := io.Pipe()
	stdoutRead, stdoutWrite := io.Pipe()
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	program := &fakeProgram{
		stdin:  stdinWrite,
		stdout: platform.LineFrameLimitedReader(stdoutRead, platform.MaxLocalProgramFrameBytes),
		stderr: platform.NewStderrRing(platform.LocalProgramStderrBytes),
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go func() {
		defer close(program.done)
		defer stdoutWrite.Close()
		defer stdinRead.Close()
		main(runCtx, stdinRead, stdoutWrite, program.stderr, env)
	}()
	return program
}

type fakeProgram struct {
	stdin  *io.PipeWriter
	stdout io.ReadCloser
	stderr *platform.StderrRing
	done   chan struct{}
	cancel context.CancelFunc
}

func (p *fakeProgram) Stdin() io.WriteCloser { return p.stdin }

func (p *fakeProgram) Stdout() io.ReadCloser { return p.stdout }

func (p *fakeProgram) StderrTail() []byte { return p.stderr.Tail() }

func (p *fakeProgram) Done() <-chan struct{} { return p.done }

// Stop ends the program: both pipes close and its context is cancelled.
func (p *fakeProgram) Stop() error {
	_ = p.stdin.Close()
	_ = p.stdout.Close()
	p.cancel()
	<-p.done
	return nil
}
