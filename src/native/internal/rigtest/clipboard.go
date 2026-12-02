//go:build rig

package rigtest

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	clipboardSetTimeout = 5 * time.Second
	// xclip serves the selection from a forked child; -loops bounds how long that child lives. Every read is one loop,
	// and a journey reads every pollInterval for up to clipWait (200 reads), so the child outlives a full wait and a
	// failed check reports what the clipboard held instead of an empty selection.
	clipboardServeLoops = "1000"
)

// concealedTarget is the X11 target a password manager offers with a copy (the KDE hint, which KeePassXC and
// similar tools advertise). The app treats a clipboard that offers it as concealed and never reads its text.
const concealedTarget = "x-kde-passwordManagerHint"

// ClipboardSet puts text on the CLIPBOARD selection with xclip and returns once the selection serves it. xclip forks
// a child to keep serving the selection. The child is detached (its own session, no inherited pipes) so this never
// holds the test's terminal or output.
func (a *App) ClipboardSet(text string) error {
	if err := a.clipboardServe(text, "-i"); err != nil {
		return err
	}
	return a.awaitClipboardServes(text)
}

// ClipboardSetConcealed puts text on the CLIPBOARD selection as a password manager copy: the only target the
// selection offers is the concealed hint, so the text is not plain text to any reader that ignores the hint.
func (a *App) ClipboardSetConcealed(text string) error {
	if err := a.clipboardServe(text, "-t", concealedTarget, "-i"); err != nil {
		return err
	}
	return a.awaitClipboardServes(text, "-t", concealedTarget)
}

// awaitClipboardServes waits until reading the CLIPBOARD selection (with readArgs) returns text. xclip 0.13 asks for
// the selection and forks before Xlib sends the request, and its parent exits at once, so the child can take the
// selection only when it first waits for an event, which a loaded machine delays. A late take displaces whatever the
// app copied in between, and the journey then reads the seeded text instead of the app's copy.
func (a *App) awaitClipboardServes(text string, readArgs ...string) error {
	deadline := time.Now().Add(clipboardSetTimeout)
	for {
		got, err := a.output("xclip", append([]string{"-selection", "clipboard", "-o"}, readArgs...)...)
		if err == nil && got == text {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("xclip never served %q within %s: read %q (err %v)", text, clipboardSetTimeout, got, err)
		}
		time.Sleep(pollInterval)
	}
}

// clipboardServe runs xclip with args on the CLIPBOARD selection, feeding text on stdin.
func (a *App) clipboardServe(text string, args ...string) error {
	cmd := exec.Command("xclip", append([]string{"-selection", "clipboard", "-loops", clipboardServeLoops}, args...)...)
	cmd.Env = withDisplay(a.display)
	cmd.Stdin = strings.NewReader(text)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("xclip: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("xclip -i: %w", err)
		}
		return nil
	case <-time.After(clipboardSetTimeout):
		_ = cmd.Process.Kill()
		return fmt.Errorf("xclip -i did not return within %s", clipboardSetTimeout)
	}
}

// ClipboardGet returns the CLIPBOARD selection as text.
func (a *App) ClipboardGet() (string, error) {
	out, err := a.output("xclip", "-selection", "clipboard", "-o")
	if err != nil {
		return "", err
	}
	return out, nil
}

// ClipboardTargets lists the targets the CLIPBOARD selection's owner offers, such as text/html.
func (a *App) ClipboardTargets() ([]string, error) {
	out, err := a.output("xclip", "-selection", "clipboard", "-o", "-t", "TARGETS")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}
