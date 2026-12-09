package thumbs

import "net/url"

// GridEdge bounds extension grid pictures. A tile of a three-column wide grid in the large, 1080-point palette is about
// 690 pixels on a Retina display, so 768 stays sharp there while a decoded picture costs about half the memory of preview
// size, and a whole grid fits in memory.
const GridEdge = 768

// RowEdge bounds the picture an extension row draws in its 32-point tile, as Edge does for the Files list.
const RowEdge = Edge

const (
	thumbnailFragment = "nevermind-thumbnail"
	rowFragment       = "nevermind-row"
)

// GridReference marks a file URL for thumbnail rendering. The fragment changes
// the image-cache identity, never the filesystem path or access permissions.
func GridReference(fileURL string) string {
	u, err := url.Parse(fileURL)
	if err != nil || u.Scheme != "file" {
		return fileURL
	}
	u.Fragment = thumbnailFragment
	return u.String()
}

// IsGridReference reports whether ref is a reference GridReference made.
func IsGridReference(ref string) bool {
	u, err := url.Parse(ref)
	return err == nil && u.Scheme == "file" && u.Fragment == thumbnailFragment
}

// RowReference marks a file URL for drawing in a row's tile, so a row never holds the pixels of a preview-size picture.
// Like GridReference it changes only the image-cache identity. Any other reference is returned unchanged.
func RowReference(ref string) string {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "file" || u.Fragment != "" {
		return ref
	}
	u.Fragment = rowFragment
	return u.String()
}

// ReferenceEdge is the size a file reference is rendered at.
func ReferenceEdge(ref string) int {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "file" {
		return PreviewEdge
	}
	switch u.Fragment {
	case thumbnailFragment:
		return GridEdge
	case rowFragment:
		return RowEdge
	}
	return PreviewEdge
}
