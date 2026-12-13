// Package screenpic fits a screenshot to what a chat message carries.
//
// Layer: features. A window capture is a PNG of the display's full resolution, far over the size a message takes, so a
// picture is scaled down and re-encoded as JPEG until it fits, or refused so the caller falls back to the text read
// from it.
package screenpic
