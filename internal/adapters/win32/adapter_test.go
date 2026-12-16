package win32

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeDesktop is a desktop made of tables. Every call it gets is counted.
type fakeDesktop struct {
	mu sync.Mutex

	handles []uintptr
	listErr error
	shellH  uintptr
	front   uintptr
	hidden  map[uintptr]bool

	facts   map[uintptr]windowFacts
	factErr map[uintptr]error

	paths    map[uint32]string
	pathErr  map[uint32]error
	versions map[string][]byte

	screens   []monitorFacts
	screenErr error

	aware    map[uintptr]awareness
	awareErr error
	setErr   error

	asked        []uintptr
	pathCalls    map[uint32]int
	versionCalls map[string]int
	setCalls     int
	listCalls    int

	// The overlay window: dead windows are no windows any more, identErr
	// is what identity answers for a window, and drift is added to where
	// the next moves land, one each. moves and styles note the calls.
	dead     map[uintptr]bool
	identErr map[uintptr]error
	drift    []point
	moveErr  error
	moves    []move
	styles   []uint32

	// The clipboard: openErrs is what the next opens answer, one each;
	// the other errors are what their call always answers. blocks holds
	// what each block was given, board what the clipboard holds.
	openErrs   []error
	emptyErr   error
	allocErr   error
	setDataErr error
	freeErr    error
	closeErr   error
	opens      []uintptr
	closes     int
	blocks     map[uintptr][]uint16
	freed      []uintptr
	board      []uint16

	// Explorer and the message box: timed says whether user32 has
	// MessageBoxTimeoutW.
	exploreErr error
	explored   []string
	timed      bool
	boxes      []box
}

func newFakeDesktop() *fakeDesktop {
	return &fakeDesktop{
		hidden:       make(map[uintptr]bool),
		facts:        make(map[uintptr]windowFacts),
		factErr:      make(map[uintptr]error),
		paths:        make(map[uint32]string),
		pathErr:      make(map[uint32]error),
		versions:     make(map[string][]byte),
		aware:        make(map[uintptr]awareness),
		pathCalls:    make(map[uint32]int),
		versionCalls: make(map[string]int),
		dead:         make(map[uintptr]bool),
		identErr:     make(map[uintptr]error),
		blocks:       make(map[uintptr][]uint16),
		screens: []monitorFacts{{
			bounds: rect{Right: 2560, Bottom: 1440},
			work:   rect{Right: 2560, Bottom: 1400},
			dpi:    144,
		}},
	}
}

// add puts window h at the back of the list.
func (d *fakeDesktop) add(h uintptr, f windowFacts) {
	d.handles = append(d.handles, h)
	f.visible = !d.hidden[h]
	d.facts[h] = f
}

func (d *fakeDesktop) windows() ([]uintptr, error) {
	d.mu.Lock()
	d.listCalls++
	d.mu.Unlock()

	if d.listErr != nil {
		return nil, d.listErr
	}

	return append([]uintptr(nil), d.handles...), nil
}

func (d *fakeDesktop) shell() (uintptr, error) {
	return d.shellH, nil
}

func (d *fakeDesktop) foreground() (uintptr, error) {
	return d.front, nil
}

func (d *fakeDesktop) visible(h uintptr) bool {
	return !d.hidden[h]
}

func (d *fakeDesktop) window(h uintptr) (windowFacts, error) {
	d.mu.Lock()
	d.asked = append(d.asked, h)
	d.mu.Unlock()

	if err, ok := d.factErr[h]; ok {
		return windowFacts{}, err
	}

	f, ok := d.facts[h]
	if !ok {
		return windowFacts{}, &valobj.ErrNoWindow{}
	}

	return f, nil
}

func (d *fakeDesktop) exePath(pid uint32) (string, error) {
	d.mu.Lock()
	d.pathCalls[pid]++
	d.mu.Unlock()

	if err, ok := d.pathErr[pid]; ok {
		return "", err
	}

	return d.paths[pid], nil
}

func (d *fakeDesktop) versionInfo(path string) ([]byte, error) {
	d.mu.Lock()
	d.versionCalls[path]++
	d.mu.Unlock()

	block, ok := d.versions[path]
	if !ok {
		return nil, &valobj.ErrPlatform{Op: "sizing the version resource", Code: 1813}
	}

	return block, nil
}

func (d *fakeDesktop) monitors() ([]monitorFacts, error) {
	if d.screenErr != nil {
		return nil, d.screenErr
	}

	return append([]monitorFacts(nil), d.screens...), nil
}

func (d *fakeDesktop) awareness(h uintptr) (awareness, error) {
	if d.awareErr != nil {
		return awareness{}, d.awareErr
	}

	return d.aware[h], nil
}

func (d *fakeDesktop) setAwareness() error {
	d.setCalls++

	return d.setErr
}

// withDesktop puts d in place of the system.
func withDesktop(d desktop) Option {
	return func(a *Adapter) {
		a.desk = d
	}
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// debugLog is a logger that keeps everything in buf.
func debugLog(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// described is a version resource whose FileDescription is text.
func described(text string) []byte {
	return versionBlock(
		vnode("StringFileInfo", true, nil, 0, vnode("040904b0", true, nil, 0, textNode("FileDescription", text))),
		translation(0x0409, 0x04b0),
	)
}

// clientAt is a window's facts with its client area at r, in pixels.
func clientAt(pid uint32, class, title string, r rect) windowFacts {
	return windowFacts{pid: pid, class: class, title: title, client: r, outer: r}
}

const (
	gamePath  = `C:\Nexon\MapleStory Classic\MapleStory.exe`
	notesPath = `C:\Windows\System32\notepad.EXE`
)

func TestListIsFrontToBackWithoutHiddenWindowsOrTheShell(t *testing.T) {
	d := newFakeDesktop()
	d.shellH = 0x10
	d.hidden[0x30] = true
	d.add(0x10, clientAt(1, "Progman", "Program Manager", rect{Right: 2560, Bottom: 1440}))
	d.add(0x20, clientAt(2, "A", "first", rect{Right: 300, Bottom: 300}))
	d.add(0x30, clientAt(3, "B", "hidden", rect{Right: 300, Bottom: 300}))
	d.add(0x40, clientAt(4, "C", "last", rect{Right: 300, Bottom: 300}))

	windows, err := NewAdapter(quiet(), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 2)

	assert.Equal(t, uint32(0x20), windows[0].ID)
	assert.Equal(t, "first", windows[0].Title)
	assert.Equal(t, int32(2), windows[0].PID)
	assert.Equal(t, uint32(0x40), windows[1].ID)
	assert.NotContains(t, d.asked, uintptr(0x30), "a hidden window is not asked about")
}

func TestOwnerIsTheDescriptionThenTheExeThenTheClass(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath
	d.versions[gamePath] = described("MapleStory Classic")
	d.paths[11] = notesPath
	d.paths[12] = `C:\Tools\tool.exe`
	d.versions[`C:\Tools\tool.exe`] = versionBlock()
	d.pathErr[13] = &valobj.ErrPlatform{Op: "opening the process", Code: errAccessDenied}
	d.add(0x1, clientAt(10, "MapleStoryClass", "MapleStory", rect{Right: 1366, Bottom: 768}))
	d.add(0x2, clientAt(11, "Notepad", "notes", rect{Right: 300, Bottom: 300}))
	d.add(0x3, clientAt(12, "ToolClass", "", rect{Right: 300, Bottom: 300}))
	d.add(0x4, clientAt(13, "ElevatedClass", "admin", rect{Right: 300, Bottom: 300}))

	var log bytes.Buffer

	windows, err := NewAdapter(debugLog(&log), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 4)

	assert.Equal(t, "MapleStory Classic", windows[0].Owner, "the FileDescription")
	assert.Equal(t, "notepad", windows[1].Owner, "no version resource: the exe's name")
	assert.Equal(t, "tool", windows[2].Owner, "no FileDescription: the exe's name")
	assert.Equal(t, "ElevatedClass", windows[3].Owner, "the process cannot be opened: the class")
	assert.Contains(t, log.String(), "named by its class")
}

func TestDescriptionsAreReadOncePerProgram(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath
	d.paths[14] = gamePath
	d.versions[gamePath] = described("MapleStory Classic")
	d.paths[11] = notesPath
	d.add(0x1, clientAt(10, "A", "", rect{Right: 300, Bottom: 300}))
	d.add(0x2, clientAt(10, "B", "", rect{Right: 300, Bottom: 300}))
	d.add(0x3, clientAt(14, "C", "", rect{Right: 300, Bottom: 300}))
	d.add(0x4, clientAt(11, "D", "", rect{Right: 300, Bottom: 300}))

	adapter := NewAdapter(quiet(), withDesktop(d))

	for range 3 {
		windows, err := adapter.List(context.Background())
		require.NoError(t, err)
		require.Len(t, windows, 4)
		assert.Equal(t, "MapleStory Classic", windows[2].Owner)
		assert.Equal(t, "notepad", windows[3].Owner)
	}

	assert.Equal(t, 1, d.versionCalls[gamePath])
	assert.Equal(t, 1, d.versionCalls[notesPath], "a program without a description is not asked again")
	assert.Equal(t, 3, d.pathCalls[10], "a process's path is asked once per list")
}

func TestFrameIsTheClientAreaInPoints(t *testing.T) {
	d := newFakeDesktop()
	// 1366x768 points at 150%, from (200, 100) points.
	d.add(0x1, clientAt(10, "A", "", rect{Left: 300, Top: 150, Right: 300 + 2049, Bottom: 150 + 1152}))

	windows, err := NewAdapter(quiet(), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 1)

	w := windows[0]
	assert.InDelta(t, 200, w.X, 1e-9)
	assert.InDelta(t, 100, w.Y, 1e-9)
	assert.InDelta(t, 1366, w.Width, 1e-9)
	assert.InDelta(t, 768, w.Height, 1e-9)
	assert.True(t, w.OnScreen)
	assert.Zero(t, w.Layer)
}

// minimised is a minimised window's facts: GetClientRect is empty, and the
// window sits far off screen.
func minimised(placement windowPlacement) windowFacts {
	return windowFacts{
		pid:       10,
		iconic:    true,
		class:     "A",
		client:    rect{Left: -32000, Top: -32000, Right: -32000, Bottom: -32000},
		placement: placement,
	}
}

func TestAMinimisedWindowReportsItsRestoredRect(t *testing.T) {
	d := newFakeDesktop()
	// The taskbar is at the top: the work area starts 60 pixels down.
	d.screens[0].work = rect{Top: 60, Right: 2560, Bottom: 1440}
	d.add(0x1, minimised(windowPlacement{NormalPosition: rect{Left: 150, Top: 90, Right: 150 + 1500, Bottom: 90 + 900}}))

	adapter := NewAdapter(quiet(), withDesktop(d))

	windows, err := adapter.List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 1)

	w := windows[0]
	assert.False(t, w.OnScreen)
	assert.InDelta(t, 100, w.X, 1e-9)
	assert.InDelta(t, 100, w.Y, 1e-9, "moved from workspace to screen coordinates")
	assert.InDelta(t, 1000, w.Width, 1e-9)
	assert.InDelta(t, 600, w.Height, 1e-9)

	b, err := adapter.Bounds(context.Background(), 0x1)
	require.NoError(t, err)
	assert.Equal(t, w.Width, b.Width)
	assert.False(t, b.OnScreen)
}

func TestAMinimisedToolWindowIsInScreenCoordinates(t *testing.T) {
	d := newFakeDesktop()
	d.screens[0].work = rect{Top: 60, Right: 2560, Bottom: 1440}

	f := minimised(windowPlacement{NormalPosition: rect{Left: 150, Top: 90, Right: 450, Bottom: 390}})
	f.exStyle = wsExToolWindow
	d.add(0x1, f)

	w, err := NewAdapter(quiet(), withDesktop(d)).Bounds(context.Background(), 0x1)
	require.NoError(t, err)
	assert.InDelta(t, 60, w.Y, 1e-9)
}

func TestAMinimisedMaximisedWindowComesBackToTheWorkArea(t *testing.T) {
	d := newFakeDesktop()
	d.add(0x1, minimised(windowPlacement{
		Flags:          wpfRestoreToMaximized,
		NormalPosition: rect{Left: 150, Top: 90, Right: 450, Bottom: 390},
	}))

	w, err := NewAdapter(quiet(), withDesktop(d)).Bounds(context.Background(), 0x1)
	require.NoError(t, err)
	assert.InDelta(t, 0, w.X, 1e-9)
	assert.InDelta(t, 2560/1.5, w.Width, 1e-9)
	assert.InDelta(t, 1400/1.5, w.Height, 1e-9)
}

func TestACloakedWindowIsNotOnScreen(t *testing.T) {
	d := newFakeDesktop()

	f := clientAt(10, "A", "", rect{Right: 300, Bottom: 300})
	f.cloaked = true
	d.add(0x1, f)

	f = clientAt(11, "B", "", rect{Right: 300, Bottom: 300})
	f.cloaked = true
	f.cloakErr = &valobj.ErrPlatform{Op: "asking whether the window is cloaked", Code: 0x80070006}
	d.add(0x2, f)

	var log bytes.Buffer

	windows, err := NewAdapter(debugLog(&log), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 2)

	assert.False(t, windows[0].OnScreen)
	assert.True(t, windows[1].OnScreen, "not known to be cloaked: shown")
	assert.Contains(t, log.String(), "cloaked is not known")
}

func TestLayerIsTopmostForAnAlwaysOnTopWindow(t *testing.T) {
	d := newFakeDesktop()

	f := clientAt(10, "A", "", rect{Right: 300, Bottom: 300})
	f.exStyle = wsExTopmost | wsExToolWindow
	d.add(0x1, f)
	d.add(0x2, clientAt(11, "B", "", rect{Right: 300, Bottom: 300}))

	windows, err := NewAdapter(quiet(), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 2)

	assert.Equal(t, valobj.LayerTopmost, windows[0].Layer)
	assert.Zero(t, windows[1].Layer)
	assert.Less(t, valobj.LayerTopmost, valobj.DefaultWindowMatch().OwnerMaxLayer,
		"an always-on-top game is still taken by its owner")
}

func TestFindPicksTheGameThroughTheRule(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath
	d.paths[99] = `C:\msct\msct.exe`
	d.paths[11] = notesPath
	d.versions[gamePath] = described("MapleStory Classic")
	d.versions[`C:\msct\msct.exe`] = described("MapleStory Classic tracker")
	d.add(0x1, clientAt(99, "GLFW30", "msct", rect{Right: 2400, Bottom: 1400}))
	d.add(0x2, clientAt(11, "Notepad", "maplestory notes", rect{Right: 2400, Bottom: 1400}))
	d.add(0x3, clientAt(10, "MapleStoryClass", "MapleStory", rect{Left: 100, Top: 100, Right: 100 + 2049, Bottom: 100 + 1152}))

	adapter := NewAdapter(quiet(), withDesktop(d), WithOwnPID(99))

	w, err := adapter.Find(context.Background(), valobj.DefaultWindowMatch())
	require.NoError(t, err)
	assert.Equal(t, uint32(0x3), w.ID)
	assert.Equal(t, "MapleStory Classic", w.Owner)

	candidates, err := adapter.Candidates(context.Background(), valobj.DefaultWindowMatch())
	require.NoError(t, err)
	require.Len(t, candidates, 3)
	assert.Equal(t, "msct's own window", candidates[0].Reason)
	assert.True(t, candidates[1].TitleOnly)
	assert.True(t, candidates[2].Picked)

	_, err = adapter.Find(context.Background(), valobj.WindowMatch{Contains: []string{"nothing like it"}})

	var none *valobj.ErrNoWindow
	assert.ErrorAs(t, err, &none)
}

func TestListLeavesOutAWindowItCannotDescribe(t *testing.T) {
	d := newFakeDesktop()
	d.add(0x1, clientAt(10, "A", "", rect{Right: 300, Bottom: 300}))
	d.add(0x2, clientAt(11, "B", "", rect{Right: 300, Bottom: 300}))
	d.add(0x3, clientAt(12, "C", "", rect{Right: 300, Bottom: 300}))
	d.factErr[0x1] = &valobj.ErrNoWindow{}
	d.factErr[0x2] = &valobj.ErrPlatform{Op: "reading the window's placement", Code: 87}

	var log bytes.Buffer

	windows, err := NewAdapter(debugLog(&log), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 1)
	assert.Equal(t, uint32(0x3), windows[0].ID)

	assert.Contains(t, log.String(), "left out of the list")
	assert.Equal(t, 1, bytes.Count(log.Bytes(), []byte("left out of the list")), "a window that went away is not logged")
}

func TestListFailsWhenTheSystemDoes(t *testing.T) {
	d := newFakeDesktop()
	d.listErr = &valobj.ErrPlatform{Op: "listing the windows", Code: 5}

	_, err := NewAdapter(quiet(), withDesktop(d)).List(context.Background())

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, "listing the windows", platform.Op)

	d = newFakeDesktop()
	d.screens = nil

	_, err = NewAdapter(quiet(), withDesktop(d)).List(context.Background())
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, "display list", platform.Op)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = NewAdapter(quiet(), withDesktop(newFakeDesktop())).List(ctx)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestBoundsOfAWindowThatIsGone(t *testing.T) {
	d := newFakeDesktop()
	adapter := NewAdapter(quiet(), withDesktop(d))

	var none *valobj.ErrNoWindow

	_, err := adapter.Bounds(context.Background(), 0x77)
	require.ErrorAs(t, err, &none)

	_, err = adapter.Bounds(context.Background(), 0)
	require.ErrorAs(t, err, &none)

	_, err = adapter.Describe(context.Background(), 0x77)
	require.ErrorAs(t, err, &none)
}

func TestBoundsIsTheWindowWithoutItsOwnerOrTitle(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath

	// A handle with its top bit set comes back sign-extended.
	h := handleOf(0x80001234)

	f := clientAt(10, "A", "MapleStory", rect{Left: 300, Top: 150, Right: 300 + 2049, Bottom: 150 + 1152})
	f.visible = true
	d.facts[h] = f

	w, err := NewAdapter(quiet(), withDesktop(d)).Bounds(context.Background(), 0x80001234)
	require.NoError(t, err)

	assert.Equal(t, uint32(0x80001234), w.ID)
	assert.Equal(t, int32(10), w.PID)
	assert.Empty(t, w.Owner)
	assert.Empty(t, w.Title)
	assert.InDelta(t, 1366, w.Width, 1e-9)
	assert.True(t, w.OnScreen)
	assert.Zero(t, d.pathCalls[10], "no program is looked up")
}

func TestFrontmostIsTheForegroundWindow(t *testing.T) {
	d := newFakeDesktop()
	adapter := NewAdapter(quiet(), withDesktop(d))

	_, err := adapter.Frontmost(context.Background())

	var none *valobj.ErrNoWindow
	require.ErrorAs(t, err, &none, "no window in front")

	d.paths[10] = gamePath
	d.versions[gamePath] = described("MapleStory Classic")
	d.add(0x5, clientAt(10, "MapleStoryClass", "MapleStory", rect{Right: 300, Bottom: 300}))
	d.front = 0x5

	w, err := adapter.Frontmost(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int32(10), w.PID)
	assert.Equal(t, "MapleStory Classic", w.Owner)
	assert.Equal(t, "MapleStory", w.Title)
}

func TestNewAdapterMakesTheProcessPerMonitorAware(t *testing.T) {
	d := newFakeDesktop()

	var log bytes.Buffer

	NewAdapter(debugLog(&log), withDesktop(d))
	assert.Equal(t, 1, d.setCalls)
	assert.Empty(t, log.String())

	// The manifest or GLFW set it already.
	d.setErr = &valobj.ErrPlatform{Op: "setting the DPI awareness", Code: errAccessDenied}
	NewAdapter(debugLog(&log), withDesktop(d))
	assert.Equal(t, 2, d.setCalls)
	assert.Empty(t, log.String(), "access denied is not a failure")

	d.setErr = &valobj.ErrPlatform{Op: "setting the DPI awareness", Code: 87}
	NewAdapter(debugLog(&log), withDesktop(d))
	assert.Contains(t, log.String(), "level=DEBUG")
	assert.Contains(t, log.String(), "per-monitor DPI aware")
}

func TestDisplayScale(t *testing.T) {
	d := newFakeDesktop()
	d.screens = append(d.screens, monitorFacts{bounds: rect{Left: 2560, Right: 4480, Bottom: 1080}, dpi: 96})

	adapter := NewAdapter(quiet(), withDesktop(d))

	d.add(0x1, clientAt(10, "A", "", rect{Left: 300, Top: 150, Right: 300 + 2049, Bottom: 150 + 1152}))
	d.add(0x2, clientAt(11, "B", "", rect{Left: 2600, Top: 100, Right: 3600, Bottom: 700}))

	windows, err := adapter.List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 2)

	scale, err := adapter.DisplayScale(context.Background(), &windows[0])
	require.NoError(t, err)
	assert.InDelta(t, 1.5, scale, 1e-9)

	scale, err = adapter.DisplayScale(context.Background(), &windows[1])
	require.NoError(t, err)
	assert.InDelta(t, 1, scale, 1e-9)

	off := windows[0]
	off.X, off.Y = -5000, -5000

	_, err = adapter.DisplayScale(context.Background(), &off)

	var platform *valobj.ErrPlatform
	assert.ErrorAs(t, err, &platform)
}

func TestADisplayWithoutADPIIsTakenAs100Percent(t *testing.T) {
	d := newFakeDesktop()
	d.screens[0].dpi = 0
	d.screens[0].dpiErr = &valobj.ErrUnsupported{Feature: "GetDpiForMonitor"}
	d.add(0x1, clientAt(10, "A", "", rect{Right: 300, Bottom: 200}))

	var log bytes.Buffer

	windows, err := NewAdapter(debugLog(&log), withDesktop(d)).List(context.Background())
	require.NoError(t, err)
	require.Len(t, windows, 1)
	assert.InDelta(t, 300, windows[0].Width, 1e-9)
	assert.Contains(t, log.String(), "DPI is not known")
}

func TestDescribe(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath
	d.versions[gamePath] = described("MapleStory Classic")
	d.aware[0] = awareness{level: 2, v2: true}
	d.aware[0x1] = awareness{level: 0}

	f := clientAt(10, "MapleStoryClass", "MapleStory", rect{Left: 300, Top: 150, Right: 300 + 2049, Bottom: 150 + 1152})
	f.outer = rect{Left: 290, Top: 100, Right: 2359, Bottom: 1312}
	f.exStyle = wsExTopmost
	f.placement.NormalPosition = f.outer
	d.add(0x1, f)

	adapter := NewAdapter(quiet(), withDesktop(d))

	details, err := adapter.Describe(context.Background(), 0x1)
	require.NoError(t, err)

	assert.Equal(t, "MapleStoryClass", details.Class)
	assert.Equal(t, gamePath, details.Exe)
	assert.Equal(t, "MapleStory Classic", details.Description)
	assert.Equal(t, rectangle(f.outer), details.Window)
	assert.Equal(t, rectangle(f.client), details.Client)
	assert.True(t, details.Visible)
	assert.True(t, details.Topmost)
	assert.False(t, details.Iconic)
	assert.InDelta(t, 1.5, details.Scale, 1e-9)
	assert.Equal(t, rectangle(rect{Right: 2560, Bottom: 1440}), details.Monitor)
	assert.Equal(t, "per-monitor aware (v2)", details.Awareness)
	assert.Equal(t, "unaware", details.WindowAwareness)

	d.awareErr = &valobj.ErrUnsupported{Feature: "GetDpiAwarenessContextForProcess"}
	d.pathErr[10] = &valobj.ErrPlatform{Op: "opening the process", Code: errAccessDenied}

	details, err = adapter.Describe(context.Background(), 0x1)
	require.NoError(t, err)
	assert.Contains(t, details.Awareness, "not known")
	assert.Empty(t, details.Exe)
}

func TestAwarenessNames(t *testing.T) {
	assert.Equal(t, "per-monitor aware (v2)", awareness{level: 2, v2: true}.String())
	assert.Equal(t, "per-monitor aware", awareness{level: 2}.String())
	assert.Equal(t, "system aware", awareness{level: 1}.String())
	assert.Equal(t, "unaware", awareness{level: 0}.String())
	assert.Equal(t, "invalid", awareness{level: -1}.String())
}

func TestExeBase(t *testing.T) {
	assert.Equal(t, "MapleStory", exeBase(gamePath))
	assert.Equal(t, "notepad", exeBase(notesPath))
	assert.Equal(t, "tool", exeBase("C:/tools/tool.exe"))
	assert.Equal(t, "runner.bin", exeBase(`D:\runner.bin`))
	assert.Empty(t, exeBase(""))
	assert.Equal(t, "Class", ownerName(" ", "", "Class"))
}

func TestListFromSeveralGoroutines(t *testing.T) {
	d := newFakeDesktop()
	d.paths[10] = gamePath
	d.versions[gamePath] = described("MapleStory Classic")
	d.add(0x1, clientAt(10, "A", "", rect{Right: 300, Bottom: 300}))

	adapter := NewAdapter(quiet(), withDesktop(d))

	var wg sync.WaitGroup

	for range 8 {
		wg.Go(func() {
			windows, err := adapter.List(context.Background())
			assert.NoError(t, err)
			assert.Len(t, windows, 1)
		})
	}

	wg.Wait()
}
