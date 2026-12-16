package ports

import (
	"context"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Windows lists the desktop's windows and answers for the Screen Recording
// permission. adapters/quartz implements it on macOS, adapters/win32 on
// Windows (where a window's frame is its client area), adapters/replay from
// a folder of pictures.
type Windows interface {
	// List returns every window, minimised and hidden ones included
	// (their OnScreen is false).
	List(ctx context.Context) ([]entity.Window, error)
	// Find returns the window match picks, or *valobj.ErrNoWindow. A
	// window that is not on screen is only picked when no matching one
	// is, so the caller can tell a minimised game from a missing one.
	Find(ctx context.Context, match valobj.WindowMatch) (*entity.Window, error)
	// Bounds is window id as it is now: its frame, layer and OnScreen,
	// and its PID, without listing every window and without its owner or
	// title. It returns *valobj.ErrNoWindow when the window is gone. It is
	// cheap enough to be asked several times a second.
	Bounds(ctx context.Context, id uint32) (*entity.Window, error)
	// Frontmost returns the frontmost application's window: the one in
	// front of its windows on screen, or only PID and Owner when it has
	// none. It returns *valobj.ErrNoWindow when no application is in
	// front.
	Frontmost(ctx context.Context) (*entity.Window, error)
	// ScreenAccess reports whether the screen may be captured. With
	// request true it asks the system for the permission when it is
	// missing, which may show a prompt.
	ScreenAccess(ctx context.Context, request bool) (bool, error)
}

// Capture takes a picture of one window alone: without the windows above it,
// without the cursor and without a shadow, in sRGB. The Frame is the window
// as ports.Windows reports its frame: the whole window, title bar included,
// on macOS (domain.GameWindow crops it to the client area), and the client
// area on Windows. adapters/screencapturekit implements it on macOS,
// adapters/gdi on Windows, adapters/replay from a folder of pictures.
type Capture interface {
	// Window returns *valobj.ErrNoPermission without the Screen Recording
	// permission, *valobj.ErrNoWindow when id is gone, *valobj.ErrTimeout
	// when the system does not answer and *valobj.ErrPlatform when it
	// refuses for another reason (on Windows also for a minimised window,
	// which gives no picture). Frame.Scale says how many pixels the
	// picture has per point of the window.
	Window(ctx context.Context, id uint32) (*valobj.Frame, error)
}

// TextRecognizer reads free text from pictures. adapters/vision implements
// it on macOS, adapters/winocr on Windows.
type TextRecognizer interface {
	// ReadLines returns one string per image, in order, empty where
	// nothing was read.
	ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error)
}

// OverlayWindow reaches the parts of msct's own window that Ebitengine does
// not. adapters/appkit implements it on macOS. Main thread only: the overlay
// shell calls it through ebiten.RunOnMainThread. Hiding and showing the
// window is Ebitengine's (ebiten.SetWindowVisible): the Phase 10 spike
// (adapters/appkit, TestOverlayVisibilitySpike) found that a hidden window
// keeps its Update running, idle or not, keeps the level Raise gave it, and
// is shown again without taking the focus.
type OverlayWindow interface {
	// Raise puts the overlay above windows on layer aboveLayer, and never
	// below an "always on top" window's level. It is called again after
	// every ebiten.SetWindowFloating, which resets the level.
	Raise(aboveLayer int) error
	// SetActivation chooses the application's activation policy:
	// accessory (no Dock icon, a click does not activate msct) or regular.
	SetActivation(accessory bool) error
	// Place puts the overlay's top-left corner at topLeft, in global
	// points from the main display's top left (the window server's
	// coordinates, the ones valobj.Dock is in), on whichever display that
	// is.
	Place(topLeft valobj.PointF) error
	// TopLeft is where the overlay's top-left corner is, in the same
	// global points.
	TopLeft() (valobj.PointF, error)
}

// Database stores the log and the settings. adapters/sqlite implements it.
type Database interface {
	// NewTransactionAdapter begins a transaction, for the writes that
	// touch several entries (rename and merge).
	NewTransactionAdapter(ctx context.Context) (DatabaseTx, error)

	Entries(ctx context.Context) ([]entity.Entry, error)
	// SaveEntry inserts e when its ID is zero, setting the ID, and
	// updates it otherwise.
	SaveEntry(ctx context.Context, e *entity.Entry) error
	DeleteEntry(ctx context.Context, id int64) error

	// Aliases is the map names the user renamed: the name as it was
	// before to the name the log shows instead. SetAlias stores one, in
	// place of any earlier one for the same name.
	Aliases(ctx context.Context) (map[string]string, error)
	SetAlias(ctx context.Context, name, shown string) error

	// GetSetting returns *valobj.ErrNoSetting for a key never set.
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error

	// Backup writes a copy of the database to the adapter's backup
	// directory and prunes old copies.
	Backup(ctx context.Context) error
	Close() error
}

// DatabaseTx is the entry reads and writes inside one transaction. It ends
// with exactly one Commit or Rollback.
type DatabaseTx interface {
	Entries(ctx context.Context) ([]entity.Entry, error)
	SaveEntry(ctx context.Context, e *entity.Entry) error
	DeleteEntry(ctx context.Context, id int64) error

	Aliases(ctx context.Context) (map[string]string, error)
	SetAlias(ctx context.Context, name, shown string) error

	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Clipboard puts text on the system clipboard. adapters/appkit implements it
// on macOS.
type Clipboard interface {
	SetText(ctx context.Context, text string) error
}

// Opener shows a file or folder in the system's file manager. adapters/appkit
// implements it on macOS.
type Opener interface {
	Open(ctx context.Context, path string) error
}

// Clock is the time source injected into the engine, and only there: the
// core takes time as now arguments and never reads a clock.
type Clock interface {
	Now() time.Time
}
