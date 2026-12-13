package domain

import (
	"context"
	"errors"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// TextReader reads free text through a TextRecognizer: every picture it is
// handed goes to the recognizer in one batch, a batch is given
// Rules.Text.TimeoutSeconds, and after a batch that failed the recognizer is
// left alone for Rules.Text.PauseSeconds, so a recognizer that hangs or
// breaks is not asked again at every look. The pause follows any failure,
// not only a timeout.
//
// It holds when it may next ask, so it belongs to the engine goroutine. It
// implements ports.TextReader.
type TextReader struct {
	rules      TextRules
	recognizer ports.TextRecognizer
	// pausedUntil is when the recognizer may be asked again after a
	// failure; zero while nothing failed.
	pausedUntil time.Time
}

// NewTextReader builds the reader from rules.Text. A nil recognizer is
// allowed: every read then fails with *valobj.ErrUnsupported.
func NewTextReader(rules Rules, recognizer ports.TextRecognizer) *TextReader {
	return &TextReader{rules: rules.Text, recognizer: recognizer}
}

// ReadLines returns one string per picture, in order, empty where nothing
// was read. No pictures are no call. It returns *valobj.ErrTextPaused,
// without asking, while the recognizer is left alone after a failure;
// *valobj.ErrTextFailed when the recognizer fails or does not answer in
// time; and *valobj.ErrTextCount when it answers for another number of
// pictures.
func (r *TextReader) ReadLines(ctx context.Context, images []valobj.Gray, now time.Time) ([]string, error) {
	if len(images) == 0 {
		return nil, nil
	}

	if r.recognizer == nil {
		return nil, &valobj.ErrUnsupported{Feature: "text recognition"}
	}

	if now.Before(r.pausedUntil) {
		return nil, &valobj.ErrTextPaused{Until: r.pausedUntil}
	}

	within, cancel := context.WithTimeout(ctx, time.Duration(r.rules.TimeoutSeconds*float64(time.Second)))
	defer cancel()

	lines, err := r.recognizer.ReadLines(within, images)
	if err != nil {
		r.pause(now)

		// The batch's own time ran out, not the caller's.
		timeout := errors.Is(within.Err(), context.DeadlineExceeded) && ctx.Err() == nil

		return nil, &valobj.ErrTextFailed{Timeout: timeout, Err: err}
	}

	if len(lines) != len(images) {
		r.pause(now)

		return nil, &valobj.ErrTextCount{Want: len(images), Got: len(lines)}
	}

	return lines, nil
}

// PausedUntil is when the recognizer may be asked again after its last
// failure: zero while nothing has failed, and a time that has passed once
// the rest is over.
func (r *TextReader) PausedUntil() time.Time {
	return r.pausedUntil
}

// pause leaves the recognizer alone for a while from now.
func (r *TextReader) pause(now time.Time) {
	r.pausedUntil = now.Add(time.Duration(r.rules.PauseSeconds * float64(time.Second)))
}
