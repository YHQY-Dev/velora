// Package scan batches compressed reads during long frame scans.
package scan

import (
	"bufio"
	"io"
)

// Cursor reads through directly until Enable. The initial reader may replay
// a detection prefix; after any real seek only the backing source is valid.
type Cursor struct {
	input io.Reader
	src   io.ReadSeeker
	buf   *bufio.Reader
}

func New(input io.Reader, src io.ReadSeeker) *Cursor { return &Cursor{input: input, src: src} }
func (c *Cursor) Enable() {
	if c.buf == nil {
		c.buf = bufio.NewReaderSize(c.input, 8192)
	}
}
func (c *Cursor) Read(p []byte) (int, error) {
	if c.buf != nil {
		return c.buf.Read(p)
	}
	return c.input.Read(p)
}
func (c *Cursor) Seek(off int64, whence int) (int64, error) {
	if c.buf != nil && whence == io.SeekCurrent {
		unread := int64(c.buf.Buffered())
		if off == 0 {
			pos, e := c.src.Seek(0, io.SeekCurrent)
			if e != nil {
				return 0, e
			}
			return pos - unread, nil
		}
		off -= unread
	}
	pos, e := c.src.Seek(off, whence)
	if e == nil {
		c.input = c.src
		if c.buf != nil {
			c.buf.Reset(c.src)
		}
	}
	return pos, e
}
