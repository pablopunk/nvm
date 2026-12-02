package codemode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/guard"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

var (
	errFilesUnavailable  = errors.New("files cannot be changed in this build")
	errChangedSinceAsked = errors.New("it changed since the user was asked, so nothing was changed; read it again and ask again")
)

// fileHost is what the gate checks a file change against: the path guard over the home folder and the file system.
type fileHost struct {
	guard *guard.Guard
	fs    platform.FS
}

// newFileHost is the file host over home, or nil when there is no home folder or file system.
func newFileHost(home string, files platform.FS, canonicalize func(string) (string, error)) *fileHost {
	if home == "" || files == nil || canonicalize == nil {
		return nil
	}
	return &fileHost{guard: guard.New(guard.Config{Home: home, Roots: []string{home}}, canonicalize), fs: files}
}

// filePlan is a file change as the host prepared it: the paths as the program spelled them and as they resolved, the
// text of a write, and the identity of the item the change takes or replaces, which the question showed.
type filePlan struct {
	rawPath, rawTo string
	path, to       string
	text           string
	folder         bool
	// taken is the item the change acts on, and replaced the file a write replaces; nil when there is none.
	taken    *platform.FileIdentity
	replaced *platform.FileIdentity
}

func (p filePlan) kind() string {
	if p.folder {
		return "the folder"
	}
	return "the file"
}

func (p filePlan) replacedAt() time.Time {
	return time.Unix(0, p.replaced.ModTimeNs)
}

// prepareFileWrite checks the path and the text, finds whether the write creates or replaces a file, and makes the call
// the one the host runs: the resolved path, overwrite only when a file stands there, and that file's identity.
func prepareFileWrite(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.WriteFileTextArgs
	_ = json.Unmarshal(call.Args, &args)
	if g.files == nil {
		return call, errFilesUnavailable
	}
	if err := checkShowableText(args.Text); err != nil {
		return call, err
	}
	path, err := g.files.changeablePath(args.Path)
	if err != nil {
		return call, err
	}
	plan := filePlan{rawPath: args.Path, path: path, text: args.Text}
	existing, err := g.files.identity(path)
	if err != nil {
		return call, err
	}
	switch {
	case existing != nil && existing.Mode&uint32(fs.ModeType) != 0:
		return call, fmt.Errorf("%s is not a file", quotedPath(path))
	case existing != nil && !args.Overwrite:
		return call, fmt.Errorf("%s already exists; pass overwrite true to replace it", quotedPath(path))
	case existing == nil:
		if err := g.files.requireFolder(filepath.Dir(path)); err != nil {
			return call, err
		}
	}
	plan.replaced, plan.taken = existing, existing
	keepPlan(g, plan)
	call.Args, _ = json.Marshal(protocol.WriteFileTextArgs{Path: path, Text: args.Text, Overwrite: existing != nil, Expect: existing})
	return call, nil
}

// prepareFileMove checks both paths, that the item exists and that its destination is free in an existing folder.
func prepareFileMove(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.MoveFileArgs
	_ = json.Unmarshal(call.Args, &args)
	if g.files == nil {
		return call, errFilesUnavailable
	}
	plan, err := g.files.existingItem(args.From)
	if err != nil {
		return call, err
	}
	plan.rawTo = args.To
	if plan.to, err = g.files.changeablePath(args.To); err != nil {
		return call, err
	}
	taken, err := g.files.identity(plan.to)
	if err != nil {
		return call, err
	}
	if taken != nil {
		return call, fmt.Errorf("%s already exists; a move never replaces anything", quotedPath(plan.to))
	}
	if err := g.files.requireFolder(filepath.Dir(plan.to)); err != nil {
		return call, err
	}
	keepPlan(g, plan)
	call.Args, _ = json.Marshal(protocol.MoveFileArgs{From: plan.path, To: plan.to, Expect: plan.taken})
	return call, nil
}

// prepareFileTrash checks the path and that the item exists.
func prepareFileTrash(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.TrashFileArgs
	_ = json.Unmarshal(call.Args, &args)
	if g.files == nil {
		return call, errFilesUnavailable
	}
	plan, err := g.files.existingItem(args.Path)
	if err != nil {
		return call, err
	}
	keepPlan(g, plan)
	call.Args, _ = json.Marshal(protocol.TrashFileArgs{Path: plan.path, Expect: plan.taken})
	return call, nil
}

// existingItem is the plan of a change that takes the item at raw, which must exist where a change may act.
func (h *fileHost) existingItem(raw string) (filePlan, error) {
	path, err := h.changeablePath(raw)
	if err != nil {
		return filePlan{}, err
	}
	taken, err := h.identity(path)
	if err != nil {
		return filePlan{}, err
	}
	if taken == nil {
		return filePlan{}, fmt.Errorf("%s does not exist", quotedPath(path))
	}
	return filePlan{rawPath: raw, path: path, taken: taken, folder: fs.FileMode(taken.Mode).IsDir()}, nil
}

// changeablePath is raw resolved, when the guard lets a change act there, the question can show it exactly and it is
// on the home folder's volume.
func (h *fileHost) changeablePath(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("a path is required")
	}
	if err := checkShowablePath(raw); err != nil {
		return "", err
	}
	path, decision := h.guard.CheckChange(raw, h.guard.Home())
	if !decision.Allow {
		return "", fmt.Errorf("%s: %s", quotedPath(raw), decision.Reason)
	}
	if err := checkShowablePath(path); err != nil {
		return "", err
	}
	if err := h.checkOnHomeVolume(path); err != nil {
		return "", err
	}
	return path, nil
}

// checkOnHomeVolume refuses a path whose item, or nearest existing folder, is on another volume than the home folder,
// such as a disk or a share mounted below it: that is not a plain home folder.
func (h *fileHost) checkOnHomeVolume(path string) error {
	home, err := platform.ReadFileIdentity(h.fs, h.guard.Home())
	if err != nil {
		return fmt.Errorf("cannot tell which volume the home folder is on, so nothing is changed: %v", err)
	}
	nearest, err := h.nearestExistingIdentity(path)
	if err != nil {
		return fmt.Errorf("cannot tell which volume %s is on, so nothing is changed", quotedPath(path))
	}
	if nearest.Device != home.Device {
		return fmt.Errorf("%s is on another disk or volume than the home folder; changes stay on the home folder's volume", quotedPath(path))
	}
	return nil
}

// nearestExistingIdentity is the identity of the item at path, or of its nearest existing parent folder.
func (h *fileHost) nearestExistingIdentity(path string) (platform.FileIdentity, error) {
	current := path
	for {
		identity, err := platform.ReadFileIdentity(h.fs, current)
		parent := filepath.Dir(current)
		if !errors.Is(err, fs.ErrNotExist) || parent == current {
			return identity, err
		}
		current = parent
	}
}

// identity is the identity of the item at path, or nil when nothing is there.
func (h *fileHost) identity(path string) (*platform.FileIdentity, error) {
	identity, err := platform.ReadFileIdentity(h.fs, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %v", quotedPath(path), err)
	}
	return &identity, nil
}

func (h *fileHost) requireFolder(path string) error {
	info, err := h.fs.Stat(path)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("the folder %s does not exist; changes never create folders", quotedPath(path))
	}
	return nil
}

// stillAsAsked checks the plan again right before the change: each path must still resolve where the question showed,
// the item it takes must be the same one, and a destination or a new file's name must still be free.
func (h *fileHost) stillAsAsked(plan filePlan) error {
	if h == nil {
		return errFilesUnavailable
	}
	if err := h.resolvesTo(plan.rawPath, plan.path); err != nil {
		return err
	}
	if current, err := h.identity(plan.path); err != nil || !sameIdentity(current, plan.taken) {
		return errChangedSinceAsked
	}
	if plan.rawTo == "" {
		return nil
	}
	if err := h.resolvesTo(plan.rawTo, plan.to); err != nil {
		return err
	}
	if taken, err := h.identity(plan.to); err != nil || taken != nil {
		return errors.Join(errChangedSinceAsked, err)
	}
	return nil
}

func (h *fileHost) resolvesTo(raw, want string) error {
	path, err := h.changeablePath(raw)
	if err != nil {
		return err
	}
	if path != want {
		return errChangedSinceAsked
	}
	return nil
}

func sameIdentity(a, b *platform.FileIdentity) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
