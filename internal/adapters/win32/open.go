package win32

import (
	"context"
	"math"
	"os"
	"strings"
	"time"
)

// A folder in Explorer (ports.Opener on Windows) and the alert.

// Open shows the folder at path in Explorer. It returns *ErrNoFolder for a
// path that is not a folder; nothing is opened then.
func (a *Adapter) Open(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := folder(path); err != nil {
		return err
	}

	return a.desk.explore(path)
}

// folder is nil when path is a folder.
func folder(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return &ErrNoFolder{Path: path, Err: err}
	}

	if !info.IsDir() {
		return &ErrNoFolder{Path: path}
	}

	return nil
}

// Alert shows a warning with title and text and an OK button, above every
// window, and returns when it is closed or after wait
// (MessageBoxTimeoutW). On a system whose user32 lacks MessageBoxTimeoutW
// it is MessageBoxW, which waits for the user. It is not part of a port:
// the composition root uses it for what must be said before the overlay
// exists (msct running already), when nobody may be watching standard
// error. It may be called on any goroutine. A title or a text with a zero
// byte in it is *ErrBadText.
func (a *Adapter) Alert(title, text string, wait time.Duration) error {
	if strings.ContainsRune(title, 0) || strings.ContainsRune(text, 0) {
		return &ErrBadText{}
	}

	flags := mbIconWarning | mbSetForeground | mbTopmost

	if !a.desk.hasTimedMessageBox() {
		return a.desk.messageBox(title, text, flags)
	}

	return a.desk.timedMessageBox(title, text, flags, millis(wait))
}

// millis is wait in whole milliseconds for MessageBoxTimeoutW: at least
// one, so that a box with no wait still closes by itself, and at most what
// a DWORD holds.
func millis(wait time.Duration) uint32 {
	ms := wait.Milliseconds()

	switch {
	case ms < 1:
		return 1
	case ms > math.MaxUint32:
		return math.MaxUint32
	default:
		return uint32(ms)
	}
}
