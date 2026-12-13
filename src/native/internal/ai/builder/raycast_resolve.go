package builder

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// raycastDefaultRef is the branch of raycast/extensions a bare name or a store URL resolves against.
const raycastDefaultRef = "main"

// RaycastRef names one extension folder of the raycast/extensions repository at a git ref.
type RaycastRef struct {
	Name string `json:"name"`
	Ref  string `json:"ref"`
}

var (
	bareNamePattern    = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)?$`)
	raycastNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)
	raycastRefPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
)

var errRaycastUnresolved = errors.New("give a Raycast extension name such as kill-process, a raycast.com/<owner>/<name> store URL, or a github.com/raycast/extensions/tree/main/extensions/<name> URL; git refs with a slash, such as feature/x, are not supported")

// ResolveRaycastRef turns what a user typed into the extension folder it names: a bare name, an owner/name store path,
// a raycast.com store URL, a raycast://extensions deep link, or a link into the raycast/extensions repository. Names
// and refs are validated, so they can never steer a request to another path or repository.
func ResolveRaycastRef(input string) (RaycastRef, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return RaycastRef{}, errRaycastUnresolved
	}
	if isBareName(input) {
		return storeRef(pathSegments(input))
	}
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	parsed, err := url.Parse(input)
	if err != nil {
		return RaycastRef{}, errRaycastUnresolved
	}
	segments := pathSegments(parsed.Path)
	switch strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.") {
	case "raycast.com":
		return storeRef(segments)
	case "extensions":
		if parsed.Scheme == "raycast" {
			return storeRef(segments)
		}
	case "github.com":
		return githubRef(segments)
	case "raw.githubusercontent.com":
		return rawRef(segments)
	}
	return RaycastRef{}, errRaycastUnresolved
}

// isBareName reports whether input has no host part: a name, or an owner/name store path.
func isBareName(input string) bool {
	if strings.Contains(input, "://") || !bareNamePattern.MatchString(input) {
		return false
	}
	return !strings.Contains(strings.SplitN(input, "/", 2)[0], ".")
}

func pathSegments(path string) []string {
	var out []string
	for _, segment := range strings.Split(path, "/") {
		if segment != "" {
			out = append(out, segment)
		}
	}
	return out
}

// storeRef reads <owner>/<name>: the store's package name is the extension's folder in the repository.
func storeRef(segments []string) (RaycastRef, error) {
	if len(segments) >= 2 && segments[0] == "extensions" {
		segments = segments[1:]
	}
	if len(segments) < 1 || len(segments) > 2 {
		return RaycastRef{}, errRaycastUnresolved
	}
	return validRaycastRef(segments[len(segments)-1], raycastDefaultRef)
}

// githubRef reads raycast/extensions/(tree|blob)/<ref>/extensions/<name>/…, or just raycast/extensions/extensions/<name>.
func githubRef(segments []string) (RaycastRef, error) {
	if len(segments) < 2 || !strings.EqualFold(segments[0], "raycast") || !strings.EqualFold(segments[1], "extensions") {
		return RaycastRef{}, errors.New("only the raycast/extensions repository is supported")
	}
	rest := segments[2:]
	ref := raycastDefaultRef
	if len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
		ref, rest = rest[1], rest[2:]
	}
	if len(rest) < 2 || rest[0] != "extensions" {
		return RaycastRef{}, errRaycastUnresolved
	}
	return validRaycastRef(rest[1], ref)
}

// rawRef reads raw.githubusercontent.com/raycast/extensions/<ref>/extensions/<name>/…
func rawRef(segments []string) (RaycastRef, error) {
	if len(segments) < 5 || !strings.EqualFold(segments[0], "raycast") || !strings.EqualFold(segments[1], "extensions") || segments[3] != "extensions" {
		return RaycastRef{}, errRaycastUnresolved
	}
	return validRaycastRef(segments[4], segments[2])
}

func validRaycastRef(name, ref string) (RaycastRef, error) {
	name = strings.ToLower(name)
	if !raycastNamePattern.MatchString(name) || strings.Contains(name, "..") {
		return RaycastRef{}, fmt.Errorf("%q is not a Raycast extension name", name)
	}
	if !raycastRefPattern.MatchString(ref) || strings.Contains(ref, "..") {
		return RaycastRef{}, fmt.Errorf("%q is not a supported git ref: use a branch name without a slash, a tag or a commit SHA", ref)
	}
	return RaycastRef{Name: name, Ref: ref}, nil
}
