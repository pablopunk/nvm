package real

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// helperProcessGone is the helper's exit code when the instance ended or is no longer the one asked about.
const helperProcessGone = 3

// macAppProcesses asks the bundled helper, which holds each app as an NSRunningApplication: it lists every running
// instance with the bundle it runs from, and force quits the instance whose process ID, executable and launch time all
// match.
type macAppProcesses struct{ macHelper }

type macAppProcessRecord struct {
	PID        int    `json:"pid"`
	Executable string `json:"executable"`
	Started    string `json:"started"`
	App        string `json:"app"`
	BundleID   string `json:"bundleId"`
	BundleFile string `json:"bundleFile"`
}

// Running lists every running app instance the helper can attribute to a bundle, Nevermind's own left out.
func (m macAppProcesses) Running(ctx context.Context) ([]platform.AppProcess, error) {
	result, err := m.runApps(ctx, "running")
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 || result.Truncated {
		return nil, errors.New("the app helper could not list the running apps")
	}
	return parseMacAppProcesses(result.Stdout, nevermindIdentity())
}

// ForceQuit asks the helper to force terminate the instance that still matches process: its ID, program, launch time,
// bundle path, bundle identifier and the bundle's identity on disk.
func (m macAppProcesses) ForceQuit(ctx context.Context, process platform.AppProcess) error {
	if !process.Complete() || nevermindIdentity().owns(process) {
		return platform.ErrNotFound
	}
	result, err := m.runApps(ctx, "force-quit", strconv.Itoa(process.PID), process.Executable, process.Started,
		process.AppPath, process.BundleID, process.BundleFile)
	switch {
	case err != nil:
		return err
	case result.ExitCode == helperProcessGone:
		return platform.ErrNotFound
	case result.ExitCode != 0:
		return errors.New("the app helper could not force quit the app")
	}
	return nil
}

func (m macAppProcesses) runApps(ctx context.Context, args ...string) (platform.HelperResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	return m.helper.Run(callCtx, m.binary, append([]string{"apps"}, args...), nil)
}

// selfIdentity is Nevermind as force quit must never see it: its own process and the bundle it runs from.
type selfIdentity struct {
	pid    int
	bundle string
}

// nevermindIdentity reads this process's ID and the .app bundle its executable sits in, when it runs from one.
func nevermindIdentity() selfIdentity {
	self := selfIdentity{pid: os.Getpid()}
	if executable, err := os.Executable(); err == nil {
		self.bundle = bundleOf(executable)
	}
	return self
}

// bundleOf returns the .app bundle a program path sits in, or "" when it is not in one.
func bundleOf(program string) string {
	if at := strings.Index(strings.ToLower(program), ".app/contents/"); at >= 0 {
		return program[:at+len(".app")]
	}
	return ""
}

// owns reports whether process is Nevermind: its own process, or any instance of its bundle.
func (s selfIdentity) owns(process platform.AppProcess) bool {
	return process.PID == s.pid || (s.bundle != "" && strings.EqualFold(process.AppPath, s.bundle))
}

// parseMacAppProcesses reads the helper's list, with each bundle's identity on disk as the helper captured it with the
// instance. It leaves out an instance missing any identity field and every instance of Nevermind.
func parseMacAppProcesses(stdout []byte, self selfIdentity) ([]platform.AppProcess, error) {
	var records []macAppProcessRecord
	if err := json.Unmarshal(stdout, &records); err != nil {
		return nil, errors.New("the app helper answered something that is not a list of apps")
	}
	var out []platform.AppProcess
	for _, record := range records {
		process := platform.AppProcess{
			PID: record.PID, Executable: record.Executable, Started: record.Started,
			AppPath: record.App, BundleID: record.BundleID, BundleFile: record.BundleFile,
		}
		if process.Complete() && !self.owns(process) {
			out = append(out, process)
		}
	}
	return out, nil
}
