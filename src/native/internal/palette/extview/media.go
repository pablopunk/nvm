package extview

import (
	"context"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/picture"
	"github.com/pablopunk/nvm/native/internal/features/files/thumbs"
)

// imageShape is the corners an image asks for. Mask is another name for Shape, which wins when both are set.
func imageShape(image *api.Image) string {
	if image == nil {
		return ""
	}
	if image.Shape != "" {
		return string(image.Shape)
	}
	return string(image.Mask)
}

// imageRef picks the source an image draws from on a light palette: Src, else the light variant, else the dark one,
// else the fallback. It is "" for an image with no source.
func imageRef(image *api.Image) string {
	return imageRefFor(image, false)
}

// imageRefFor picks the source an image draws from: Src, else the variant of the appearance, else the other variant,
// else the fallback. It is "" for an image with no source.
func imageRefFor(image *api.Image, dark bool) string {
	if image == nil {
		return ""
	}
	themed, other := image.Light, image.Dark
	if dark {
		themed, other = other, themed
	}
	for _, ref := range []string{image.Src, themed, other, image.Fallback} {
		if ref != "" {
			return ref
		}
	}
	return ""
}

// bitmap returns the decoded image of an item or detail, or nil while it loads or when it cannot be loaded. The first
// call starts the load; the palette redraws when it finishes.
func (s *Session) bitmap(image *api.Image) *ui.Bitmap {
	return s.bitmapOf(imageRef(image))
}

// darkBitmap is the image's dark variant, decoded, when it has one that differs from what bitmap draws.
func (s *Session) darkBitmap(image *api.Image) *ui.Bitmap {
	dark := imageRefFor(image, true)
	if dark == imageRef(image) {
		return nil
	}
	return s.bitmapOf(dark)
}

// rowBitmap is the picture of an item's row. A list row draws it in a small tile, so a local file is decoded at tile
// size rather than preview size: a long list holds a few kilobytes per row, not megabytes. Other views draw item
// pictures larger and keep the reference as it is.
func (s *Session) rowBitmap(image *api.Image) *ui.Bitmap {
	return s.bitmapOf(s.rowRef(imageRef(image)))
}

// darkRowBitmap is darkBitmap at row size.
func (s *Session) darkRowBitmap(image *api.Image) *ui.Bitmap {
	dark := imageRefFor(image, true)
	if dark == imageRef(image) {
		return nil
	}
	return s.bitmapOf(s.rowRef(dark))
}

// rowRef is the reference a row draws ref from: its tile-size variant, or ref itself in a grid or collection, whose
// tiles can draw a picture far larger than a row's.
func (s *Session) rowRef(ref string) string {
	if s.view.Kind == api.ViewGrid || s.view.Kind == api.ViewCollection {
		return ref
	}
	return thumbs.RowReference(ref)
}

func (s *Session) bitmapOf(ref string) *ui.Bitmap {
	if ref == "" {
		return nil
	}
	s.guard.Lock()
	bm, loaded := s.images[ref]
	reloading := s.reloadingImages[ref]
	authorized := s.imageAuthority[ref]
	generation := s.imageGeneration
	version := s.imageSnapshotVersions[ref]
	s.guard.Unlock()
	if loaded {
		if authorized != nil && !authorized() {
			s.onUI(func() {
				s.applyGridDenial(ref, generation, version, &api.SnapshotDenial{AuthorityDenied: true, Failure: &api.Failure{Code: api.CodePermission, Message: "File access was revoked."}})
			})
			return nil
		}
		return bm
	}
	s.requestImage(ref)
	return reloading
}

// requestImage starts decoration once and binds its completion to the current view generation.
func (s *Session) requestImage(ref string) {
	if ref == "" {
		return
	}
	grid := thumbs.IsGridReference(ref)
	s.guard.Lock()
	if s.requested[ref] || (grid && s.deps.LoadGridImage == nil) || (!grid && s.deps.LoadImage == nil) {
		s.guard.Unlock()
		return
	}
	s.requested[ref] = true
	ctx := s.imageContext
	generation := s.imageGeneration
	s.guard.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if grid {
		var version uint64
		if s.snapshotRef != nil && s.deps.CommandSnapshots != nil {
			version = s.deps.CommandSnapshots.Version(s.snapshotIdentity, *s.snapshotRef)
		}
		request := GridImageRequest{Session: s.imageSession, ExtensionID: s.extID, Identity: s.installationIdentity, Source: ref, Command: s.pictureCommand(), Generation: generation, SnapshotVersion: version}
		s.guard.Lock()
		if s.gridScope == nil || !s.gridScope.Matches(request.Binding()) {
			s.gridScope = picture.NewScope(ctx, request.Binding(), s.pictureEvidence)
		}
		request.Scope = s.gridScope
		s.guard.Unlock()
		s.deps.LoadGridImage(ctx, request, func(result GridImageResult) {
			s.onUI(func() {
				if s.dismissed || ctx.Err() != nil {
					return
				}
				s.guard.Lock()
				current := generation == s.imageGeneration
				s.guard.Unlock()
				if !current {
					return
				}
				if result.Denial != nil {
					s.applyGridDenial(ref, generation, version, result.Denial)
					return
				}
				if result.Authorized != nil && !result.Authorized() {
					s.applyGridDenial(ref, generation, version, &api.SnapshotDenial{AuthorityDenied: true, Failure: &api.Failure{Code: api.CodePermission, Message: "File access was revoked."}})
					return
				}
				s.guard.Lock()
				s.images[ref] = result.Bitmap
				delete(s.reloadingImages, ref)
				if s.imageAuthority == nil {
					s.imageAuthority = make(map[string]func() bool)
				}
				s.imageAuthority[ref] = result.Authorized
				if s.imageSnapshotVersions == nil {
					s.imageSnapshotVersions = make(map[string]uint64)
				}
				s.imageSnapshotVersions[ref] = version
				s.guard.Unlock()
				s.refreshForLoadedImages()
			})
		})
		return
	}
	s.deps.LoadImage(ctx, ref, func(bm *ui.Bitmap) {
		s.onUI(func() {
			if s.dismissed || ctx.Err() != nil {
				return
			}
			s.guard.Lock()
			if generation != s.imageGeneration {
				s.guard.Unlock()
				return
			}
			s.images[ref] = bm
			s.guard.Unlock()
			s.refreshForLoadedImages()
		})
	})
}

// refreshForLoadedImages redraws the view once for every burst of images that land together. Each refresh rebuilds
// every row, so refreshing per image made a grid of n pictures rebuild its rows n times as they arrived. It runs on the
// UI thread, which is also where the queued refresh runs, after the completions already waiting there.
func (s *Session) refreshForLoadedImages() {
	if s.imageRefreshQueued {
		return
	}
	s.imageRefreshQueued = true
	s.onUI(s.refreshQueuedForImages)
}

func (s *Session) refreshQueuedForImages() {
	s.imageRefreshQueued = false
	s.refreshHost()
}
