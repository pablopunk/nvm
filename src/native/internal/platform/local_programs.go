package platform

import (
	"context"
	"errors"
	"io"
	"sync"
)

// MaxLocalProgramFrameBytes caps one newline-delimited message a local program writes to its standard output.
const MaxLocalProgramFrameBytes = 4 << 20

// LocalProgramStderrBytes is how much of a local program's standard error is kept: the most recent bytes.
const LocalProgramStderrBytes = 64 << 10

// Local program refusals.
var (
	// ErrProgramChanged means the file at an approved program's path is no longer the program that was approved.
	ErrProgramChanged = errors.New("the program changed since it was approved")
	// ErrIdentityNotEnforceable means this OS cannot hold the program to its approved identity until it runs, so it
	// may not start with credentials.
	ErrIdentityNotEnforceable = errors.New("this program cannot be held to its approved identity while it starts, so it cannot receive credentials")
)

// ProgramIdentity names one exact program file: its absolute path after symbolic links, its file identity and a
// SHA-256 of its content, all read from one open handle. Interpreters is what runs the file when it is not a native
// executable, in order: the interpreter of a #! script (for "#!/usr/bin/env X", env and then the resolved X), or the
// command interpreter of a Windows .cmd or .bat shim. Replacing any of these files, even with one of the same size,
// changes the identity.
type ProgramIdentity struct {
	Path         string            `json:"path"`
	File         FileIdentity      `json:"file"`
	SHA256       string            `json:"sha256"`
	Interpreters []ProgramIdentity `json:"interpreters,omitempty"`
}

// Same reports whether two identities name the same program file and the same interpreters.
func (p ProgramIdentity) Same(other ProgramIdentity) bool {
	if p.Path != other.Path || p.File != other.File || p.SHA256 != other.SHA256 || len(p.Interpreters) != len(other.Interpreters) {
		return false
	}
	for i := range p.Interpreters {
		if !p.Interpreters[i].Same(other.Interpreters[i]) {
			return false
		}
	}
	return true
}

// LaunchGate admits one process creation. Enter refuses with an error, or returns a release the port calls once the
// process exists; whoever retires the gate waits for that release, so a process is either never created or created
// before the retirement and then stopped by it.
type LaunchGate interface {
	Enter() (release func(), err error)
}

// LocalProgramSpec is one approved program start. Env holds the plan's own variables; the port adds only the user's
// login PATH, HOME and locale variables, and nothing else from the app's environment. The same environment resolves
// the interpreter of a "#!/usr/bin/env X" script. Gate, when set, admits the process creation. RequireEnforcedIdentity
// refuses with ErrIdentityNotEnforceable a program the OS cannot run from its checked handle.
type LocalProgramSpec struct {
	Identity                ProgramIdentity
	Args                    []string
	Dir                     string
	Env                     map[string]string
	Gate                    LaunchGate
	RequireEnforcedIdentity bool
}

// LocalProgram is one running program. Stdout is line-framed with MaxLocalProgramFrameBytes. Stop ends the whole
// process group: it asks the group to terminate, then kills it.
type LocalProgram interface {
	Stdin() io.WriteCloser
	Stdout() io.ReadCloser
	StderrTail() []byte
	Done() <-chan struct{}
	Stop() error
}

// LocalPrograms is the intent "start a configured local program with an explicit environment and talk over its
// standard streams". Identify resolves a bare command on the PATH the program would get with env, or an absolute
// path, and names the program's identity. Start opens the program, refuses with ErrProgramChanged when what it opened
// is not the approved identity, and runs what it checked. EnforcesIdentity reports whether the OS runs the program
// from the checked handle itself (a native executable on Linux). Otherwise the files are checked right before the
// start and again, with the started process's executable, right after it, a mismatch kills the process tree, and
// the remaining window is a swap and swap-back between those checks; such a program may not receive credentials.
// The plan's environment is passed only to a program that passed the check.
type LocalPrograms interface {
	Identify(ctx context.Context, command string, env map[string]string) (ProgramIdentity, error)
	Start(ctx context.Context, spec LocalProgramSpec) (LocalProgram, error)
	EnforcesIdentity(identity ProgramIdentity) bool
}

// StderrRing keeps the most recent bytes written to it, up to its size.
type StderrRing struct {
	mu   sync.Mutex
	size int
	data []byte
}

// NewStderrRing returns a ring that keeps the last size bytes.
func NewStderrRing(size int) *StderrRing {
	return &StderrRing{size: size}
}

// Write keeps the tail of everything written so far. It never fails.
func (r *StderrRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data = append(r.data, p...)
	if overflow := len(r.data) - r.size; overflow > 0 {
		r.data = append([]byte(nil), r.data[overflow:]...)
	}
	return len(p), nil
}

// Tail returns a copy of the kept bytes.
func (r *StderrRing) Tail() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.data...)
}
