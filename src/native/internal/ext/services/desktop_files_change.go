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

// moveFile moves or renames a file or folder to a free path in an existing folder. It never replaces anything.
func (h *Handler) moveFile(raw json.RawMessage) (api.FileRef, error) {
	var args protocol.MoveFileArgs
	if err := decodeArgs(raw, &args); err != nil {
		return api.FileRef{}, err
	}
	if !filepath.IsAbs(args.From) || !filepath.IsAbs(args.To) {
		return api.FileRef{}, invalid("a file path must be absolute")
	}
	if h.deps.Files == nil {
		return api.FileRef{}, unavailable("files are not available in this build")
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
	if err := h.deps.Files.Rename(from, to); err != nil {
		return api.FileRef{}, notFound("cannot move %s: %v", filepath.Base(from), err)
	}
	info, err := h.deps.Files.Lstat(to)
	if err != nil {
		return api.FileRef{}, notFound("cannot read back %s", filepath.Base(to))
	}
	return fileRefOf(to, h.deps.Home, info.Size(), info.ModTime(), time.Time{}), nil
}

// checkMoveTarget refuses a move whose folder does not exist or whose destination is taken.
func (h *Handler) checkMoveTarget(to string) error {
	folder, err := h.deps.Files.Stat(filepath.Dir(to))
	if err != nil || !folder.IsDir() {
		return notFound("the folder of %s does not exist", filepath.Base(to))
	}
	if _, err := h.deps.Files.Lstat(to); err == nil {
		return invalid("%s already exists; a move never replaces anything", filepath.Base(to))
	}
	return nil
}

// trashFile moves a file or folder to the Trash after the user confirms. It never deletes permanently.
func (h *Handler) trashFile(ctx context.Context, raw json.RawMessage) error {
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
	if _, err := h.deps.Files.Lstat(path); err != nil {
		return notFound("%s does not exist", filepath.Base(path))
	}
	if err := h.confirmDestructive(ctx, "move "+files.DisplayPath(h.deps.Home, path)+" to the Trash"); err != nil {
		return err
	}
	if err := h.checkStillExpected(path, args.Expect); err != nil {
		return err
	}
	err := files.Trash(h.deps.Shell, h.deps.Home, path)
	if errors.Is(err, files.ErrNotAFile) {
		return invalid("%s cannot be moved to the Trash", files.DisplayPath(h.deps.Home, path))
	}
	return unsupportedAsUnavailable(err, "this system has no Trash")
}

// checkStillExpected refuses a change when expect names an item and another, or nothing, stands at path now.
func (h *Handler) checkStillExpected(path string, expect *platform.FileIdentity) error {
	if expect == nil {
		return nil
	}
	info, err := h.deps.Files.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("%s no longer exists", filepath.Base(path))
	}
	if err != nil || platform.FileIdentityOf(info) != *expect {
		return serviceError{
			failure: api.Failure{Code: api.CodeInvalid, Message: filepath.Base(path) + " changed since it was checked, so nothing was changed"},
			cause:   api.ErrInvalidInput,
		}
	}
	return nil
}
