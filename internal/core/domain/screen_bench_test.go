package domain

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// percentWindow is a 2732 x 1536 game picture, as the owner's, whose bar
// shows only its percentage: a recorded status bar with its Lv 58 badge at
// 2x, the status bar probe of that window size under it, and msct's own
// [36.62%] bar at 2x where the EXP line belongs.
func percentWindow(t testing.TB) *valobj.Frame {
	t.Helper()

	const barX, barY = 1420, 1472

	window := ownersWindow(t)
	fill(window, valobj.Rect{X: 0, Y: 1400, W: window.Width, H: 136}, 30, 30, 30)

	probe := NewFilterWatch(DefaultRules(), nil).ProbeBox(window.Width, window.Height)
	paste(window, loadFrame(t, filterDir+"probe_2732x1536_default.png"), probe.X, probe.Y)

	scenes := loadBadgeScenes(t).Scenes

	for i := range scenes {
		if scenes[i].Kind == "plain" && scenes[i].GH == 14 && scenes[i].Level == "58" {
			paste(window, loadFrame(t, badgeDir+scenes[i].File), barX+80-int(scenes[i].X0), barY+28-int(scenes[i].CY))
			paste(window, loadFrame(t, synthDir+"bar_2.0000_block_06.png"), barX, barY)

			return window
		}
	}

	t.Fatal("no Lv 58 badge at 2x among the scenes")

	return nil
}

// benchScreen is a Screen with every part wired, as cmd/msct wires it, over
// one still frame.
func benchScreen(t testing.TB, frame *valobj.Frame) *Screen {
	t.Helper()

	return NewScreen(DefaultRules(), &fakeGameWindow{frame: frame}, testReader(t), testLevels(),
		WithLevelBadge(testBadge(t)), WithFilterWatch(testFilter(t)), WithMesos(testMesosBox(t)),
		WithParty(NewPartyBars(DefaultRules(), testPartyShape(t))), WithPotions(liveBar(t)))
}

// inventoryWindow is the owner's 2732 x 1536 window with the inventory
// open: a recorded mesos box (24,697) doubled block for block, as the
// game draws its interface there.
func inventoryWindow(t testing.TB) *valobj.Frame {
	t.Helper()

	window := ownersWindow(t)
	paste(window, blocks(loadFrame(t, mesosScenesDir+"box_x1.0000_24697.png"), 2), 1800, 700)

	return window
}

// fullScreenCapture is the first of the owner's captures with the
// inventory open, cut to the game's picture as the program cuts it, or nil
// when they are not here.
func fullScreenCapture(t testing.TB) *valobj.Frame {
	t.Helper()

	data, err := os.ReadFile(liveDir + "labels-open.json")
	if err != nil {
		return nil
	}

	var labels map[string]liveLabel
	require.NoError(t, json.Unmarshal(data, &labels))

	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}

	sort.Strings(names)

	capture := loadFrame(t, liveDir+names[0])
	capture.Scale = 2

	frame, ok := NewClientArea(DefaultRules()).Crop(capture)
	require.True(t, ok)

	return pixel.Copy(frame)
}

// windowCapture is the first of the owner's captures of the game in a
// window, the inventory closed, or nil when they are not here.
func windowCapture(t testing.TB) *valobj.Frame {
	t.Helper()

	if _, err := os.Stat(liveDir + "labels.json"); err != nil {
		return nil
	}

	names := liveFrames(t).names

	return liveFrame(t, names[0])
}

// The picture the mesos benchmark looks at reads as it should: the EXP
// line, and the mesos at the first look.
func TestScreenOnAWindowWithTheInventoryOpen(t *testing.T) {
	t.Parallel()

	screen := benchScreen(t, inventoryWindow(t))

	reading, err := screen.Look(context.Background(), testTime())
	require.NoError(t, err)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.Equal(t, valobj.LookOK, reading.Mesos.Status)
	assert.Equal(t, int64(24697), reading.Mesos.Value)
	assert.InDelta(t, 2.0, reading.Mesos.Spot.Scale, 1e-9)
	assert.True(t, reading.Mesos.Spot.Block)
	assert.Empty(t, reading.PartErrs)
	assert.NoError(t, reading.FrameErr)
}

// BenchmarkMesosSearch is the mesos part of a look at which a search is
// due (every four seconds with a box known, every two without): the money
// windows looked for, then the whole frame read. "closed" is a drawn
// window the size of the owner's without a box, "open" with one; when
// ./frames is there, "capture" is the owner's full-screen capture with the
// inventory open and "window" the owner's game in a window, closed.
func BenchmarkMesosSearch(b *testing.B) {
	frames := []struct {
		name  string
		frame *valobj.Frame
	}{
		{"closed", ownersWindow(b)},
		{"open", inventoryWindow(b)},
		{"capture", fullScreenCapture(b)},
		{"window", windowCapture(b)},
	}

	layout := NewUILayout(DefaultRules())

	for i := range frames {
		frame := frames[i].frame
		if frame == nil {
			continue
		}

		candidates := layout.Candidates(frame.Height)
		scales := make([]float64, len(candidates))

		for j := range candidates {
			scales[j] = candidates[j].Scale
		}

		b.Run(frames[i].name, func(b *testing.B) {
			box := testMesosBox(b)
			box.Read(frame, valobj.Rect{}, scales, nil, false)

			b.ResetTimer()

			for range b.N {
				box.Window(frame)
				box.Read(frame, valobj.Rect{}, scales, nil, false)
			}
		})
	}
}

// The picture the percentage benchmark looks at is read as it should be:
// only a percentage, the level from the badge at the second look.
func TestScreenOnAPercentOnlyWindowTheSizeOfTheOwnersGame(t *testing.T) {
	t.Parallel()

	screen := benchScreen(t, percentWindow(t))
	now := testTime()

	reading, err := screen.Look(context.Background(), now)
	require.NoError(t, err)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.True(t, reading.Exp.PercentOnly)
	assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
	assert.Zero(t, reading.Level, "one badge reading is no level")

	reading, err = screen.Look(context.Background(), now.Add(1500*time.Millisecond))
	require.NoError(t, err)

	assert.Equal(t, 58, reading.Level)
	assert.True(t, reading.Exp.PercentOnly)
	assert.Empty(t, reading.PartErrs)
	t.Logf("the line was found by the %s finder", reading.Finder)
}

// BenchmarkScreenLook is one whole look at a 2732 x 1536 frame with every
// part on (the shape finder, the level badge, the name row, the filter
// probe, the mesos, the party list, the potion bar), 1.5 seconds after the
// one before:
//
//   - "first": a Screen that knows nothing yet (the whole search);
//   - "steady": the look after looks, the line known, each part at its own
//     pace (the probe every 2 s, the name row every 5 s, the badge when it
//     is due; the mesos searched for every two seconds without a box and
//     every four with one, and read on their crop in between; the party
//     list at the mesos' pace, the potion bar every 3 s). It is the
//     mean over those looks; BenchmarkMesosSearch is the search alone.
//
// "exact" is a bar with its number, "percent" one with only a percentage,
// "none" the same busy picture without a bar (every search fails, the
// dearest look there is), "inventory" the bar with the mesos box beside
// it, "capture" the first of the owner's captures when ./frames is there
// and "fullscreen" the first with the inventory open.
func BenchmarkScreenLook(b *testing.B) {
	frames := []struct {
		name  string
		frame func() *valobj.Frame
	}{
		{"exact", func() *valobj.Frame { return ownersWindow(b) }},
		{"percent", func() *valobj.Frame { return percentWindow(b) }},
		{"none", func() *valobj.Frame {
			window := ownersWindow(b)
			fill(window, valobj.Rect{X: 1400, Y: 1460, W: 400, H: 76}, 60, 60, 60)

			return window
		}},
		{"inventory", func() *valobj.Frame { return inventoryWindow(b) }},
		{"fullscreen", func() *valobj.Frame { return fullScreenCapture(b) }},
		{"capture", func() *valobj.Frame {
			if _, err := os.Stat(liveDir + "labels.json"); err != nil {
				return nil
			}

			names := liveFrames(b).names

			return liveFrame(b, names[0])
		}},
	}

	for i := range frames {
		frame := frames[i].frame()
		if frame == nil {
			continue
		}

		b.Run(frames[i].name+"/first", func(b *testing.B) {
			screens := make([]*Screen, b.N)
			for j := range screens {
				screens[j] = benchScreen(b, frame)
			}

			now := testTime()

			b.ResetTimer()

			for j := range screens {
				if _, err := screens[j].Look(context.Background(), now); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(frames[i].name+"/steady", func(b *testing.B) {
			screen := benchScreen(b, frame)
			now := testTime()

			for range 4 {
				if _, err := screen.Look(context.Background(), now); err != nil {
					b.Fatal(err)
				}

				now = now.Add(1500 * time.Millisecond)
			}

			b.ResetTimer()

			for range b.N {
				reading, err := screen.Look(context.Background(), now)
				if err != nil || (reading.ExpStatus == valobj.LookOK) == (frames[i].name == "none") {
					b.Fatal("not as expected")
				}

				now = now.Add(1500 * time.Millisecond)
			}
		})
	}
}
