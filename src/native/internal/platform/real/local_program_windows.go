//go:build windows

package real

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/windows"
)

// openedFileIdentity is the volume serial and file index of an open file, read from the handle itself.
func openedFileIdentity(file *os.File, _ fs.FileInfo) (platform.FileIdentity, error) {
	var byHandle windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &byHandle); err != nil {
		return platform.FileIdentity{}, err
	}
	facts := windowsHandleFacts{
		volumeSerial: byHandle.VolumeSerialNumber, indexHigh: byHandle.FileIndexHigh, indexLow: byHandle.FileIndexLow,
		sizeHigh: byHandle.FileSizeHigh, sizeLow: byHandle.FileSizeLow, attributes: byHandle.FileAttributes,
		modTimeNs: byHandle.LastWriteTime.Nanoseconds(),
	}
	return facts.identity(), nil
}

// programCommand runs a .cmd or .bat shim through the checked command interpreter with the checked script, instead
// of letting the system pick an interpreter. Other programs run by path; Start checks them again after the start.
func programCommand(opened *openedProgram, args []string) (*exec.Cmd, bool) {
	if len(opened.identity.Interpreters) == 0 || !isWindowsShim(opened.identity.Path) {
		return exec.Command(opened.identity.Path, args...), false
	}
	interpreter := opened.identity.Interpreters[0].Path
	cmd := exec.Command(interpreter)
	quoted := []string{syscall.EscapeArg(opened.identity.Path)}
	for _, arg := range args {
		quoted = append(quoted, syscall.EscapeArg(arg))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: syscall.EscapeArg(interpreter) + ` /d /s /c "` + strings.Join(quoted, " ") + `"`,
	}
	return cmd, false
}

// runsFromHandle is false: Windows creates processes from a path, never from a handle.
func runsFromHandle(platform.ProgramIdentity) bool {
	return false
}

// runningExecutable is the image the system reports for a started process.
func runningExecutable(cmd *exec.Cmd) (string, bool) {
	if cmd.Process == nil {
		return "", false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		return "", false
	}
	defer func() { _ = windows.CloseHandle(process) }()
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return "", false
	}
	return windows.UTF16ToString(buffer[:size]), true
}

// startInOwnProcessGroup gives the program its own console process group and creates it suspended, so it is in its
// Job Object before it runs a single instruction.
func startInOwnProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED
}

// jobTree is a Job Object that holds the program and every process it starts. Closing or terminating it ends them
// all.
type jobTree struct {
	job windows.Handle
}

// adoptAndResumeProcessTree puts the suspended program in a new kill-on-close Job Object and only then lets it run.
// A program that cannot be put in the job is killed before it ever runs.
func adoptAndResumeProcessTree(cmd *exec.Cmd) (processTree, error) {
	if cmd.Process == nil {
		return nil, errors.New("the program did not start")
	}
	pid := uint32(cmd.Process.Pid)
	tree, err := assignToNewJob(pid)
	if err != nil {
		return nil, err
	}
	if err := resumeProcessThreads(pid); err != nil {
		tree.kill()
		tree.release()
		return nil, err
	}
	return tree, nil
}

func assignToNewJob(pid uint32) (jobTree, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return jobTree{}, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return jobTree{}, err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		_ = windows.CloseHandle(job)
		return jobTree{}, err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		_ = windows.CloseHandle(job)
		return jobTree{}, err
	}
	return jobTree{job: job}, nil
}

// resumeProcessThreads resumes every thread of a process created suspended.
func resumeProcessThreads(pid uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	resumed := 0
	for found := windows.Thread32First(snapshot, &entry); found == nil; found = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		if err := resumeThread(entry.ThreadID); err != nil {
			return err
		}
		resumed++
	}
	if resumed == 0 {
		return errors.New("the started program has no thread to resume")
	}
	return nil
}

func resumeThread(id uint32) error {
	thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, id)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(thread) }()
	_, err = windows.ResumeThread(thread)
	return err
}

// terminate does nothing: console programs have no polite stop besides their closed input.
func (jobTree) terminate() {}

func (t jobTree) kill() { _ = windows.TerminateJobObject(t.job, 1) }

func (t jobTree) release() { _ = windows.CloseHandle(t.job) }
