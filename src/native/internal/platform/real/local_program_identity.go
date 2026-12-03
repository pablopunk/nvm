package real

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// identifyProgram names the program at an absolute path, and the command interpreter of a Windows shim.
func identifyProgram(path string) (platform.ProgramIdentity, error) {
	identity, err := identifyProgramFile(path)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	if !isWindowsShim(identity.Path) {
		return identity, nil
	}
	interpreter := windowsShimInterpreterPath(runtime.GOOS, os.Getenv)
	if interpreter == "" {
		return identity, nil
	}
	interpreterIdentity, err := identifyProgramFile(interpreter)
	if err != nil {
		return platform.ProgramIdentity{}, fmt.Errorf("the command interpreter for %s: %w", filepath.Base(path), err)
	}
	identity.Interpreter = &interpreterIdentity
	return identity, nil
}

func identifyProgramFile(path string) (platform.ProgramIdentity, error) {
	if !filepath.IsAbs(path) {
		return platform.ProgramIdentity{}, fmt.Errorf("program path %q is not absolute", path)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	if !info.Mode().IsRegular() {
		return platform.ProgramIdentity{}, fmt.Errorf("program %q is not a regular file", resolved)
	}
	file, err := platform.ReadFileIdentity(osFS{}, resolved)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	sum, err := sha256OfFile(resolved)
	if err != nil {
		return platform.ProgramIdentity{}, err
	}
	return platform.ProgramIdentity{Path: resolved, File: file, SHA256: sum}, nil
}

func sha256OfFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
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
