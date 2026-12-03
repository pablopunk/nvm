package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// killBinary sends a signal to one process ID on macOS, where the Processes port cannot signal.
const killBinary = "/bin/kill"

// Instance is one live process of an app, as the user is shown it before a force quit: its process ID, the program
// it runs and when it started. Together they tell it from a later process that reuses the ID.
type Instance struct {
	PID        int
	Executable string
	Started    string
}

// Key is the instance's identity as one string.
func (i Instance) Key() string {
	return strconv.Itoa(i.PID) + "|" + i.Executable + "|" + i.Started
}

// errNoProcessList is the failure of a process listing the system did not answer.
var errNoProcessList = errors.New("apps: could not list the running processes")

// AppInstances returns the live processes of app: on macOS the processes that run a program inside its bundle, and
// elsewhere the processes that carry its program names.
func (s *Services) AppInstances(app App) ([]Instance, error) {
	if s.platform == "darwin" {
		live, err := s.macInstances()
		if err != nil {
			return nil, err
		}
		return macInstancesOf(live, app.Path), nil
	}
	processes, err := s.listProcesses()
	if err != nil {
		return nil, err
	}
	pids := SignalablePIDs(processes, s.ProcessNames(app), s.selfPID())
	var out []Instance
	for _, process := range processes {
		if slices.Contains(pids, process.PID) {
			out = append(out, instanceOf(process))
		}
	}
	return out, nil
}

// ForceQuitInstances ends exactly the given processes. Each one is killed only while a process with the same ID,
// program and start time still runs; one that ended or was replaced is left alone. Nothing is looked up by name.
func (s *Services) ForceQuitInstances(instances []Instance) (QuitOutcome, error) {
	out := QuitOutcome{Found: len(instances)}
	live, err := s.liveInstances()
	if err != nil {
		return out, err
	}
	for _, instance := range instances {
		if !live[instance.Key()] || instance.PID <= 1 || instance.PID == s.selfPID() {
			continue
		}
		if err := s.killInstance(instance.PID); err != nil {
			out.Failed++
			continue
		}
		out.Killed++
	}
	if out.Failed > 0 {
		return out, fmt.Errorf("could not force quit %d of %d processes", out.Failed, len(instances))
	}
	return out, nil
}

// liveInstances returns the identity of every live process the user owns.
func (s *Services) liveInstances() (map[string]bool, error) {
	var list []Instance
	if s.platform == "darwin" {
		var err error
		if list, err = s.macInstances(); err != nil {
			return nil, err
		}
	} else {
		processes, err := s.listProcesses()
		if err != nil {
			return nil, err
		}
		for _, process := range processes {
			list = append(list, instanceOf(process))
		}
	}
	live := make(map[string]bool, len(list))
	for _, instance := range list {
		live[instance.Key()] = true
	}
	return live, nil
}

func (s *Services) killInstance(pid int) error {
	if s.platform != "darwin" {
		return s.Quitter.Processes.Signal(pid, platform.SignalKill)
	}
	ctx, cancel := context.WithTimeout(context.Background(), lifecycleScriptTimeout)
	defer cancel()
	result, err := s.ports.Helper.Run(ctx, killBinary, []string{"-KILL", strconv.Itoa(pid)}, nil)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return ScriptFailure{ExitCode: result.ExitCode, Stderr: string(result.Stderr)}
	}
	return nil
}

func (s *Services) listProcesses() ([]platform.Process, error) {
	if s.Quitter == nil || s.Quitter.Processes == nil {
		return nil, platform.ErrUnsupported
	}
	return s.Quitter.Processes.List()
}

func (s *Services) selfPID() int {
	if s.Quitter == nil {
		return 0
	}
	return s.Quitter.Self
}

func instanceOf(process platform.Process) Instance {
	return Instance{PID: process.PID, Executable: process.Executable, Started: process.Started}
}

// macInstances lists every process with its ID, start time and program path.
func (s *Services) macInstances() ([]Instance, error) {
	ctx, cancel := context.WithTimeout(context.Background(), plutilTimeout)
	defer cancel()
	result, err := s.ports.Helper.Run(ctx, psBinary, []string{"-axo", "pid=,lstart=,comm="}, nil)
	if err != nil || result.Truncated || result.ExitCode != 0 {
		return nil, errNoProcessList
	}
	var out []Instance
	for _, line := range strings.Split(string(result.Stdout), "\n") {
		if instance, ok := parseMacProcessLine(line); ok {
			out = append(out, instance)
		}
	}
	return out, nil
}

// lstartWords is how many words ps prints for a start time, such as "Thu Dec  3 10:00:00 2026".
const lstartWords = 5

// parseMacProcessLine reads one "pid lstart comm" line. The program path is the rest of the line, spaces included.
func parseMacProcessLine(line string) (Instance, bool) {
	words, rest := leadingWords(line, 1+lstartWords)
	if len(words) != 1+lstartWords || rest == "" {
		return Instance{}, false
	}
	pid, err := strconv.Atoi(words[0])
	if err != nil {
		return Instance{}, false
	}
	return Instance{PID: pid, Executable: rest, Started: strings.Join(words[1:], " ")}, true
}

// leadingWords splits off the first n words of line and returns them with the rest, trimmed.
func leadingWords(line string, n int) ([]string, string) {
	var words []string
	rest := strings.TrimLeftFunc(line, unicode.IsSpace)
	for len(words) < n && rest != "" {
		end := strings.IndexFunc(rest, unicode.IsSpace)
		if end < 0 {
			words, rest = append(words, rest), ""
			break
		}
		words = append(words, rest[:end])
		rest = strings.TrimLeftFunc(rest[end:], unicode.IsSpace)
	}
	return words, strings.TrimRightFunc(rest, unicode.IsSpace)
}

// macInstancesOf keeps the processes that run a program inside the bundle at appPath, whatever the case of the path.
func macInstancesOf(live []Instance, appPath string) []Instance {
	prefix := strings.ToLower(strings.TrimRight(appPath, "/")) + "/contents/"
	var out []Instance
	for _, instance := range live {
		if strings.HasPrefix(strings.ToLower(instance.Executable), prefix) {
			out = append(out, instance)
		}
	}
	return out
}
