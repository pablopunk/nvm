package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// TestReadChatAttachmentsReadsPicturesAndAttachesOtherFilesByPath checks a picture file is read into a chat image named
// after its file where the chat takes pictures, and any other file is attached by its path.
func TestReadChatAttachmentsReadsPicturesAndAttachesOtherFilesByPath(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatalf("encode: %v", err)
	}
	photo := filepath.Join(dir, "photo.png")
	notes := filepath.Join(dir, "notes.pdf")
	if err := os.WriteFile(photo, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}

	attached, problem := readChatAttachments([]string{photo, notes}, true)
	if problem != "" {
		t.Fatalf("problem = %q, want none", problem)
	}
	if len(attached.Images) != 1 || attached.Images[0].Name != "photo.png" || attached.Images[0].MimeType != "image/png" {
		t.Fatalf("images = %+v, want photo.png only", attached.Images)
	}
	if len(attached.Files) != 1 || attached.Files[0].Path != notes || attached.Files[0].Name != "notes.pdf" {
		t.Fatalf("files = %+v, want notes.pdf by path", attached.Files)
	}

	attached, _ = readChatAttachments([]string{photo, notes}, false)
	if len(attached.Images) != 0 || len(attached.Files) != 2 {
		t.Fatalf("without pictures = %+v, want both files by path", attached)
	}
}

// TestReadChatAttachmentsNamesARefusedPicture checks a picture the chat refuses is left out with the copy the palette shows.
func TestReadChatAttachmentsNamesARefusedPicture(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(broken, []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	attached, problem := readChatAttachments([]string{broken}, true)
	if !attached.Empty() || problem != "AI chat images must be PNG, JPEG, WebP, or GIF" {
		t.Fatalf("attached %+v, problem %q; want nothing and the format copy", attached, problem)
	}
}
