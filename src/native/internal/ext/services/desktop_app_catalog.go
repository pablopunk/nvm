package services

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// appCatalog is every installed app the host lists, each install once, two installs of one name included: the index
// when the app lifecycle is wired, and the platform's own listing otherwise. While the index has no usable listing yet
// it fails as unavailable, so a caller retries instead of reading an empty list as "no apps".
func (h *Handler) appCatalog() ([]appfeature.App, error) {
	if h.deps.Apps != nil {
		if err := h.deps.Apps.CatalogReady(); err != nil {
			return nil, unavailable("%s", err.Error())
		}
		return h.deps.Apps.IndexedApps(), nil
	}
	listed, err := h.deps.Shell.InstalledApps()
	if err != nil {
		return nil, fmt.Errorf("list the installed apps: %w", err)
	}
	out := make([]appfeature.App, 0, len(listed))
	for _, app := range listed {
		out = append(out, appfeature.App{ID: app.ID, Name: app.Name, Path: app.Path})
	}
	return out, nil
}

// atMostListed is the first maxListedApps apps of list, the most one listing answers.
func atMostListed(list []appfeature.App) []appfeature.App {
	return list[:min(len(list), maxListedApps)]
}

// appsNamed keeps the apps whose name contains query, ignoring case, with the apps named exactly query first, so a
// listing cut at its limit never drops an exact match behind partial ones.
func appsNamed(list []appfeature.App, query string) []appfeature.App {
	needle := strings.ToLower(strings.TrimSpace(query))
	out := []appfeature.App{}
	for _, app := range list {
		if strings.Contains(strings.ToLower(app.Name), needle) {
			out = append(out, app)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return namedExactly(out[i], needle) && !namedExactly(out[j], needle)
	})
	return out
}

func namedExactly(app appfeature.App, lowerName string) bool {
	return strings.ToLower(strings.TrimSpace(app.Name)) == lowerName
}

// indexedApp returns the installed app whose launch target is target. Only apps the host lists can be launched, quit
// or read, so an extension cannot start an arbitrary binary by naming its path. A filesystem target matches after
// cleaning; any other target, such as a Windows shell:AppsFolder item, matches only as the exact text the host listed.
func (h *Handler) indexedApp(target string) (platform.App, error) {
	if strings.TrimSpace(target) == "" {
		return platform.App{}, invalid("an app path is required")
	}
	catalog, err := h.appCatalog()
	if err != nil {
		return platform.App{}, err
	}
	if app, found := catalogApp(catalog, target); found {
		return platform.App{ID: app.ID, Name: app.Name, Path: app.Path}, nil
	}
	if !filepath.IsAbs(target) {
		return platform.App{}, invalid("an app path must be absolute, or a shell item the host lists")
	}
	return platform.App{}, notFound("no installed app is at %s", target)
}

// listedApps returns the indexed apps among paths, read from one catalog listing. A path the index does not list is
// left out; a catalog with no listing yet fails, so "not running" never stands for "not known yet".
func (h *Handler) listedApps(paths []string) ([]appfeature.App, error) {
	catalog, err := h.appCatalog()
	if err != nil {
		return nil, err
	}
	var out []appfeature.App
	for _, path := range paths {
		if app, found := catalogApp(catalog, path); found {
			out = append(out, app)
		}
	}
	return out, nil
}

// catalogApp is the app of catalog whose launch target is target.
func catalogApp(catalog []appfeature.App, target string) (appfeature.App, bool) {
	for _, app := range catalog {
		if sameAppTarget(app.Path, target) {
			return app, true
		}
	}
	return appfeature.App{}, false
}

// sameAppTarget reports whether requested names the listed launch target.
func sameAppTarget(listed, requested string) bool {
	if filepath.IsAbs(listed) && filepath.IsAbs(requested) {
		return filepath.Clean(listed) == filepath.Clean(requested)
	}
	return listed == requested
}
