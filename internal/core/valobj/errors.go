package valobj

import (
	"strconv"
	"time"
)

// ErrNoWindow is no window matching the game window rule.
type ErrNoWindow struct{}

func (e *ErrNoWindow) Error() string {
	return "game window not found"
}

// ErrMinimized is the game window being minimised or hidden, so there is
// nothing to capture.
type ErrMinimized struct {
	// Title is the window's title, for the status line.
	Title string
}

func (e *ErrMinimized) Error() string {
	if len(e.Title) == 0 {
		return "game window is minimized"
	}

	return "game window '" + e.Title + "' is minimized"
}

// ErrNoPermission is the operating system refusing something until the user
// grants it.
type ErrNoPermission struct {
	// Permission names what is missing, such as "Screen Recording".
	Permission string
}

func (e *ErrNoPermission) Error() string {
	return "missing permission: " + e.Permission
}

// ErrBarNotFound is a frame with no EXP bar in it.
type ErrBarNotFound struct {
	// InArea is true when only the area the user selected was searched.
	InArea bool
}

func (e *ErrBarNotFound) Error() string {
	if e.InArea {
		return "exp bar not found in the selected area"
	}

	return "exp bar not found"
}

// ErrFrameGeometry is a frame that is not the game's exact client area: the
// EXP digits were read at a UI scale the frame's height does not allow, so a
// title bar or a border is still in the picture, or it was resampled. The
// readers that take their scale from the frame's height cannot be trusted
// on it.
type ErrFrameGeometry struct {
	// Width and Height are the frame's size in pixels.
	Width  int
	Height int
	// Scale is the UI scale the EXP digits were read at.
	Scale float64
	// Nearest is the closest UI scale a frame this tall allows.
	Nearest float64
}

func (e *ErrFrameGeometry) Error() string {
	return "frame " + strconv.Itoa(e.Width) + "x" + strconv.Itoa(e.Height) + " is not the game's client area: the EXP digits are drawn at " +
		strconv.FormatFloat(e.Scale, 'f', 3, 64) + "x, a frame this tall would show them at " + strconv.FormatFloat(e.Nearest, 'f', 3, 64) + "x"
}

// ErrUnclear is a part that is on screen but could not be read with
// certainty. The look waits for the next frame instead of guessing.
type ErrUnclear struct {
	// Part names the reader part, such as "exp" or "mesos".
	Part string
}

func (e *ErrUnclear) Error() string {
	return "unclear reading: " + e.Part
}

// ErrPartFailed is a reader part that panicked or broke. The part is paused
// and the rest of the look carries on.
type ErrPartFailed struct {
	// Part names the reader part.
	Part string
	// Err is the cause, or nil when the panic value was not an error.
	Err error
	// Detail is the panic value as text when it was not an error.
	Detail string
	// Stack is where it panicked, for the log. It is not part of Error.
	Stack string
}

func (e *ErrPartFailed) Error() string {
	switch {
	case e.Err != nil:
		return "reader part '" + e.Part + "' failed: " + e.Err.Error()
	case len(e.Detail) != 0:
		return "reader part '" + e.Part + "' failed: " + e.Detail
	default:
		return "reader part '" + e.Part + "' failed"
	}
}

func (e *ErrPartFailed) Unwrap() error {
	return e.Err
}

// ErrNoSetting is a settings key with no stored value.
type ErrNoSetting struct {
	Key string
}

func (e *ErrNoSetting) Error() string {
	return "no setting '" + e.Key + "'"
}

// ErrUnsupported is a feature this build does not have: the stub side of a
// platform pair returns it (see CLAUDE.md, "Platform pairs").
type ErrUnsupported struct {
	// Feature names what was asked for, such as "screen capture".
	Feature string
}

func (e *ErrUnsupported) Error() string {
	return "not supported on this platform: " + e.Feature
}

// ErrTimeout is the operating system not answering in time: a capture or a
// text recognition whose completion handler was not called.
type ErrTimeout struct {
	// Op names what was waited for, such as "window capture".
	Op string
	// After is how long it was waited for.
	After time.Duration
}

func (e *ErrTimeout) Error() string {
	return e.Op + " did not answer within " + e.After.String()
}

// ErrPlatform is an operating system call that failed for a reason the
// domain has no better name for.
type ErrPlatform struct {
	// Op names the call, such as "window capture".
	Op string
	// Code is the system's error code, zero when it gave none.
	Code int
	// Detail is the system's own description, possibly empty.
	Detail string
}

func (e *ErrPlatform) Error() string {
	msg := e.Op + " failed"
	if e.Code != 0 {
		msg += " (code " + strconv.Itoa(e.Code) + ")"
	}

	if len(e.Detail) != 0 {
		msg += ": " + e.Detail
	}

	return msg
}

// ErrNilDomain is an inbound adapter asked to work without the domain object
// it drives: the composition root did not wire it.
type ErrNilDomain struct {
	// Domain names what is missing, such as "watch".
	Domain string
}

func (e *ErrNilDomain) Error() string {
	return "domain '" + e.Domain + "' is not wired"
}

// ErrBadCommand is a Command the core cannot run: a kind it does not know.
// Watch.HandleCommand returns it; every kind there is today is handled.
type ErrBadCommand struct {
	Kind CommandKind
}

func (e *ErrBadCommand) Error() string {
	return "command '" + e.Kind.String() + "' cannot be run"
}

// ErrNoEntry is a log entry that is not in the log.
type ErrNoEntry struct {
	ID int64
}

func (e *ErrNoEntry) Error() string {
	return "no log entry " + strconv.FormatInt(e.ID, 10)
}

// ErrBadSetting is a setting that cannot be stored: a value outside what
// the setting allows.
type ErrBadSetting struct {
	Key   string
	Value string
}

func (e *ErrBadSetting) Error() string {
	return "setting '" + e.Key + "' cannot be '" + e.Value + "'"
}

// ErrBadLevel is a level typed in that cannot be used.
type ErrBadLevel struct {
	// Level is what was typed.
	Level int
	// NotNeeded is true when the level is read from the game by itself
	// right now, so typing one in would only get in its way. Otherwise the
	// EXP table has no such level.
	NotNeeded bool
}

func (e *ErrBadLevel) Error() string {
	if e.NotNeeded {
		return "level " + strconv.Itoa(e.Level) + " not taken: the level is read from the game by itself right now"
	}

	return "level " + strconv.Itoa(e.Level) + " has no entry in the EXP table"
}

// ErrTextPaused is a picture not shown to the text recognizer because it
// failed a little while ago and is left alone until Until.
type ErrTextPaused struct {
	Until time.Time
}

func (e *ErrTextPaused) Error() string {
	return "text recognition is paused after a failure"
}

// ErrTextFailed is the text recognizer failing on a batch of pictures.
// Timeout is true when it did not answer in time.
type ErrTextFailed struct {
	Timeout bool
	Err     error
}

func (e *ErrTextFailed) Error() string {
	switch {
	case e.Timeout:
		return "text recognition took too long"
	case e.Err != nil:
		return "text recognition failed: " + e.Err.Error()
	default:
		return "text recognition failed"
	}
}

func (e *ErrTextFailed) Unwrap() error {
	return e.Err
}

// ErrTextCount is the text recognizer answering for another number of
// pictures than it was shown.
type ErrTextCount struct {
	Want int
	Got  int
}

func (e *ErrTextCount) Error() string {
	return "text recognition answered for " + strconv.Itoa(e.Got) + " pictures, not " + strconv.Itoa(e.Want)
}

// ErrLogBackup is the daily copy of the log failing. The log itself was
// written; the copy is tried again at the next write.
type ErrLogBackup struct {
	Err error
}

func (e *ErrLogBackup) Error() string {
	if e.Err == nil {
		return "the log's daily backup failed"
	}

	return "the log's daily backup failed: " + e.Err.Error()
}

func (e *ErrLogBackup) Unwrap() error {
	return e.Err
}

// ErrBadMapName is a name a map of the log cannot be renamed to: empty, too
// long, or with the sign that joins several maps in it.
type ErrBadMapName struct {
	Name string
}

func (e *ErrBadMapName) Error() string {
	return "a map cannot be named '" + e.Name + "'"
}

// ErrCleanup is a failure followed by a cleanup that failed too, such as a
// rollback after a write that did not go through. Code without a logger
// returns it so that its caller can log both. Unwrap gives both back, so
// errors.As finds the first failure as well as the cleanup's.
type ErrCleanup struct {
	// Err is the first failure.
	Err error
	// Cleanup is the cleanup's own failure.
	Cleanup error
}

func (e *ErrCleanup) Error() string {
	msg := "failed"
	if e.Err != nil {
		msg = e.Err.Error()
	}

	if e.Cleanup == nil {
		return msg
	}

	return msg + "; the cleanup failed too: " + e.Cleanup.Error()
}

func (e *ErrCleanup) Unwrap() []error {
	errs := make([]error, 0, 2)
	if e.Err != nil {
		errs = append(errs, e.Err)
	}

	if e.Cleanup != nil {
		errs = append(errs, e.Cleanup)
	}

	return errs
}
