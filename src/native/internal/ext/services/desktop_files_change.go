package services

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/files"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// moveFile moves or renames a file or folder to a free path in an existing folder. It never replaces anything: the
// rename itself refuses a taken name, so an item that appears after the check survives.
func (h *Handler) moveFile(ctx context.Context, raw json.RawMessage) (api.FileRef, error) {
	if err := requirePaletteActionOrProgram(protocol.RequestMethodOf(ctx), "moving a file"); err != nil {
		return api.FileRef{}, err
	}
	var args protocol.MoveFileArgs
	if err := decodeArgs(raw, &args); err != nil {
		return api.FileRef{}, err
	}
	if !filepath.IsAbs(args.From) || !filepath.IsAbs(args.To) {
		return api.FileRef{}, invalid("a file path must be absolute")
	}
	renamer, ok := h.deps.Files.(platform.NoReplaceRename)
	if !ok {
		return api.FileRef{}, unavailable("files cannot be moved in this build")
	}
	from, to := filepath.Clean(args.From), filepath.Clean(args.To)
	if err := h.checkMoveTarget(to); err != nil {
		return api.FileRef{}, err
	}
	if !h.actions.allow() {
		return api.FileRef{}, rateExceeded("file moves")
	}
	if err := h.checkStillExpected(from, args.Expect); err != nil {
		return api.FileRef{}, err
	}
	if err := renamer.RenameNoReplace(from, to); err != nil {
		return api.FileRef{}, moveFailure(from, to, err)
	}
	info, err := h.deps.Files.Lstat(to)
	if err != nil {
		return api.FileRef{}, notFound("cannot read back %s", filepath.Base(to))
	}
	return fileRefOf(to, h.deps.Home, info.Size(), info.ModTime(), time.Time{}), nil
}

func moveFailure(from, to string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return invalid("%s appeared before the move; a move never replaces anything, so nothing was moved", filepath.Base(to))
	case errors.Is(err, platform.ErrNoReplaceUnsupported):
		return unavailable("the volume of %s cannot move without the risk of replacing a file, so nothing was moved", filepath.Base(to))
	}
	return notFound("cannot move %s: %v", filepath.Base(from), err)
}

// checkMoveTarget refuses a move whose folder does not exist or whose destination is taken or cannot be read.
func (h *Handler) checkMoveTarget(to string) error {
	folder, err := h.deps.Files.Stat(filepath.Dir(to))
	if err != nil || !folder.IsDir() {
		return notFound("the folder of %s does not exist", filepath.Base(to))
	}
	_, err = h.deps.Files.Lstat(to)
	switch {
	case err == nil:
		return invalid("%s already exists; a move never replaces anything", filepath.Base(to))
	case !errors.Is(err, fs.ErrNotExist):
		return invalid("cannot check that %s is free: %v", filepath.Base(to), err)
	}
	return nil
}

// trashFile moves a file or folder to the Trash after the user confirms. It never deletes permanently. It binds the
// item before the question and acts only when that same item is still there after the answer.
func (h *Handler) trashFile(ctx context.Context, raw json.RawMessage) error {
	if err := requirePaletteActionOrProgram(protocol.RequestMethodOf(ctx), "moving a file to the Trash"); err != nil {
		return err
	}
	var args protocol.TrashFileArgs
	if err := decodeArgs(raw, &args); err != nil {
		return err
	}
	if !filepath.IsAbs(args.Path) {
		return invalid("a file path must be absolute")
	}
	if h.deps.Shell == nil || h.deps.Files == nil {
		return unavailable("files are not available in this build")
	}
	path := filepath.Clean(args.Path)
	asked, err := h.identityToTrash(path, args.Expect)
	if err != nil {
		return err
	}
	if err := h.confirmDestructive(ctx, "move "+files.DisplayPath(h.deps.Home, path)+" to the Trash"); err != nil {
		return err
	}
	if err := h.checkStillExpected(path, &asked); err != nil {
		return err
	}
	err = files.Trash(h.deps.Shell, h.deps.Home, path)
	if errors.Is(err, files.ErrNotAFile) {
		return invalid("%s cannot be moved to the Trash", files.DisplayPath(h.deps.Home, path))
	}
	return unsupportedAsUnavailable(err, "this system has no Trash")
}

// identityToTrash is the item the trash question is about: the one expect names, which must still be there, or the
// one at path now.
func (h *Handler) identityToTrash(path string, expect *platform.FileIdentity) (platform.FileIdentity, error) {
	if err := h.checkStillExpected(path, expect); err != nil {
		return platform.FileIdentity{}, err
	}
	identity, err := platform.ReadFileIdentity(h.deps.Files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return platform.FileIdentity{}, notFound("%s does not exist", filepath.Base(path))
	}
	if err != nil {
		return platform.FileIdentity{}, unavailable("cannot tell which item %s is: %v", filepath.Base(path), err)
	}
	return identity, nil
}

// checkStillExpected refuses a change when expect names an item and another, or nothing, stands at path now.
func (h *Handler) checkStillExpected(path string, expect *platform.FileIdentity) error {
	if expect == nil {
		return nil
	}
	current, err := platform.ReadFileIdentity(h.deps.Files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("%s no longer exists", filepath.Base(path))
	}
	if err != nil || current != *expect {
		return serviceError{
			failure: api.Failure{Code: api.CodeInvalid, Message: filepath.Base(path) + " changed since it was checked, so nothing was changed"},
			cause:   api.ErrInvalidInput,
		}
	}
	return nil
}
