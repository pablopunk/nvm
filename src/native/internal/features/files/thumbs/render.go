// Package thumbs makes small PNG pictures of image files for the Files view: a thumbnail for a list tile and a larger
// picture for the preview pane. Decoding and scaling run on the caller's goroutine, so the app calls them from its
// worker pool, never from the UI thread. Rendering follows no symbolic link, refuses files over MaxSourceBytes and
// reports the formats the standard library decodes (PNG, JPEG, GIF) as the only supported ones.
//
// Layer: features. It imports the platform ports and the standard library only.
package thumbs

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"

	_ "image/gif"  // registers the GIF decoder with image.Decode
	_ "image/jpeg" // registers the JPEG decoder with image.Decode

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Edge sizes, in pixels, of the list thumbnail and the preview picture. Both keep the aspect ratio inside a square. A
// list tile is 32 points and fills its square, so a 16:9 thumbnail needs a 192-pixel long side for its short side to
// cover the tile at 2x without being enlarged.
const (
	Edge        = 192
	PreviewEdge = 1024
)

// MaxSourceBytes is the largest image rendered. A larger file reports ErrTooLarge and gets no picture.
const MaxSourceBytes = 25 << 20

// MaxSourcePixels bounds allocations during decoding.
const MaxSourcePixels = 32_000_000

// Errors a render reports. A caller treats each as "no picture" and says nothing to the user.
var (
	ErrUnsupported = errors.New("thumbs: the file is not an image this build decodes")
	ErrSymlink     = errors.New("thumbs: symbolic links are not followed")
	ErrTooLarge    = errors.New("thumbs: the image is over the size cap")
)

// Render decodes the image at path, scales it to fit an edge-by-edge square and returns it as PNG. It reads the path
// without following a final symbolic link, and it never reads more than MaxSourceBytes.
func Render(fsys platform.FS, path string, edge int) ([]byte, error) {
	reader, ok := fsys.(interface {
		ReadFileNoFollow(string, int64) ([]byte, error)
	})
	if !ok {
		return nil, ErrUnsupported
	}
	data, err := reader.ReadFileNoFollow(path, MaxSourceBytes)
	if errors.Is(err, platform.ErrFileSymlink) {
		return nil, ErrSymlink
	}
	if errors.Is(err, platform.ErrFileTooLarge) {
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, err
	}
	return renderBytes(data, edge)
}

// RenderSource decodes the bounded bytes of a source the caller already authorized.
func RenderSource(source platform.ReadSource, edge int) ([]byte, error) {
	info, err := source.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxSourceBytes {
		return nil, ErrTooLarge
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(source, MaxSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSourceBytes {
		return nil, ErrTooLarge
	}
	return renderBytes(data, edge)
}

func renderBytes(data []byte, edge int) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, ErrUnsupported
	}
	if config.Width > MaxSourcePixels/config.Height {
		return nil, ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupported
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, orientThumbnail(fitInside(src, edge), jpegOrientation(data))); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fitInside scales src to fit a square of edge pixels, keeping its aspect ratio. Pictures already inside the square are
// copied at their own size. Each pixel of a smaller picture averages every source pixel it covers, so text and edges in a
// screenshot stay smooth at tile size instead of breaking into the jagged steps of nearest-pixel sampling.
func fitInside(src image.Image, edge int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	nw, nh := fittedSize(w, h, edge)
	if nw == w && nh == h {
		out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
		draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
		return out
	}
	return averageDown(premultiplied(src), nw, nh)
}

// fittedSize is the size of a w-by-h picture scaled down to fit an edge-by-edge square. It never enlarges.
func fittedSize(w, h, edge int) (int, int) {
	if w <= edge && h <= edge {
		return w, h
	}
	if w >= h {
		return edge, max(1, h*edge/w)
	}
	return max(1, w*edge/h), edge
}

// premultiplied returns src as premultiplied RGBA from the origin, the form averaging needs so transparent pixels do not
// darken their neighbors.
func premultiplied(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	return out
}

// averageDown shrinks src to nw-by-nh, each pixel the mean of the block of source pixels it covers.
func averageDown(src *image.RGBA, nw, nh int) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := range nh {
		y0, y1 := y*h/nh, max((y+1)*h/nh, y*h/nh+1)
		for x := range nw {
			x0, x1 := x*w/nw, max((x+1)*w/nw, x*w/nw+1)
			var sum [4]uint64
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+4*x0 : sy*src.Stride+4*x1]
				for i := 0; i < len(row); i += 4 {
					sum[0] += uint64(row[i])
					sum[1] += uint64(row[i+1])
					sum[2] += uint64(row[i+2])
					sum[3] += uint64(row[i+3])
				}
			}
			n := uint64((x1 - x0) * (y1 - y0))
			out.SetNRGBA(x, y, unpremultiplied(sum, n))
		}
	}
	return out
}

// unpremultiplied is the straight-alpha color of n premultiplied pixels whose channels add up to sum.
func unpremultiplied(sum [4]uint64, n uint64) color.NRGBA {
	a := (sum[3] + n/2) / n
	if a == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{R: straightChannel(sum[0], sum[3]), G: straightChannel(sum[1], sum[3]), B: straightChannel(sum[2], sum[3]), A: uint8(a)}
}

// straightChannel divides a premultiplied channel total by its alpha total.
func straightChannel(total, alphaTotal uint64) uint8 {
	return uint8(min(255, (total*255+alphaTotal/2)/alphaTotal))
}
