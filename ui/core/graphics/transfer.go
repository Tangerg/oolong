package graphics

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

var ErrFrameTooLarge = errors.New("graphics: image exceeds frame byte limit")

const (
	chunkLimit = 4096
	rawChunk   = chunkLimit / 4 * 3
)

// pngSize reads only the image configuration. The standard decoder owns PNG
// validation; this package owns terminal transport, not a second partial parser for
// the same format.
func pngSize(data []byte) (image.Point, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Point{}, fmt.Errorf("graphics: read PNG size: %w", err)
	}
	return image.Pt(config.Width, config.Height), nil
}

// Transmit separates upload from placement so moving an image does not resend
// its PNG payload on every frame.
func Transmit(w io.Writer, id uint32, png []byte) (Image, error) {
	t, err := newTransfer(transmitFormat, id, png)
	if err != nil {
		return Image{}, err
	}
	size, err := t.write(w)
	if err != nil {
		return Image{}, err
	}
	return Image{ID: id, Size: size}, nil
}

// Upload streams a request for a fresh physical identity. Only the
// terminal's matching reply identifies the created image.
func Upload(w io.Writer, number uint32, png []byte) (image.Point, error) {
	t, err := newTransfer(uploadFormat, number, png)
	if err != nil {
		return image.Point{}, err
	}
	return t.write(w)
}

// UploadFrame encodes [Upload] into one owned frame for an ordered queue.
// The byte limit includes all headers and terminators.
// A frame that cannot fit returns [ErrFrameTooLarge] before encoding.
func UploadFrame(number uint32, png []byte, maxBytes int) ([]byte, image.Point, error) {
	t, err := newTransfer(uploadFormat, number, png)
	if err != nil {
		return nil, image.Point{}, err
	}
	n := t.encodedLen()
	if n < 0 || n > int64(maxBytes) {
		return nil, image.Point{}, ErrFrameTooLarge
	}
	frame := make([]byte, 0, int(n))
	for len(t.data) > 0 {
		frame = t.appendChunk(frame)
	}
	return frame, t.size, nil
}

type transfer struct {
	prefix string
	data   []byte
	size   image.Point
}

func newTransfer(format string, id uint32, data []byte) (transfer, error) {
	if id == 0 {
		return transfer{}, errImageIdentity
	}
	size, err := pngSize(data)
	if err != nil {
		return transfer{}, err
	}
	return transfer{prefix: fmt.Sprintf(format, id), data: data, size: size}, nil
}

// Both continuation flags occupy the same two bytes, including the separator.
func chunkBytes(prefix string, raw int) int {
	return len(prefix) + len(lastChunk) + base64.StdEncoding.EncodedLen(raw) + len(kittyEnd)
}

// Each full chunk is aligned to a base64 quantum. The first prefix occurs
// once, even when the last chunk ends exactly on the boundary.
func (t *transfer) encodedLen() int64 {
	more := (len(t.data) - 1) / rawChunk
	last := len(t.data) - more*rawChunk
	return int64(chunkBytes(t.prefix, last)) + int64(more)*int64(chunkBytes(continuePrefix, rawChunk))
}

func (t *transfer) appendChunk(dst []byte) []byte {
	dst = append(dst, t.prefix...)
	t.prefix = continuePrefix
	n := min(rawChunk, len(t.data))
	if n < len(t.data) {
		dst = append(dst, moreChunks...)
	} else {
		dst = append(dst, lastChunk...)
	}
	dst = base64.StdEncoding.AppendEncode(dst, t.data[:n])
	t.data = t.data[n:]
	return append(dst, kittyEnd...)
}

func (t *transfer) write(w io.Writer) (image.Point, error) {
	buf := make([]byte, 0, chunkBytes(t.prefix, min(rawChunk, len(t.data))))
	for len(t.data) > 0 {
		buf = t.appendChunk(buf[:0])
		if err := writeCommand(w, buf); err != nil {
			return image.Point{}, err
		}
	}
	return t.size, nil
}

// Inline is limited to Printed output because iTerm2 supplies no reusable
// placement identity or erasure. Box dimensions are cells; the protocol fits
// the image inside them while preserving its aspect ratio. As for Paint, a zero
// dimension keeps the protocol's automatic sizing.
func Inline(w io.Writer, data []byte, size image.Point) error {
	if _, err := pngSize(data); err != nil {
		return err
	}
	// The payload is base64 for the same reason a clipboard's is: the alphabet holds
	// neither the escape byte nor the terminator, so image data cannot end the
	// sequence early and have the rest of itself read as commands.
	header := fmt.Sprintf(ansi.OSCPrefix(ansi.OSCiTerm2)+"File=inline=1;size=%d;width=%s;height=%s;preserveAspectRatio=1:",
		len(data), inlineExtent(size.X), inlineExtent(size.Y))
	if len(data) > (math.MaxInt-len(header)-1)/4*3 {
		return ErrFrameTooLarge
	}
	seq := make([]byte, 0, len(header)+base64.StdEncoding.EncodedLen(len(data))+1)
	seq = append(seq, header...)
	seq = base64.StdEncoding.AppendEncode(seq, data)
	return writeCommand(w, append(seq, ansi.Bell))
}

// inlineExtent spells one box dimension in cells, or "auto" for iTerm2 to size it
// from the image.
func inlineExtent(cells int) string {
	if cells <= 0 {
		return "auto"
	}
	return strconv.Itoa(cells)
}

// A short write would leave the terminal inside an escape sequence.
func writeCommand(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}
