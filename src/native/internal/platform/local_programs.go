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

// ErrProgramChanged means the file at an approved program's path is no longer the program that was approved.
var ErrProgramChanged = errors.New("the program changed since it was approved")

// ProgramIdentity names one exact program file: its absolute path after symbolic links, its file identity and a
// SHA-256 of its content. For a Windows .cmd or .bat shim, Interpreter names the command interpreter that runs it.
// Replacing the file at the same path, even with one of the same size, changes the identity.
type ProgramIdentity struct {
	Path        string           `json:"path"`
	File        FileIdentity     `json:"file"`
	SHA256      string           `json:"sha256"`
	Interpreter *ProgramIdentity `json:"interpreter,omitempty"`
}

// Same reports whether two identities name the same program file, and the same interpreter for a shim.
func (p ProgramIdentity) Same(other ProgramIdentity) bool {
	if p.Path != other.Path || p.File != other.File || p.SHA256 != other.SHA256 {
		return false
	}
	if p.Interpreter == nil || other.Interpreter == nil {
		return p.Interpreter == nil && other.Interpreter == nil
	}
	return p.Interpreter.Same(*other.Interpreter)
}

// LocalProgramSpec is one approved program start. Env holds the plan's own variables; the port adds only the user's
// login PATH, HOME and locale variables, and nothing else from the app's environment.
type LocalProgramSpec struct {
	Identity ProgramIdentity
	Args     []string
	Dir      string
	Env      map[string]string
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
// standard streams". Identify resolves a bare command on the user's login PATH, or an absolute path, and names the
// program's identity. Start refuses with ErrProgramChanged when the file at the path no longer has the identity in
// the spec, checked right before the program starts.
type LocalPrograms interface {
	Identify(ctx context.Context, command string) (ProgramIdentity, error)
	Start(ctx context.Context, spec LocalProgramSpec) (LocalProgram, error)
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
