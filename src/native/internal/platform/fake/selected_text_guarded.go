package fake

import (
	"context"
	"fmt"
	"slices"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// OpCopySelectionOf is the operation name accepted by SelectedText.FailNext for the guarded copy.
const OpCopySelectionOf = "CopySelectionOf"

// guardedState is what the guarded operations check and record.
type guardedState struct {
	front       *platform.SelectionTarget
	unverified  bool
	copiedImage []byte
	afterCopy   func()
	targets     []platform.SelectionTarget
}

// SetFront sets the app and window in front, which every guarded operation checks its target against. Until it is
// called any target counts as in front.
func (s *SelectedText) SetFront(target platform.SelectionTarget) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guarded.front = &target
}

// LeaveFocusUnverified makes the focused element impossible to check, as an app that exposes no focused element does:
// the guarded copy refuses with ErrUnverifiedTarget and sends nothing.
func (s *SelectedText) LeaveFocusUnverified(unverified bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guarded.unverified = unverified
}

// SelectImage makes the next copies put png on the clipboard and no text, as an app with an image selected does.
func (s *SelectedText) SelectImage(png []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guarded.copiedImage = png
}

// AfterCopy runs then after each guarded copy has landed on the clipboard, as a copy of the user's would at that
// moment.
func (s *SelectedText) AfterCopy(then func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guarded.afterCopy = then
}

// GuardedTargets lists the target of every guarded operation, in order.
func (s *SelectedText) GuardedTargets() []platform.SelectionTarget {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.guarded.targets)
}

// ReadSelectionOf returns the accessible selection when target is in front.
func (s *SelectedText) ReadSelectionOf(ctx context.Context, target platform.SelectionTarget) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := s.checkFront(target); err != nil {
		return "", err
	}
	return s.ReadAccessibleSelection()
}

// CopySelectionOf puts the selection on the clipboard when target is in front and its focus checks as safe.
func (s *SelectedText) CopySelectionOf(ctx context.Context, target platform.SelectionTarget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.faults.take(OpCopySelectionOf); err != nil {
		return err
	}
	if err := s.checkFront(target); err != nil {
		return err
	}
	then, err := s.copyGuarded()
	if err == nil && then != nil {
		then()
	}
	return err
}

// checkFront records target and refuses it when another app or window is in front.
func (s *SelectedText) checkFront(target platform.SelectionTarget) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guarded.targets = append(s.guarded.targets, target)
	if front := s.guarded.front; front != nil && *front != target {
		return fmt.Errorf("the approved window is no longer focused: %w", platform.ErrConflict)
	}
	return nil
}

// copyGuarded runs the focus checks and the copy, and returns the hook to run after it.
func (s *SelectedText) copyGuarded() (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.protected:
		return nil, fmt.Errorf("copy refused a password field: %w", platform.ErrProtectedTarget)
	case s.guarded.unverified:
		return nil, fmt.Errorf("copy could not check the focused field: %w", platform.ErrUnverifiedTarget)
	}
	s.requests = append(s.requests, "")
	switch {
	case s.guarded.copiedImage != nil:
		return s.guarded.afterCopy, s.clip.WriteImagePNG(s.guarded.copiedImage)
	case s.selection != "":
		return s.guarded.afterCopy, s.clip.WriteText(s.selection)
	}
	return s.guarded.afterCopy, nil
}
