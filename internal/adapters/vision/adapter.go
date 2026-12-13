// Package vision is the outbound adapter behind ports.TextRecognizer on
// macOS: Apple Vision text recognition (VNRecognizeTextRequest, accurate,
// no language correction) over grey images. It reads the two pieces of free
// text, the map name and the class name.
//
// It is a platform pair: read.go with shim_darwin.{h,m} on macOS, and
// read_other.go, which answers *valobj.ErrUnsupported, everywhere else.
package vision

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// DefaultTimeout bounds the reading of one picture. The first one of a
	// process loads Vision's model and takes far longer than the rest.
	DefaultTimeout time.Duration = 15 * time.Second

	opRead string = "text recognition"
)

// ErrBadImage is a picture whose size and pixels do not agree.
type ErrBadImage struct {
	// Index is the picture's place in the batch.
	Index int
}

func (e *ErrBadImage) Error() string {
	return "image " + strconv.Itoa(e.Index) + " is empty or shorter than its size says"
}

// Adapter implements ports.TextRecognizer over Apple Vision.
type Adapter struct {
	logger  *slog.Logger
	timeout time.Duration
}

type Option func(a *Adapter)

// WithTimeout bounds the reading of one picture. The default is
// DefaultTimeout; a context deadline that comes sooner wins.
func WithTimeout(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.timeout = d
		}
	}
}

func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger:  logger,
		timeout: DefaultTimeout,
	}

	for i := range opts {
		opts[i](adapter)
	}

	return adapter
}

// ReadLines returns one string per image, in order, empty where nothing was
// read. Each picture is taken for a single line of text; the pieces Vision
// finds are joined left to right with spaces. It returns *ErrBadImage for a
// malformed picture, *valobj.ErrTimeout when Vision does not answer and
// *valobj.ErrPlatform when it refuses.
func (a *Adapter) ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error) {
	lines := make([]string, len(images))

	for i := range images {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		img := &images[i]
		if img.Width <= 0 || img.Height <= 0 || img.Stride < img.Width || len(img.Pix) < img.Stride*(img.Height-1)+img.Width {
			return nil, &ErrBadImage{Index: i}
		}

		timeout := a.timeout

		if deadline, ok := ctx.Deadline(); ok {
			if left := time.Until(deadline); left < timeout {
				timeout = left
			}
		}

		line, err := readLine(img, timeout)
		if err != nil {
			a.logger.DebugContext(ctx, "text recognition failed", slog.Int("image", i), slog.String("err", err.Error()))

			return nil, err
		}

		lines[i] = line
	}

	return lines, nil
}
