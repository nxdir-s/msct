// Package textfile is an outbound adapter behind ports.TextRecognizer that
// answers from a file instead of asking Vision: every picture it is shown
// is looked up, by a fingerprint of its pixels, in the answers that were
// recorded once. tools/replay uses it, so that a replayed session reads the
// same map names and classes every time, on any system, without Vision.
//
// The file is JSON: {"about": "...", "answers": {"<fingerprint>": "text"}}.
// A picture the file does not know reads as nothing, and is counted
// (Missed). WithRecorder puts a real recognizer behind the file: a picture
// the file does not know is then shown to it, and its answer is added, to be
// written back with Save. That is how a file is made.
//
// The fingerprint covers every pixel, so the answers hold for the pictures
// the domain makes on the kind of processor they were recorded on: where
// floating-point rounding differs, a picture can differ in one grey level
// and miss.
//
// An Adapter is not safe for use from several goroutines: the engine
// goroutine owns it.
package textfile

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// fingerprintBytes of the hash are kept: enough that two pictures of
	// a session never share one.
	fingerprintBytes int = 12

	fileMode os.FileMode = 0o644

	about string = "what the text recognizer answered on each picture this replay shows it, by a fingerprint of the picture; written by tools/replay -record-text"
)

// ErrFile is an answers file that could not be read, understood or written.
type ErrFile struct {
	Path string
	Err  error
}

func (e *ErrFile) Error() string {
	return "the recorded text answers in " + e.Path + ": " + e.Err.Error()
}

func (e *ErrFile) Unwrap() error {
	return e.Err
}

// ErrBadImage is a picture whose size and pixels do not fit together.
type ErrBadImage struct {
	Index int
}

func (e *ErrBadImage) Error() string {
	return "a picture for the text recognizer is malformed"
}

// document is the file.
type document struct {
	About   string            `json:"about"`
	Answers map[string]string `json:"answers"`
}

// Adapter answers from recorded answers. It implements
// ports.TextRecognizer.
type Adapter struct {
	logger   *slog.Logger
	path     string
	answers  map[string]string
	recorder ports.TextRecognizer

	asked  int
	missed int
	added  int
}

// Option configures an Adapter.
type Option func(a *Adapter)

// WithRecorder puts a real recognizer behind the file: it is asked about
// every picture the file does not know, and its answers are added.
func WithRecorder(recognizer ports.TextRecognizer) Option {
	return func(a *Adapter) {
		a.recorder = recognizer
	}
}

// NewAdapter reads the answers in path. A file that is not there is an
// empty one: every picture misses, or is recorded.
func NewAdapter(logger *slog.Logger, path string, opts ...Option) (*Adapter, error) {
	adapter := &Adapter{logger: logger, path: path, answers: map[string]string{}}

	for i := range opts {
		opts[i](adapter)
	}

	data, err := os.ReadFile(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return adapter, nil
	case err != nil:
		return nil, &ErrFile{Path: path, Err: err}
	}

	var doc document

	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, &ErrFile{Path: path, Err: err}
	}

	for key, text := range doc.Answers {
		adapter.answers[key] = text
	}

	return adapter, nil
}

// ReadLines returns one string per image, in order: the recorded answer,
// or nothing for a picture that was never recorded.
func (a *Adapter) ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error) {
	lines := make([]string, len(images))

	for i := range images {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		key, ok := Fingerprint(&images[i])
		if !ok {
			return nil, &ErrBadImage{Index: i}
		}

		a.asked++

		text, known := a.answers[key]

		switch {
		case known:
			lines[i] = text
		case a.recorder != nil:
			read, err := a.recorder.ReadLines(ctx, images[i:i+1])
			if err != nil {
				return nil, err
			}

			if len(read) != 1 {
				return nil, &valobj.ErrTextCount{Want: 1, Got: len(read)}
			}

			a.answers[key], lines[i] = read[0], read[0]
			a.added++
		default:
			a.missed++

			a.logger.DebugContext(ctx, "no recorded answer for a picture", slog.String("fingerprint", key))
		}
	}

	return lines, nil
}

// Asked is how many pictures were shown, Missed how many of them had no
// recorded answer and read as nothing, Added how many answers the recorder
// gave since the file was read.
func (a *Adapter) Asked() int {
	return a.asked
}

// Missed is described at Asked.
func (a *Adapter) Missed() int {
	return a.missed
}

// Added is described at Asked.
func (a *Adapter) Added() int {
	return a.added
}

// Save writes the answers back to the file.
func (a *Adapter) Save() error {
	data, err := json.MarshalIndent(document{About: about, Answers: a.answers}, "", " ")
	if err != nil {
		return &ErrFile{Path: a.path, Err: err}
	}

	if err := os.WriteFile(a.path, append(data, '\n'), fileMode); err != nil {
		return &ErrFile{Path: a.path, Err: err}
	}

	return nil
}

// Fingerprint names a picture by its size and every pixel of it. It is
// false for a picture whose size and pixels do not fit together.
func Fingerprint(img *valobj.Gray) (string, bool) {
	if img.Width <= 0 || img.Height <= 0 || img.Stride < img.Width || len(img.Pix) < img.Stride*(img.Height-1)+img.Width {
		return "", false
	}

	hash := sha256.New()

	var size [8]byte

	binary.LittleEndian.PutUint32(size[:4], uint32(img.Width))
	binary.LittleEndian.PutUint32(size[4:], uint32(img.Height))
	hash.Write(size[:])

	for y := range img.Height {
		hash.Write(img.Pix[y*img.Stride : y*img.Stride+img.Width])
	}

	return hex.EncodeToString(hash.Sum(nil)[:fingerprintBytes]), true
}
