package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// maxWriteBytes is the largest binary file one call writes. The data travels base64-encoded in one protocol line,
// which the host caps at protocol.MaxLineBytes, so the cap leaves room for the encoding and the envelope.
const maxWriteBytes = 512 << 10

// writeBytes saves raw bytes as a file in an existing folder. It fails when the file exists unless overwrite is set,
// and it replaces the file atomically: the bytes go to a temporary file in the same folder, then rename.
func (h *Handler) writeBytes(ctx context.Context, raw json.RawMessage) (api.FileRef, error) {
	var args protocol.WriteBytesArgs
	if err := decodeArgs(raw, &args); err != nil {
		return api.FileRef{}, err
	}
	return h.writeContent(ctx, args.Path, args.Data, args.Overwrite, nil)
}

// writeText saves UTF-8 text the same way writeBytes saves bytes.
func (h *Handler) writeText(ctx context.Context, raw json.RawMessage) (api.FileRef, error) {
	var args protocol.WriteFileTextArgs
	if err := decodeArgs(raw, &args); err != nil {
		return api.FileRef{}, err
	}
	return h.writeContent(ctx, args.Path, []byte(args.Text), args.Overwrite, args.Expect)
}

// writeContent is the shared write of writeBytes and writeText: the path must be absolute and its folder must exist. A
// new file claims its name atomically, so a file that appears meanwhile is never replaced; an overwrite with expect set
// replaces only the file expect names.
func (h *Handler) writeContent(ctx context.Context, rawPath string, data []byte, overwrite bool, expect *platform.FileIdentity) (api.FileRef, error) {
	if !filepath.IsAbs(rawPath) {
		return api.FileRef{}, invalid("a file path must be absolute")
	}
	if len(data) > maxWriteBytes {
		return api.FileRef{}, invalid("a file write is limited to %d bytes per call", maxWriteBytes)
	}
	if h.deps.Files == nil {
		return api.FileRef{}, unavailable("files are not available in this build")
	}
	path := filepath.Clean(rawPath)
	if err := h.refuseHostOwnedPath(path); err != nil {
		return api.FileRef{}, err
	}
	if err := h.checkWritableTarget(path, overwrite); err != nil {
		return api.FileRef{}, err
	}
	if !h.actions.allow() {
		return api.FileRef{}, rateExceeded("file writes")
	}
	if err := h.storeContent(ctx, path, data, overwrite, expect); err != nil {
		return api.FileRef{}, fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	info, err := h.deps.Files.Stat(path)
	if err != nil {
		return api.FileRef{}, fmt.Errorf("read back %s: %w", filepath.Base(path), err)
	}
	return fileRefOf(path, h.deps.Home, info.Size(), info.ModTime(), time.Time{}), nil
}

// checkWritableTarget refuses a write whose folder does not exist, or whose file exists without overwrite. It never
// creates folders.
func (h *Handler) checkWritableTarget(path string, overwrite bool) error {
	folder, err := h.deps.Files.Stat(filepath.Dir(path))
	if err != nil || !folder.IsDir() {
		return notFound("the folder of %s does not exist", filepath.Base(path))
	}
	if _, err := h.deps.Files.Lstat(path); err == nil && !overwrite {
		return serviceError{
			failure: api.Failure{Code: api.CodeInvalid, Message: fmt.Sprintf("%s already exists; pass overwrite to replace it", filepath.Base(path))},
			cause:   api.ErrInvalidInput,
		}
	}
	return nil
}

// storeContent writes a new file under a name it claims, or replaces the file expect names, or any file when expect is
// nil.
func (h *Handler) storeContent(ctx context.Context, path string, data []byte, overwrite bool, expect *platform.FileIdentity) error {
	if !overwrite {
		return h.deps.Files.CreateExclusive(path, data, fs.FileMode(0o644))
	}
	if err := h.checkStillExpected(path, expect); err != nil {
		return err
	}
	return h.replaceFile(ctx, path, data, expect)
}

// replaceFile stages data in a file with a random name that it creates exclusively beside path, gives it the
// permissions of the file it replaces, flushes it, checks the file it replaces once more and renames the staged file
// over path. A file replaced in the instant between that last check and the rename is not detected.
func (h *Handler) replaceFile(ctx context.Context, path string, data []byte, expect *platform.FileIdentity) error {
	stream, ok := h.deps.Files.(platform.ModedStreamFiles)
	if !ok {
		return unavailable("files cannot be replaced safely in this build")
	}
	stillExpected := func() error { return h.checkStillExpected(path, expect) }
	_, err := stream.WriteStreamWithMode(ctx, path, bytes.NewReader(data), int64(len(data)), true, replacedPermissions(expect), stillExpected)
	return err
}

// replacedPermissions are the permission bits a replaced file keeps: those of the file it replaces when known.
func replacedPermissions(expect *platform.FileIdentity) fs.FileMode {
	if expect == nil {
		return 0o644
	}
	return fs.FileMode(expect.Mode).Perm()
}
