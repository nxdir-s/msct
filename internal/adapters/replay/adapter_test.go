package replay

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// drawn is the committed folder of drawn frames (tools/parity/
// replay_scenes.py): 41 pictures of 1024 x 796, 1.5 seconds apart.
const drawn string = "../../../testdata/replay/session-1x"

func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// writePNG writes img into dir under name.
func writePNG(t *testing.T, dir, name string, img image.Image) {
	t.Helper()

	file, err := os.Create(filepath.Join(dir, name))
	require.NoError(t, err)

	require.NoError(t, png.Encode(file, img))
	require.NoError(t, file.Close())
}

// plain is a w x h picture of one colour.
func plain(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}

	return img
}

// folder is a temporary folder holding one small picture per name, each of
// its own shade so a test can tell which one it was served.
func folder(t *testing.T, names ...string) string {
	t.Helper()

	dir := t.TempDir()

	for i := range names {
		writePNG(t, dir, names[i], plain(8, 6, color.NRGBA{R: uint8(10 * (i + 1)), G: 1, B: 2, A: 0xff}))
	}

	return dir
}

func TestAdapterIsThePorts(t *testing.T) {
	adapter, err := NewAdapter(quiet(), drawn)
	require.NoError(t, err)

	var (
		windows ports.Windows = adapter
		capture ports.Capture = adapter
		clock   ports.Clock   = adapter
	)

	assert.NotNil(t, windows)
	assert.NotNil(t, capture)
	assert.NotNil(t, clock)
}

func TestNewAdapterListsTheFramesOldestFirst(t *testing.T) {
	dir := folder(t,
		"frame-20260101-120003.000.png",
		"frame-20260101-120000.000.png",
		"frame-20260101-120001.500.png",
		"frame-20251231-235959.250.png",
		// None of these is a frame.
		"doctor-20260101-120000.000.png",
		"frame-yesterday.png",
		"frame-20260101-120000.png",
		"crop-exp-best-x2.png",
	)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "labels.json"), []byte("{}"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "frame-20260101-130000.000.png"), 0o755))

	adapter, err := NewAdapter(quiet(), dir)
	require.NoError(t, err)

	frames := adapter.Frames()

	require.Len(t, frames, 4)
	assert.Equal(t, "frame-20251231-235959.250.png", frames[0].Name)
	assert.Equal(t, time.Date(2025, 12, 31, 23, 59, 59, 250_000_000, time.UTC), frames[0].At)
	assert.Equal(t, "frame-20260101-120000.000.png", frames[1].Name)
	assert.Equal(t, "frame-20260101-120001.500.png", frames[2].Name)
	assert.Equal(t, "frame-20260101-120003.000.png", frames[3].Name)
	assert.Equal(t, 1500*time.Millisecond, frames[3].At.Sub(frames[2].At))

	// Frames hands out a copy.
	frames[0].Name = "changed"
	assert.Equal(t, "frame-20251231-235959.250.png", adapter.Frames()[0].Name)

	limited, err := NewAdapter(quiet(), dir, WithLimit(2))
	require.NoError(t, err)
	assert.Len(t, limited.Frames(), 2)
	assert.Equal(t, "frame-20260101-120000.000.png", limited.Frames()[1].Name)

	all, err := NewAdapter(quiet(), dir, WithLimit(99), WithScale(-1))
	require.NoError(t, err)
	assert.Len(t, all.Frames(), 4)
	assert.Equal(t, 1.0, all.scale)
}

func TestNewAdapterRefusesAFolderWithoutFrames(t *testing.T) {
	var (
		none *ErrNoFrames
		read *ErrRead
	)

	empty := folder(t, "doctor-best.png")

	_, err := NewAdapter(quiet(), empty)
	require.ErrorAs(t, err, &none)
	assert.Equal(t, empty, none.Dir)
	assert.Contains(t, err.Error(), "no frame-<date>-<time>.png files in")

	_, err = NewAdapter(quiet(), filepath.Join(empty, "no-such-folder"))
	require.ErrorAs(t, err, &read)
	assert.ErrorIs(t, err, os.ErrNotExist)

	// A first frame that is no picture: the window cannot be sized.
	broken := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(broken, "frame-20260101-120000.000.png"), []byte("not a png"), 0o644))

	_, err = NewAdapter(quiet(), broken)
	require.ErrorAs(t, err, &read)
}

// The clock says when the picture the next capture serves was taken, so a
// look is stamped with its own picture's time.
func TestAdapterServesTheFramesInStepWithItsClock(t *testing.T) {
	dir := folder(t,
		"frame-20260101-120000.000.png",
		"frame-20260101-120001.500.png",
		"frame-20260101-120004.000.png",
	)

	adapter, err := NewAdapter(quiet(), dir, WithScale(2))
	require.NoError(t, err)

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	stamps := []time.Time{t0, t0.Add(1500 * time.Millisecond), t0.Add(4 * time.Second)}

	for i := range stamps {
		assert.False(t, adapter.Ended())
		assert.Equal(t, i, adapter.Served())
		assert.Equal(t, stamps[i], adapter.Now(), "the look about to be taken")
		assert.Equal(t, stamps[i], adapter.Now(), "asking the time does not move it")

		frame, err := adapter.Window(context.Background(), WindowID)
		require.NoError(t, err)

		assert.Equal(t, 8, frame.Width)
		assert.Equal(t, 6, frame.Height)
		assert.Equal(t, 32, frame.Stride)
		assert.Equal(t, 2.0, frame.Scale)
		assert.Equal(t, []uint8{2, 1, uint8(10 * (i + 1)), 0xff}, frame.Pix[:4], "blue, green, red, opaque")
	}

	// After the last frame the game is gone and the clock stands still.
	var gone *valobj.ErrNoWindow

	assert.True(t, adapter.Ended())
	assert.Equal(t, 3, adapter.Served())
	assert.Equal(t, stamps[2], adapter.Now())

	_, err = adapter.Window(context.Background(), WindowID)
	require.ErrorAs(t, err, &gone)
	assert.Equal(t, stamps[2], adapter.Now())
	assert.Equal(t, 3, adapter.Served())
}

func TestAdapterWindowErrors(t *testing.T) {
	dir := folder(t, "frame-20260101-120000.000.png", "frame-20260101-120003.000.png")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "frame-20260101-120001.500.png"), []byte("cut short"), 0o644))

	adapter, err := NewAdapter(quiet(), dir)
	require.NoError(t, err)

	// Another window's number, or a context that is over: nothing is
	// served and nothing used up.
	var gone *valobj.ErrNoWindow

	_, err = adapter.Window(context.Background(), WindowID+1)
	require.ErrorAs(t, err, &gone)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = adapter.Window(ctx, WindowID)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, adapter.Served())

	_, err = adapter.Window(context.Background(), WindowID)
	require.NoError(t, err)

	// A picture that cannot be read costs its look, and the replay goes
	// on with the one after it.
	var read *ErrRead

	_, err = adapter.Window(context.Background(), WindowID)
	require.ErrorAs(t, err, &read)
	assert.Contains(t, read.Path, "frame-20260101-120001.500.png")
	assert.Equal(t, 2, adapter.Served())
	assert.Equal(t, time.Date(2026, 1, 1, 12, 0, 3, 0, time.UTC), adapter.Now())

	frame, err := adapter.Window(context.Background(), WindowID)
	require.NoError(t, err)
	assert.Equal(t, uint8(20), frame.Pix[2])
	assert.True(t, adapter.Ended())
}

// Whatever kind of PNG it is, the frame holds its colours as stored and
// every pixel opaque.
func TestAdapterReadsEveryKindOfPNG(t *testing.T) {
	dir := t.TempDir()

	// With alpha: the stored colour comes through, the alpha is dropped.
	writePNG(t, dir, "frame-20260101-120000.000.png", plain(3, 2, color.NRGBA{R: 200, G: 100, B: 50, A: 128}))

	// Without alpha, as a capture is saved.
	opaque := image.NewRGBA(image.Rect(0, 0, 3, 2))

	for i := 0; i < len(opaque.Pix); i += 4 {
		opaque.Pix[i], opaque.Pix[i+1], opaque.Pix[i+2], opaque.Pix[i+3] = 11, 22, 33, 0xff
	}

	writePNG(t, dir, "frame-20260101-120001.000.png", opaque)

	// Grey.
	grey := image.NewGray(image.Rect(0, 0, 3, 2))

	for i := range grey.Pix {
		grey.Pix[i] = 77
	}

	writePNG(t, dir, "frame-20260101-120002.000.png", grey)

	// With a palette.
	paletted := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}, color.NRGBA{R: 9, G: 8, B: 7, A: 0xff}})

	for i := range paletted.Pix {
		paletted.Pix[i] = 1
	}

	writePNG(t, dir, "frame-20260101-120003.000.png", paletted)

	adapter, err := NewAdapter(quiet(), dir)
	require.NoError(t, err)

	want := [][]uint8{
		{50, 100, 200, 0xff},
		{33, 22, 11, 0xff},
		{77, 77, 77, 0xff},
		{7, 8, 9, 0xff},
	}

	for i := range want {
		frame, err := adapter.Window(context.Background(), WindowID)
		require.NoError(t, err)
		require.Len(t, frame.Pix, 3*2*4)

		for at := 0; at < len(frame.Pix); at += 4 {
			require.Equal(t, want[i], frame.Pix[at:at+4], "picture %d", i)
		}
	}
}

func TestAdapterHasOneWindow(t *testing.T) {
	adapter, err := NewAdapter(quiet(), drawn, WithScale(2))
	require.NoError(t, err)

	assert.Equal(t, image.Pt(1024, 796), adapter.Size())
	assert.Len(t, adapter.Frames(), 41)

	list, err := adapter.List(context.Background())
	require.NoError(t, err)
	require.Len(t, list, 1)

	w := list[0]

	assert.Equal(t, WindowID, w.ID)
	assert.Equal(t, "MapleStory", w.Title)
	assert.True(t, w.OnScreen)
	assert.Equal(t, 512.0, w.Width, "in points: the pixels over the scale")
	assert.Equal(t, 398.0, w.Height)

	// Any rule finds it; only another window's number does not.
	found, err := adapter.Find(context.Background(), valobj.DefaultWindowMatch())
	require.NoError(t, err)
	assert.Equal(t, w, *found)

	found, err = adapter.Find(context.Background(), valobj.WindowMatch{ID: WindowID})
	require.NoError(t, err)
	assert.Equal(t, w, *found)

	var none *valobj.ErrNoWindow

	_, err = adapter.Find(context.Background(), valobj.WindowMatch{ID: 99})
	require.ErrorAs(t, err, &none)

	front, err := adapter.Frontmost(context.Background())
	require.NoError(t, err)
	assert.Equal(t, w, *front)

	bounds, err := adapter.Bounds(context.Background(), WindowID)
	require.NoError(t, err)
	assert.Equal(t, w, *bounds)

	_, err = adapter.Bounds(context.Background(), 99)
	require.ErrorAs(t, err, &none)

	// What is handed out is a copy.
	found.Title = "changed"
	again, err := adapter.Find(context.Background(), valobj.WindowMatch{})
	require.NoError(t, err)
	assert.Equal(t, "MapleStory", again.Title)

	requests := []bool{false, true}

	for i := range requests {
		granted, err := adapter.ScreenAccess(context.Background(), requests[i])
		require.NoError(t, err)
		assert.True(t, granted)
	}
}
