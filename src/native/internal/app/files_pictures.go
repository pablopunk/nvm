package app

import (
	"context"
	"errors"
	"io/fs"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/features/files/thumbs"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// gridPictureEntries bounds the decoded grid pictures kept between opens. At GridEdge one costs about 2 MB, so this keeps
// the first screens of recent grids, about 100 MB at most; any other tile decodes its small stored picture from disk.
const gridPictureEntries = 48

// A grid picture is made ahead of time by this many workers, and this many files are remembered as already made.
const (
	gridWarmWorkers = 2
	gridWarmEntries = 2000
)

// gridPicturePermits is how many grid pictures are made at once.
var gridPicturePermits = make(chan struct{}, 4)

// rowPicture returns the bitmap a row draws for path. For an image it is the thumbnail, and while that is being made
// the row shows no picture rather than the generic icon, so the tile does not change twice. Any other path shows the
// system icon of its kind. Both come from the caches: the call never decodes or asks the OS on the UI thread.
// picture is true for a thumbnail, which the row draws in its tile like an image, and false for a system icon.
func (s *fileService) rowPicture(path string) (bitmap *ui.Bitmap, picture bool) {
	if isPictureName(path) {
		bm, ready := s.thumbs.Get(path, func() *ui.Bitmap { return s.thumbnailFor(path) })
		if !ready {
			return nil, true
		}
		if bm != nil {
			return bm, true
		}
	}
	bm, _ := s.icons.Get(systemIconKey(path), func() *ui.Bitmap { return s.systemIcon(path) })
	return bm, false
}

// thumbnailFor makes the list thumbnail of an image. It runs on a worker: it stats the file for its version, reads or
// renders the picture through the disk cache and decodes the PNG. A failure is silent and returns nil.
func (s *fileService) thumbnailFor(path string) *ui.Bitmap {
	return s.storedPicture(path, thumbs.Edge)
}

// storedPicture is the picture of an image file scaled to edge, read from the disk cache or rendered into it first, so
// each version of a file is scaled once per size. It runs on a worker; a failure is nil.
func (s *fileService) storedPicture(path string, edge int) *ui.Bitmap {
	info, err := s.fsys.Lstat(path)
	if err != nil {
		return nil
	}
	cache, err := s.thumbnails()
	if err != nil {
		return nil
	}
	data, err := cache.Rendered(path, info.ModTime().UnixMilli(), info.Size(), edge)
	if err != nil {
		return nil
	}
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bm
}

// systemIcon asks the operating system for the icon of path and decodes it. It runs on a worker; a failure is nil.
func (s *fileService) systemIcon(path string) *ui.Bitmap {
	data, err := s.systemIconPNG(path)
	if err != nil {
		return nil
	}
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bm
}

// gridPicture authorizes a readable source before serving any cached pixels. It is the picture of one tile of an extension grid. A picture decoded earlier comes straight from memory, so
// reopening a grid paints at once; after a launch it comes from the disk cache, and only a file never seen is scaled. It
// runs on a worker and answers nil when the file has no picture.
func (s *fileService) gridPicture(ctx context.Context, path string) *ui.Bitmap {
	select {
	case gridPicturePermits <- struct{}{}:
	case <-ctx.Done():
		return nil
	}
	defer func() { <-gridPicturePermits }()

	sources, ok := s.fsys.(platform.FileSources)
	if !ok {
		return nil
	}
	source, err := sources.OpenReadNoFollow(path)
	if err != nil {
		return nil
	}
	defer source.Close()
	return s.gridPictureFromSource(ctx, path, source)
}

// gridPictureFromSource renders only from the caller's already authorized source.
func (s *fileService) gridPictureFromSource(ctx context.Context, path string, source platform.ReadSource) *ui.Bitmap {
	bitmap, _ := s.gridPictureResult(ctx, path, source)
	return bitmap
}

func (s *fileService) gridPictureResult(ctx context.Context, path string, source platform.ReadSource) (*ui.Bitmap, error) {
	version, err := gridPictureVersionOf(ctx, path, source)
	if err != nil {
		return nil, err
	}
	if bm, ok := s.gridPictures.Peek(version.memoryKey()); ok {
		return bm, nil
	}
	data, err := s.storedGridPicture(ctx, path, source, version)
	if err != nil {
		return nil, err
	}
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	s.gridPictures.Put(version.memoryKey(), bm)
	return bm, nil
}

// gridPictureVersion names one version of the file a grid picture is made of.
type gridPictureVersion struct {
	cachePath string
	modTime   int64
	size      int64
	info      fs.FileInfo
}

func (v gridPictureVersion) memoryKey() string {
	return v.cachePath + "\x00" + strconv.FormatInt(v.modTime, 10) + "\x00" + strconv.FormatInt(v.size, 10)
}

// gridPictureVersionOf stats an authorized source and refuses anything but a regular file.
func gridPictureVersionOf(ctx context.Context, path string, source platform.ReadSource) (gridPictureVersion, error) {
	if ctx.Err() != nil {
		return gridPictureVersion{}, ctx.Err()
	}
	info, err := source.Stat()
	if err != nil {
		return gridPictureVersion{}, err
	}
	if !info.Mode().IsRegular() {
		return gridPictureVersion{}, errors.New("picture source is not regular")
	}
	return gridPictureVersion{cachePath: path + "\x00" + source.Identity(), modTime: info.ModTime().UnixNano(), size: info.Size(), info: info}, nil
}

// storedGridPicture returns the PNG of a grid picture from the disk cache, drawing and storing it first when it is new.
func (s *fileService) storedGridPicture(ctx context.Context, path string, source platform.ReadSource, version gridPictureVersion) ([]byte, error) {
	cache, err := s.thumbnails()
	if err != nil {
		return nil, err
	}
	info := version.info
	versionTime, size := version.modTime, version.size
	cachePath := version.cachePath
	return cache.RenderedWith(cachePath, versionTime, size, thumbs.GridEdge, func() ([]byte, error) {
		data, err := s.drawGridPicture(ctx, source, path)
		if err != nil {
			return nil, err
		}
		after, err := source.Stat()
		if err != nil {
			return nil, err
		}
		if after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
			return nil, errors.New("picture source changed")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return data, nil
	})
}

// drawGridPicture draws a file the cache does not have: with the system's own pictures where there are any, which cover
// videos, documents and every other kind, and by decoding the image otherwise.
func (s *fileService) drawGridPicture(ctx context.Context, source platform.ReadSource, path string) ([]byte, error) {
	if pictures, ok := s.pictures.(platform.SourceFilePictures); ok {
		if data, err := pictures.FilePictureFromSource(ctx, source, path, thumbs.GridEdge); err == nil {
			return data, nil
		}
	}
	return thumbs.RenderSource(source, thumbs.GridEdge)
}

// prepareGridPicture makes the picture of a file ahead of time, so a grid that lists the file later finds it ready. It
// returns at once; each version of a file is prepared once. The picture is only stored on disk: a background run, with
// no palette open, holds no decoded pixels.
func (s *fileService) prepareGridPicture(path string) {
	info, err := s.fsys.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	key := path + "\x00" + strconv.FormatInt(info.ModTime().UnixMilli(), 10) + "\x00" + strconv.FormatInt(info.Size(), 10)
	s.gridWarmups.Get(key, func() bool { return s.storeGridPicture(s.ctx, path) })
}

// storeGridPicture draws a file's grid picture into the disk cache, through the same authorized source a grid opens.
func (s *fileService) storeGridPicture(ctx context.Context, path string) bool {
	select {
	case gridPicturePermits <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-gridPicturePermits }()
	sources, ok := s.fsys.(platform.FileSources)
	if !ok {
		return false
	}
	source, err := sources.OpenReadNoFollow(path)
	if err != nil {
		return false
	}
	defer source.Close()
	version, err := gridPictureVersionOf(ctx, path, source)
	if err != nil {
		return false
	}
	_, err = s.storedGridPicture(ctx, path, source, version)
	return err == nil
}
