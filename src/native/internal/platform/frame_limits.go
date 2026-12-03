package platform

import (
	"errors"
	"io"
)

// ErrFrameTooLarge is returned by a line-framed reader when one line outgrows its limit.
var ErrFrameTooLarge = errors.New("message frame is too large")

// frameCounter counts every byte of the current frame, carriage returns and the terminating newline included, and fails as soon as it outgrows
// limit, so a decoder never receives more than limit bytes of one frame. A frame ends at a newline (lines), at a blank
// line (server-sent events, where a line of only a carriage return is blank too), or never (a whole body).
type frameCounter struct {
	limit      int
	count      int
	perLine    bool
	perEvent   bool
	lineLength int
}

// admit returns how many leading bytes of chunk fit, and whether the frame overflowed inside chunk.
func (c *frameCounter) admit(chunk []byte) (int, bool) {
	for i, b := range chunk {
		c.count++
		if c.count > c.limit {
			return i, true
		}
		switch {
		case b == '\n' && (c.perLine || (c.perEvent && c.lineLength == 0)):
			c.count, c.lineLength = 0, 0
		case b == '\n':
			c.lineLength = 0
		case b != '\r':
			c.lineLength++
		}
	}
	return len(chunk), false
}

// cappedBody is an HTTP response body whose whole content, or each event of a successful stream, is capped.
type cappedBody struct {
	body     io.ReadCloser
	limit    int
	perEvent bool
	counter  *frameCounter
	err      error
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if b.counter == nil {
		b.counter = &frameCounter{limit: b.limit, perEvent: b.perEvent}
	}
	n, err := b.body.Read(p)
	fit, overflow := b.counter.admit(p[:n])
	if overflow {
		b.err = ErrToolServerBodyTooLarge
		return fit, b.err
	}
	return n, err
}

func (b *cappedBody) Close() error { return b.body.Close() }

// LineFrameLimitedReader returns r with each newline-delimited frame capped at limit bytes: the read that would cross
// the limit returns ErrFrameTooLarge, and every later read returns it too.
func LineFrameLimitedReader(r io.ReadCloser, limit int) io.ReadCloser {
	return &lineFramedReader{source: r, counter: frameCounter{limit: limit, perLine: true}}
}

type lineFramedReader struct {
	source  io.ReadCloser
	counter frameCounter
	err     error
}

func (r *lineFramedReader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	n, err := r.source.Read(p)
	fit, overflow := r.counter.admit(p[:n])
	if overflow {
		r.err = ErrFrameTooLarge
		return fit, r.err
	}
	return n, err
}

func (r *lineFramedReader) Close() error { return r.source.Close() }
