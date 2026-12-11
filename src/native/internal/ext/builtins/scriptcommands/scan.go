package scriptcommands

import (
	"crypto/sha1"
	"encoding/hex"
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// DefaultDirectory is the folder every installation scans.
const DefaultDirectory = "~/.config/nevermind/scripts"

// DirectoriesSettingID is the setting that lists more folders to scan, separated by commas.
const DirectoriesSettingID = "directories"

// Scan limits: a folder of scripts is small, and a header is read from a small text file.
const (
	scanDepth    = 2
	scanLimit    = 300
	maxScriptLen = 256 << 10
)

// Script is one script command found on disk.
type Script struct {
	ID     string
	Path   string
	Header Header
}

// directories are the folders to scan: the default one, then the ones the setting lists, without repeats.
func directories(ctx api.Context) []string {
	var listed string
	_ = ctx.Settings().Get(DirectoriesSettingID, &listed)
	return splitDirectories(listed)
}

// splitDirectories is the default folder followed by the comma separated ones, each once.
func splitDirectories(listed string) []string {
	out := []string{DefaultDirectory}
	for _, one := range strings.Split(listed, ",") {
		one = strings.TrimSpace(one)
		if one != "" && !contains(out, one) {
			out = append(out, one)
		}
	}
	return out
}

func contains(list []string, item string) bool {
	for _, one := range list {
		if one == item {
			return true
		}
	}
	return false
}

// scriptID is the stable command id of the script at path.
func scriptID(path string) string {
	sum := sha1.Sum([]byte(path))
	return "script-" + hex.EncodeToString(sum[:6])
}

// scan finds the script commands in the folders: the files that declare a title and a valid mode in their header.
// A file that cannot be read or does not declare them is skipped, so a folder may hold other files.
func scan(ctx api.Context, roots []string) []Script {
	files := ctx.Desktop().Files()
	found, err := files.Find(roots, api.FindOptions{Kind: "file", Depth: scanDepth, Limit: scanLimit, SortBy: "name", Order: "asc"})
	if err != nil {
		return nil
	}
	var scripts []Script
	for _, file := range found {
		if strings.HasPrefix(filepath.Base(file.Path), ".") || file.Size > maxScriptLen {
			continue
		}
		text, err := files.ReadText(file.Path)
		if err != nil {
			continue
		}
		if header, err := ParseHeader(text); err == nil {
			scripts = append(scripts, Script{ID: scriptID(file.Path), Path: file.Path, Header: header})
		}
	}
	return scripts
}

// scriptByID finds the script whose command id is id.
func scriptByID(ctx api.Context, id string) (Script, bool) {
	for _, script := range scan(ctx, directories(ctx)) {
		if script.ID == id {
			return script, true
		}
	}
	return Script{}, false
}
