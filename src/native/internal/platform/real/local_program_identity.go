package real

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// maxShebangBytes is how much of a program's first line is read for a #! line, and maxInterpreterDepth how many
// interpreters may stand behind one another.
const (
	maxShebangBytes     = 256
	maxInterpreterDepth = 3
)

// openedProgram is a program file held open from its identity check to its start, so what runs is what was checked
// wherever the OS can run a file from a handle.
type openedProgram struct {
	file     *os.File
	identity platform.ProgramIdentity
	native   bool
}

func (p *openedProgram) close() {
	if p != nil && p.file != nil {
		_ = p.file.Close()
	}
}

// lookPathFunc resolves a program name the way the program's own environment would.
type lookPathFunc func(name string) (string, error)

// identifyProgram names the program at an absolute path, with its interpreters.
func identifyProgram(ctx context.Context, path string, lookPath lookPathFunc) (platform.ProgramIdentity, error) {
	opened, err := openProgram(ctx, path, lookPath, 0)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	opened.close()
	return opened.identity, nil
}

// openProgram opens the file behind path and reads its identity, hash and first line from that one handle. Hashing
// stops when ctx ends, so a large program never holds up a cancelled start.
func openProgram(ctx context.Context, path string, lookPath lookPathFunc, depth int) (*openedProgram, error) {
	if depth > maxInterpreterDepth {
		return nil, errors.New("too many interpreters behind one program")
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("program path %q is not absolute", path)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, err
	}
	opened, err := readOpenedProgram(ctx, file, resolved, lookPath, depth)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return opened, nil
}

func readOpenedProgram(ctx context.Context, file *os.File, resolved string, lookPath lookPathFunc, depth int) (*openedProgram, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("program %q is not a regular file", resolved)
	}
	fileIdentity, err := openedFileIdentity(file, info)
	if err != nil {
		return nil, err
	}
	head, sum, err := hashWithHead(ctx, file)
	if err != nil {
		return nil, err
	}
	identity := platform.ProgramIdentity{Path: resolved, File: fileIdentity, SHA256: sum}
	interpreters, err := interpretersOf(ctx, resolved, head, lookPath, depth)
	if err != nil {
		return nil, err
	}
	identity.Interpreters = interpreters
	return &openedProgram{file: file, identity: identity, native: len(interpreters) == 0}, nil
}

// hashWithHead hashes the whole file and keeps its first bytes, in one read.
func hashWithHead(ctx context.Context, file *os.File) ([]byte, string, error) {
	hash := sha256.New()
	head := &headBuffer{limit: maxShebangBytes}
	if _, err := io.Copy(io.MultiWriter(hash, head), contextReader{ctx: ctx, reader: file}); err != nil {
		return nil, "", err
	}
	return head.data, hex.EncodeToString(hash.Sum(nil)), nil
}

// contextReader stops a read once its context ends.
type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

type headBuffer struct {
	limit int
	data  []byte
}

func (h *headBuffer) Write(p []byte) (int, error) {
	if room := h.limit - len(h.data); room > 0 {
		h.data = append(h.data, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// interpretersOf names what runs a script: the command interpreter of a Windows shim, or the #! interpreter, and for
// "#!/usr/bin/env X" also X as the program's own PATH resolves it.
func interpretersOf(ctx context.Context, path string, head []byte, lookPath lookPathFunc, depth int) ([]platform.ProgramIdentity, error) {
	if isWindowsShim(path) {
		interpreter := windowsShimInterpreterPath(runtime.GOOS, os.Getenv)
		if interpreter == "" {
			return nil, nil
		}
		return identifyInterpreters(ctx, depth, lookPath, interpreter)
	}
	interpreter, target, ok := parseShebang(head)
	if !ok {
		return nil, nil
	}
	if target == "" {
		return identifyInterpreters(ctx, depth, lookPath, interpreter)
	}
	resolvedTarget := target
	if !filepath.IsAbs(target) {
		found, err := lookPath(target)
		if err != nil {
			return nil, fmt.Errorf("the interpreter %q of %s: %w", target, filepath.Base(path), err)
		}
		resolvedTarget = found
	}
	return identifyInterpreters(ctx, depth, lookPath, interpreter, resolvedTarget)
}

func identifyInterpreters(ctx context.Context, depth int, lookPath lookPathFunc, paths ...string) ([]platform.ProgramIdentity, error) {
	identities := make([]platform.ProgramIdentity, 0, len(paths))
	for _, path := range paths {
		opened, err := openProgram(ctx, path, lookPath, depth+1)
		if err != nil {
			return nil, fmt.Errorf("interpreter %s: %w", path, err)
		}
		opened.close()
		identities = append(identities, opened.identity)
	}
	return identities, nil
}

// parseShebang reads a #! line. For "#!/usr/bin/env [-S] [NAME=value...] X args", target is X; otherwise it is empty.
func parseShebang(head []byte) (interpreter, target string, ok bool) {
	if !bytes.HasPrefix(head, []byte("#!")) {
		return "", "", false
	}
	line, _, _ := bytes.Cut(head[2:], []byte("\n"))
	fields := strings.Fields(strings.TrimSuffix(string(line), "\r"))
	if len(fields) == 0 {
		return "", "", false
	}
	interpreter = fields[0]
	if filepath.Base(interpreter) != "env" {
		return interpreter, "", true
	}
	for _, field := range fields[1:] {
		if !strings.HasPrefix(field, "-") && !strings.Contains(field, "=") {
			return interpreter, field, true
		}
	}
	return interpreter, "", true
}

func isWindowsShim(path string) bool {
	extension := strings.ToLower(filepath.Ext(path))
	return extension == ".cmd" || extension == ".bat"
}

// windowsShimInterpreterPath is the command interpreter that runs .cmd and .bat files. Other systems have none.
func windowsShimInterpreterPath(goos string, getenv func(string) string) string {
	if goos != "windows" {
		return ""
	}
	if comspec := getenv("ComSpec"); filepath.IsAbs(comspec) {
		return comspec
	}
	if root := getenv("SystemRoot"); root != "" {
		return filepath.Join(root, "System32", "cmd.exe")
	}
	return ""
}
