package domain

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// benchRecognizer is a ports.TextRecognizer that answers at once: the
// benchmark measures what the map and class parts cost the look itself,
// not how long Vision takes (tools/readframe -vision reports that).
type benchRecognizer struct {
	text  string
	calls int
}

func (r *benchRecognizer) ReadLines(_ context.Context, images []valobj.Gray) ([]string, error) {
	r.calls++

	out := make([]string, len(images))
	for i := range out {
		out[i] = r.text
	}

	return out, nil
}

// benchTextScreen is benchScreen with the map name and the class wired as
// cmd/msct wires them, over a recognizer that answers at once.
func benchTextScreen(t testing.TB, frame *valobj.Frame, recognizer *benchRecognizer) *Screen {
	t.Helper()

	rules := DefaultRules()
	text := NewTextReader(rules, recognizer)

	return NewScreen(rules, &fakeGameWindow{frame: frame}, testReader(t), testLevels(),
		WithLevelBadge(testBadge(t)), WithFilterWatch(testFilter(t)), WithMesos(testMesosBox(t)),
		WithMapName(NewMapName(rules, text, NewMaps(rules, entity.DefaultMaps()))),
		WithJobName(NewJobName(rules, text, entity.DefaultJobs())))
}

// drawnMapWindow is a picture of the drawn two-map session: the client
// area of an 800 x 600 game with the minimap's info box and the class.
func drawnMapWindow(t testing.TB) *valobj.Frame {
	t.Helper()

	whole := loadFrame(t, "../../../testdata/replay/maps-1x/frame-20260101-120000.000.png")

	client, ok := pixel.View(whole, valobj.Rect{X: 0, Y: 28, W: whole.Width, H: whole.Height - 28})
	require.True(t, ok)

	return pixel.Copy(client)
}

// BenchmarkScreenLookWithText is BenchmarkScreenLook's steady look with the
// Phase 7 parts wired: on the owner's window without a minimap (the info
// box is searched for every 3 s, the class tried every 10 s), on the drawn
// window with both (the box is pictured at every look; the name was read
// once, the class is read every 60 s), and on the owner's capture when it
// is here.
func BenchmarkScreenLookWithText(b *testing.B) {
	frames := []struct {
		name  string
		frame func() *valobj.Frame
	}{
		{"exact", func() *valobj.Frame { return ownersWindow(b) }},
		{"maps", func() *valobj.Frame { return drawnMapWindow(b) }},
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

		b.Run(frames[i].name+"/steady", func(b *testing.B) {
			recognizer := &benchRecognizer{text: "Bandit"}
			screen := benchTextScreen(b, frame, recognizer)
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
				if err != nil || reading.ExpStatus != valobj.LookOK || len(reading.PartErrs) != 0 {
					b.Fatal("not as expected")
				}

				now = now.Add(1500 * time.Millisecond)
			}

			b.ReportMetric(float64(recognizer.calls)/float64(b.N+4), "text-calls/look")
		})
	}
}
