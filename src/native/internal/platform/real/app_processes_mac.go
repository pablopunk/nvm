package real

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// helperProcessGone is the helper's exit code when the process ended or is no longer the one asked about.
const helperProcessGone = 3

// macAppProcesses asks the bundled helper, which holds each app as an NSRunningApplication: it lists an app's running
// instances, and force quits the instance whose process ID, executable and launch time all match.
type macAppProcesses struct{ macHelper }

type macAppProcessRecord struct {
	PID        int    `json:"pid"`
	Executable string `json:"executable"`
	Started    string `json:"started"`
}

// Instances lists the running instances of the bundle at app.Path. An instance missing an identity field is left out.
func (m macAppProcesses) Instances(ctx context.Context, app platform.AppTarget) ([]platform.AppProcess, error) {
	result, err := m.runApps(ctx, "instances", app.Path)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 || result.Truncated {
		return nil, errors.New("the app helper could not list the running apps")
	}
	return parseMacAppProcesses(result.Stdout, os.Getpid())
}

// ForceQuit asks the helper to force terminate the instance that still matches process.
func (m macAppProcesses) ForceQuit(ctx context.Context, process platform.AppProcess) error {
	if !process.Complete() || process.PID == os.Getpid() {
		return platform.ErrNotFound
	}
	result, err := m.runApps(ctx, "force-quit", strconv.Itoa(process.PID), process.Executable, process.Started)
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

// parseMacAppProcesses reads the helper's list. It leaves out an instance missing an identity field and Nevermind
// itself, whose PID is self.
func parseMacAppProcesses(stdout []byte, self int) ([]platform.AppProcess, error) {
	var records []macAppProcessRecord
	if err := json.Unmarshal(stdout, &records); err != nil {
		return nil, errors.New("the app helper answered something that is not a list of apps")
	}
	var out []platform.AppProcess
	for _, record := range records {
		process := platform.AppProcess{PID: record.PID, Executable: record.Executable, Started: record.Started}
		if process.Complete() && process.PID != self {
			out = append(out, process)
		}
	}
	return out, nil
}
