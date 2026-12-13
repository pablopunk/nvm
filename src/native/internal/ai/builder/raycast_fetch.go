package builder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Bounds on what one fetch reads, so a result fits one tool result and a fetch stays within GitHub's anonymous rate
// limit (60 API calls an hour): the listings are API calls, the files come from the raw host.
const (
	raycastMaxFileBytes    = 24 << 10
	raycastMaxTotalBytes   = 96 << 10
	raycastMaxFiles        = 40
	raycastMaxListings     = 12
	raycastMaxListingBytes = 256 << 10
	raycastMaxIcons        = 20
	raycastMaxPrefsBytes   = 8 << 10
)

const (
	githubAPIBase = "https://api.github.com/repos/raycast/extensions/contents/"
	githubRawBase = "https://raw.githubusercontent.com/raycast/extensions/"
	githubWebBase = "https://github.com/raycast/extensions/tree/"
)

// HTTPGetter fetches one public URL with GET and returns its status and body, failing when the body is longer than
// limit bytes. The composition root fills it with the app's public-address HTTP port.
type HTTPGetter func(ctx context.Context, url string, limit int64) (status int, body []byte, err error)

// PublicGetter reads URLs through h, the public-address HTTP port, so a fetch can reach no private address. A nil h
// answers that the app has no public web access.
func PublicGetter(h platform.HTTP) HTTPGetter {
	return func(ctx context.Context, url string, limit int64) (int, []byte, error) {
		if h == nil {
			return 0, nil, errors.New("no public web access")
		}
		return platform.Fetch(ctx, h, url, limit)
	}
}

// RaycastCommand is one command of a Raycast extension's package.json.
type RaycastCommand struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Subtitle    string          `json:"subtitle,omitempty"`
	Description string          `json:"description,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	Interval    string          `json:"interval,omitempty"`
	Arguments   json.RawMessage `json:"arguments,omitempty"`
	Preferences json.RawMessage `json:"preferences,omitempty"`
}

// RaycastFile is one text source file, possibly shorter than the file when the total cap cut it.
type RaycastFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// RaycastExtension is what a fetch returns: the manifest facts a port needs, the sources that fit the caps, and what
// did not fit. It holds plain data only, so it crosses a process boundary as JSON.
type RaycastExtension struct {
	Name         string           `json:"name"`
	Ref          string           `json:"ref"`
	SourceURL    string           `json:"sourceUrl"`
	Title        string           `json:"title,omitempty"`
	Description  string           `json:"description,omitempty"`
	Author       string           `json:"author,omitempty"`
	License      string           `json:"license,omitempty"`
	Platforms    []string         `json:"platforms,omitempty"`
	Categories   []string         `json:"categories,omitempty"`
	Dependencies []string         `json:"dependencies,omitempty"`
	Preferences  json.RawMessage  `json:"preferences,omitempty"`
	Commands     []RaycastCommand `json:"commands"`
	Icons        []string         `json:"icons,omitempty"`
	Readme       string           `json:"readme,omitempty"`
	Files        []RaycastFile    `json:"files"`
	Skipped      []string         `json:"skipped,omitempty"`
	Notes        []string         `json:"notes,omitempty"`
	TotalBytes   int              `json:"totalBytes"`
}

type raycastPackage struct {
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Author       string            `json:"author"`
	License      string            `json:"license"`
	Platforms    []string          `json:"platforms"`
	Categories   []string          `json:"categories"`
	Preferences  json.RawMessage   `json:"preferences"`
	Commands     []RaycastCommand  `json:"commands"`
	Dependencies map[string]string `json:"dependencies"`
}

type githubEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

var raycastTextExtensions = map[string]bool{".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".json": true, ".md": true, ".txt": true}

var raycastIconExtensions = map[string]bool{".png": true, ".svg": true, ".jpg": true, ".jpeg": true, ".ico": true}

// raycastFetch holds one fetch's state: the getter, the extension being filled and the bytes spent.
type raycastFetch struct {
	get      HTTPGetter
	ref      RaycastRef
	root     string
	listings int
	// factsBytes is the size of the manifest facts as rendered, which the total cap counts with the sources.
	factsBytes int
	out        RaycastExtension
}

// FetchRaycastExtension reads the extension ref names from raycast/extensions through get: its package.json, README
// and text sources under src, the icon paths under assets. Every file, the file count and the total are capped; what
// the caps leave out is named in Skipped.
func FetchRaycastExtension(ctx context.Context, get HTTPGetter, ref RaycastRef) (RaycastExtension, error) {
	f := &raycastFetch{get: get, ref: ref, root: "extensions/" + ref.Name}
	f.out = RaycastExtension{Name: ref.Name, Ref: ref.Ref, SourceURL: githubWebBase + ref.Ref + "/" + f.root, Commands: []RaycastCommand{}, Files: []RaycastFile{}}
	rootEntries, err := f.list(ctx, f.root)
	if err != nil {
		return RaycastExtension{}, err
	}
	if err := f.readManifest(ctx, rootEntries); err != nil {
		return RaycastExtension{}, err
	}
	f.readReadme(ctx, rootEntries)
	f.readIcons(ctx, rootEntries)
	f.readSources(ctx)
	f.out.TotalBytes = f.spent()
	return f.out, ctx.Err()
}

// spent is what the result holds so far: the manifest facts, the README and the sources, all under the total cap.
func (f *raycastFetch) spent() int {
	total := f.factsBytes + len(f.out.Readme)
	for _, file := range f.out.Files {
		total += len(file.Content)
	}
	return total
}

// list reads one folder through the contents API. A missing folder is the answer for an unknown extension.
func (f *raycastFetch) list(ctx context.Context, dir string) ([]githubEntry, error) {
	if f.listings >= raycastMaxListings {
		return nil, errors.New("the extension has more folders than one fetch reads")
	}
	f.listings++
	status, body, err := f.get(ctx, githubAPIBase+escapePath(dir)+"?ref="+url.QueryEscape(f.ref.Ref), raycastMaxListingBytes)
	switch {
	case err != nil:
		return nil, fmt.Errorf("could not reach GitHub: %w", err)
	case status == 404 && dir == f.root:
		return nil, fmt.Errorf("raycast/extensions has no %s at %s. A store URL's name can differ from the repository folder: "+
			"ask the user to paste the extension's github.com/raycast/extensions/tree/<ref>/extensions/<folder> URL", dir, f.ref.Ref)
	case status == 404:
		return nil, fmt.Errorf("raycast/extensions has no %s at %s", dir, f.ref.Ref)
	case status == 403 || status == 429:
		return nil, errors.New("GitHub's anonymous rate limit is spent; tell the user to try again in a few minutes")
	case status != 200:
		return nil, fmt.Errorf("GitHub answered %d for %s", status, dir)
	}
	var entries []githubEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	return entries, nil
}

// readFile reads one file from the raw host, at most limit bytes.
func (f *raycastFetch) readFile(ctx context.Context, filePath string, limit int64) (string, error) {
	status, body, err := f.get(ctx, githubRawBase+url.PathEscape(f.ref.Ref)+"/"+escapePath(filePath), limit)
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("GitHub answered %d for %s", status, filePath)
	}
	return string(body), nil
}

func (f *raycastFetch) readManifest(ctx context.Context, entries []githubEntry) error {
	manifest, ok := findEntry(entries, "package.json")
	if !ok {
		return fmt.Errorf("%s has no package.json: it is not a Raycast extension", f.root)
	}
	text, err := f.readFile(ctx, manifest.Path, raycastMaxFileBytes)
	if err != nil {
		return fmt.Errorf("could not read package.json: %w", err)
	}
	var pkg raycastPackage
	if err := json.Unmarshal([]byte(text), &pkg); err != nil {
		return fmt.Errorf("package.json is not valid JSON: %w", err)
	}
	f.out.Title, f.out.Description, f.out.Author, f.out.License = pkg.Title, pkg.Description, pkg.Author, pkg.License
	f.out.Platforms, f.out.Categories, f.out.Commands = pkg.Platforms, pkg.Categories, pkg.Commands
	f.out.Preferences = f.capRawFact("package.json preferences", pkg.Preferences)
	for i := range f.out.Commands {
		command := &f.out.Commands[i]
		command.Arguments = f.capRawFact("package.json command "+command.Name+" arguments", command.Arguments)
		command.Preferences = f.capRawFact("package.json command "+command.Name+" preferences", command.Preferences)
	}
	for name := range pkg.Dependencies {
		f.out.Dependencies = append(f.out.Dependencies, name)
	}
	sort.Strings(f.out.Dependencies)
	facts, _ := json.MarshalIndent(f.out, "", "  ")
	f.factsBytes = len(facts)
	if pkg.License == "" {
		if _, ok := findEntry(entries, "LICENSE"); !ok {
			f.out.Notes = append(f.out.Notes, "package.json names no license; the repository is MIT, so credit the author")
		}
	}
	return nil
}

// capRawFact keeps raw manifest JSON up to raycastMaxPrefsBytes and names in Skipped what it drops.
func (f *raycastFetch) capRawFact(label string, raw json.RawMessage) json.RawMessage {
	if len(raw) <= raycastMaxPrefsBytes {
		return raw
	}
	f.out.Skipped = append(f.out.Skipped, fmt.Sprintf("%s: %d bytes, over the %d byte cap", label, len(raw), raycastMaxPrefsBytes))
	return nil
}

func (f *raycastFetch) readReadme(ctx context.Context, entries []githubEntry) {
	readme, ok := findEntry(entries, "README.md")
	if !ok {
		return
	}
	if readme.Size > raycastMaxFileBytes || f.spent()+int(readme.Size) > raycastMaxTotalBytes {
		f.out.Skipped = append(f.out.Skipped, "README.md: over the size cap")
		return
	}
	text, err := f.readFile(ctx, readme.Path, raycastMaxFileBytes)
	if err != nil {
		f.out.Skipped = append(f.out.Skipped, "README.md: "+err.Error())
		return
	}
	f.out.Readme = text
}

// readIcons lists the image paths under assets: the model reads the names, never the bytes.
func (f *raycastFetch) readIcons(ctx context.Context, entries []githubEntry) {
	assets, ok := findEntry(entries, "assets")
	if !ok || assets.Type != "dir" {
		return
	}
	icons, err := f.list(ctx, assets.Path)
	if err != nil {
		return
	}
	for _, icon := range icons {
		if icon.Type == "file" && raycastIconExtensions[strings.ToLower(path.Ext(icon.Name))] && len(f.out.Icons) < raycastMaxIcons {
			f.out.Icons = append(f.out.Icons, strings.TrimPrefix(icon.Path, f.root+"/"))
		}
	}
}

// readSources walks src breadth first and reads the text files the caps allow, command entry files first.
func (f *raycastFetch) readSources(ctx context.Context) {
	files := f.sourceFiles(ctx)
	sort.SliceStable(files, func(i, j int) bool { return f.commandRank(files[i].Path) < f.commandRank(files[j].Path) })
	for _, file := range files {
		display := strings.TrimPrefix(file.Path, f.root+"/")
		switch {
		case !raycastTextExtensions[strings.ToLower(path.Ext(file.Name))]:
			f.out.Skipped = append(f.out.Skipped, display+": not a text file")
		case file.Size > raycastMaxFileBytes:
			f.out.Skipped = append(f.out.Skipped, fmt.Sprintf("%s: %d bytes, over the %d byte file cap", display, file.Size, raycastMaxFileBytes))
		case len(f.out.Files) >= raycastMaxFiles || f.spent()+int(file.Size) > raycastMaxTotalBytes:
			f.out.Skipped = append(f.out.Skipped, display+": over the total size cap")
		default:
			f.addSource(ctx, file, display)
		}
	}
}

func (f *raycastFetch) addSource(ctx context.Context, file githubEntry, display string) {
	text, err := f.readFile(ctx, file.Path, raycastMaxFileBytes)
	if err != nil {
		f.out.Skipped = append(f.out.Skipped, display+": "+err.Error())
		return
	}
	f.out.Files = append(f.out.Files, RaycastFile{Path: display, Content: text})
}

// sourceFiles lists every file under src, a folder at a time.
func (f *raycastFetch) sourceFiles(ctx context.Context) []githubEntry {
	var files []githubEntry
	queue := []string{f.root + "/src"}
	for len(queue) > 0 && ctx.Err() == nil {
		dir := queue[0]
		queue = queue[1:]
		entries, err := f.list(ctx, dir)
		if err != nil {
			f.out.Skipped = append(f.out.Skipped, strings.TrimPrefix(dir, f.root+"/")+": "+err.Error())
			continue
		}
		for _, entry := range entries {
			switch {
			case entry.Type == "dir" && entry.Name != "node_modules":
				queue = append(queue, entry.Path)
			case entry.Type == "file":
				files = append(files, entry)
			}
		}
	}
	return files
}

// commandRank orders a command's entry file before the helpers, so the caps cut helpers first.
func (f *raycastFetch) commandRank(filePath string) int {
	base := strings.TrimSuffix(path.Base(filePath), path.Ext(filePath))
	for _, command := range f.out.Commands {
		if command.Name == base && path.Dir(filePath) == f.root+"/src" {
			return 0
		}
	}
	return 1
}

func findEntry(entries []githubEntry, name string) (githubEntry, bool) {
	for _, entry := range entries {
		if strings.EqualFold(entry.Name, name) || (name == "LICENSE" && strings.HasPrefix(strings.ToUpper(entry.Name), "LICENSE")) {
			return entry, true
		}
	}
	return githubEntry{}, false
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
