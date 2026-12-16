package win32

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The clipboard: ports.Clipboard on Windows.

const (
	// clipboardTries is how many times SetText tries to open the
	// clipboard, clipboardPause apart: another program may hold it for a
	// moment (a clipboard manager reads every change).
	clipboardTries int           = 10
	clipboardPause time.Duration = 10 * time.Millisecond
)

// SetText puts text on the clipboard as CF_UNICODETEXT, replacing what was
// there. The clipboard is opened for the overlay window (for no window
// before it exists), and tried again up to clipboardTries times while
// another program holds it. Text with a zero byte in it is *ErrBadText.
func (a *Adapter) SetText(ctx context.Context, text string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}

	if strings.ContainsRune(text, 0) {
		return &ErrBadText{}
	}

	if err := a.openClipboard(ctx, a.clipboardOwner(ctx)); err != nil {
		return err
	}

	// A close that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		closeErr := a.desk.closeClipboard()
		if closeErr == nil {
			return
		}

		if err == nil {
			err = closeErr

			return
		}

		a.logger.WarnContext(ctx, "closing the clipboard failed", slog.String("error", closeErr.Error()))
	}()

	return a.fillClipboard(clipboardText(text))
}

// clipboardOwner is the window the clipboard is opened for: the overlay
// window, or none (0) before it exists. Why it could not be had is logged
// at debug level when it is not that it does not exist yet.
func (a *Adapter) clipboardOwner(ctx context.Context) uintptr {
	h, err := a.overlayWindow()
	if err != nil {
		var none *ErrNoOverlayWindow
		if !errors.As(err, &none) {
			a.logger.DebugContext(ctx, "the clipboard is opened for no window", slog.String("error", err.Error()))
		}

		return 0
	}

	return h
}

// openClipboard opens the clipboard for owner. A refusal from the system
// (another program has it open) is tried again, clipboardPause later, up to
// clipboardTries times in all; any other error, and the context's end, stop
// it at once.
func (a *Adapter) openClipboard(ctx context.Context, owner uintptr) error {
	var err error

	for try := range clipboardTries {
		if try > 0 {
			if waitErr := a.wait(ctx); waitErr != nil {
				return waitErr
			}
		}

		err = a.desk.openClipboard(owner)
		if err == nil {
			return nil
		}

		var platform *valobj.ErrPlatform
		if !errors.As(err, &platform) {
			return err
		}
	}

	return err
}

// wait waits a.pause, or less when ctx ends first, and is then its error.
func (a *Adapter) wait(ctx context.Context) error {
	timer := time.NewTimer(a.pause)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// fillClipboard empties the open clipboard and puts text on it. The memory
// block the text is copied into is the system's once the clipboard took
// it; when it did not, it is freed here, and a free that fails is logged.
func (a *Adapter) fillClipboard(text []uint16) error {
	if err := a.desk.emptyClipboard(); err != nil {
		return err
	}

	block, err := a.desk.allocText(text)
	if err != nil {
		return err
	}

	if err := a.desk.setClipboardText(block); err != nil {
		if freeErr := a.desk.freeBlock(block); freeErr != nil {
			a.logger.Warn("freeing the clipboard's memory failed", slog.String("error", freeErr.Error()))
		}

		return err
	}

	return nil
}

// clipboardText is text in UTF-16 with a zero at the end, as CF_UNICODETEXT
// holds it.
func clipboardText(text string) []uint16 {
	return append(utf16.Encode([]rune(text)), 0)
}
