// Package install writes and removes extension folders so that a reader never sees half of one. An install
// stages the files in a hidden folder, loads them as a bundle, and only then renames the folder into place.
// Replacements use recoverable hidden backups; uninstall trash is deleted by Sweep.
//
// Layer: ext. The package imports bundle, platform and the standard library only.
package install

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/platform"
)

const (
	stagingPrefix     = ".staging-"
	trashPrefix       = ".trash-"
	replacementPrefix = ".replacement-"
	archivePrefix     = ".displaced-"
	dirMode           = 0o700
	fileMode          = 0o600
)

// Install writes files as the extension id under root. The files must include extension.json and main.go,
// and the manifest must load cleanly with exactly this id. Cleanup errors can follow publication;
// callers needing that distinction use InstallContextResult.
func Install(files platform.FS, clock platform.Clock, root, id string, contents map[string][]byte) error {
	return InstallContext(context.Background(), files, clock, root, id, contents)
}

// InstallContext stages a candidate, then checks cancellation immediately before the first publication
// rename. Cancellation after that admission does not roll back an admitted installation.
func InstallContext(ctx context.Context, files platform.FS, clock platform.Clock, root, id string, contents map[string][]byte) error {
	_, err := InstallContextResult(ctx, files, clock, root, id, contents)
	return err
}

// InstallContextResult also reports whether the candidate became visible, even if later cleanup fails.
func InstallContextResult(ctx context.Context, files platform.FS, clock platform.Clock, root, id string, contents map[string][]byte) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	staging, _, err := Stage(files, clock, root, id, contents)
	if err != nil {
		return false, err
	}
	return Publish(ctx, files, clock, root, id, staging)
}

// Publish admits an already staged candidate. The caller owns the staging folder until this call,
// allowing conditional installers to revalidate the target after all staging I/O has completed.
// A cancelled publication discards staging; the result reports whether the candidate became visible.
func Publish(ctx context.Context, files platform.FS, clock platform.Clock, root, id, staging string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, errors.Join(err, Discard(files, staging))
	}
	return swapIn(files, clock, root, id, staging, nil)
}

// PublishChecked validates the displaced directory before publishing a replacement.
// A rejected directory is restored when possible and otherwise remains recoverable.
func PublishChecked(ctx context.Context, files platform.FS, clock platform.Clock, root, id, staging string, check func(string) error) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, errors.Join(err, Discard(files, staging))
	}
	return swapIn(files, clock, root, id, staging, check)
}

// Stage writes files into a hidden staging folder and checks that they load as id. It returns the staging folder
// and its loaded bundle. The caller publishes it with Install's swap or removes it with Discard. Nothing visible changes.
func Stage(files platform.FS, clock platform.Clock, root, id string, contents map[string][]byte) (string, bundle.Bundle, error) {
	nonce := strconv.FormatInt(clock.Now().UnixNano(), 36)
	staging := filepath.Join(root, stagingPrefix+id+"-"+nonce)
	if err := writeFolder(files, staging, contents); err != nil {
		_ = removeTree(files, staging)
		return "", bundle.Bundle{}, err
	}
	staged := bundle.Load(files, staging)
	if err := checkStaged(staged, id); err != nil {
		_ = removeTree(files, staging)
		return "", bundle.Bundle{}, err
	}
	return staging, staged, nil
}

// Discard removes a staging folder that will not be published. A missing folder is not an error.
func Discard(files platform.FS, staging string) error {
	return removeTree(files, staging)
}

// Uninstall removes the extension folder id. A missing folder is not an error.
func Uninstall(files platform.FS, clock platform.Clock, root, id string) error {
	if err := sweep(files, root, false); err != nil {
		return err
	}
	target := filepath.Join(root, id)
	if _, err := files.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	trash := filepath.Join(root, trashPrefix+id+"-"+strconv.FormatInt(clock.Now().UnixNano(), 36))
	if err := files.Rename(target, trash); err != nil {
		return fmt.Errorf("remove extension %s: %w", id, err)
	}
	return removeTree(files, trash)
}

// Sweep restores interrupted replacements when their target is absent, and removes staging and uninstall trash.
// When a target exists, replacement backups are marked as displaced for manual recovery.
func Sweep(files platform.FS, root string) error { return sweep(files, root, true) }

func sweep(files platform.FS, root string, cleanTemporary bool) error {
	entries, err := files.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var errs []error
	counts := make(map[string]int)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), replacementPrefix) {
			encoded, _, ok := strings.Cut(strings.TrimPrefix(entry.Name(), replacementPrefix), ".")
			if ok {
				counts[encoded]++
			}
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, replacementPrefix) {
			encoded, _, ok := strings.Cut(strings.TrimPrefix(name, replacementPrefix), ".")
			id, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
			if !ok || decodeErr != nil || len(id) == 0 || strings.ContainsAny(string(id), `/\`) || string(id) == "." || string(id) == ".." {
				continue
			}
			target := filepath.Join(root, string(id))
			if counts[encoded] > 1 {
				errs = append(errs, fmt.Errorf("ambiguous replacement backups for %s", id))
				continue
			}
			if _, statErr := files.Lstat(target); errors.Is(statErr, fs.ErrNotExist) {
				errs = append(errs, files.Rename(filepath.Join(root, name), target))
			} else if statErr != nil {
				errs = append(errs, statErr)
			} else {
				archive := filepath.Join(root, archivePrefix+strings.TrimPrefix(name, replacementPrefix))
				if _, archiveErr := files.Lstat(archive); !errors.Is(archiveErr, fs.ErrNotExist) {
					errs = append(errs, fmt.Errorf("displaced backup already exists or is inaccessible: %s", archive))
					continue
				}
				errs = append(errs, files.Rename(filepath.Join(root, name), archive))
			}
		} else if cleanTemporary && (strings.HasPrefix(name, stagingPrefix) || strings.HasPrefix(name, trashPrefix)) {
			errs = append(errs, removeTree(files, filepath.Join(root, name)))
		}
	}
	return errors.Join(errs...)
}

// checkStaged rejects a staged folder that does not load or that names another extension.
func checkStaged(staged bundle.Bundle, id string) error {
	if len(staged.Problems) > 0 {
		return fmt.Errorf("extension %s is not valid: %s", id, strings.Join(staged.Problems, "; "))
	}
	if staged.Manifest.ID != id {
		return fmt.Errorf("manifest id %q does not match the install id %q", staged.Manifest.ID, id)
	}
	return nil
}

// swapIn moves the staged folder to its final name, moving any previous version aside first and rolling
// back when the final rename fails.
func swapIn(files platform.FS, clock platform.Clock, root, id, staging string, check func(string) error) (bool, error) {
	if err := sweep(files, root, false); err != nil {
		return false, err
	}
	target := filepath.Join(root, id)
	base := base64.RawURLEncoding.EncodeToString([]byte(id)) + "." + strconv.FormatInt(clock.Now().UnixNano(), 36)
	for n := 0; ; n++ {
		candidate := base + "-" + strconv.Itoa(n)
		_, pendingErr := files.Lstat(filepath.Join(root, replacementPrefix+candidate))
		_, archiveErr := files.Lstat(filepath.Join(root, archivePrefix+candidate))
		if errors.Is(pendingErr, fs.ErrNotExist) && errors.Is(archiveErr, fs.ErrNotExist) {
			base = candidate
			break
		}
		if pendingErr != nil && !errors.Is(pendingErr, fs.ErrNotExist) {
			return false, pendingErr
		}
		if archiveErr != nil && !errors.Is(archiveErr, fs.ErrNotExist) {
			return false, archiveErr
		}
	}
	trash := filepath.Join(root, replacementPrefix+base)
	previousExists := false
	if _, err := files.Lstat(target); err == nil {
		previousExists = true
		if err := files.Rename(target, trash); err != nil {
			_ = removeTree(files, staging)
			return false, fmt.Errorf("replace extension %s: %w", id, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, errors.Join(err, removeTree(files, staging))
	}
	if previousExists && check != nil {
		if err := check(filepath.Base(trash)); err != nil {
			return false, errors.Join(err, files.Rename(trash, target))
		}
	}
	if err := files.Rename(staging, target); err != nil {
		var rollbackErr error
		if previousExists {
			rollbackErr = files.Rename(trash, target)
		}
		_ = removeTree(files, staging)
		return false, errors.Join(fmt.Errorf("install extension %s: %w", id, err), rollbackErr)
	}
	if previousExists {
		if check == nil {
			completed := filepath.Join(root, trashPrefix+base)
			if err := files.Rename(trash, completed); err != nil {
				return true, err
			}
			return true, removeTree(files, completed)
		}
		return true, files.Rename(trash, filepath.Join(root, archivePrefix+strings.TrimPrefix(filepath.Base(trash), replacementPrefix)))
	}
	return true, nil
}

func writeFolder(files platform.FS, dir string, contents map[string][]byte) error {
	if err := files.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	for name, data := range contents {
		if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return fmt.Errorf("file name %q must be a plain name", name)
		}
		if err := files.WriteFile(filepath.Join(dir, name), data, fileMode); err != nil {
			return err
		}
		if err := files.Sync(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// removeTree deletes a folder and everything in it, deepest entries first.
func removeTree(files platform.FS, dir string) error {
	var paths []string
	err := files.Walk(dir, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var errs []error
	for i := len(paths) - 1; i >= 0; i-- {
		errs = append(errs, files.Remove(paths[i]))
	}
	return errors.Join(errs...)
}
