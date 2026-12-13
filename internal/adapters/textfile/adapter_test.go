package textfile

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeRecognizer is a ports.TextRecognizer that answers every picture with
// its width, and counts what it was shown.
type fakeRecognizer struct {
	shown int
	err   error
	lines []string
}

func (f *fakeRecognizer) ReadLines(_ context.Context, images []valobj.Gray) ([]string, error) {
	f.shown += len(images)

	if f.err != nil {
		return nil, f.err
	}

	if f.lines != nil {
		return f.lines, nil
	}

	out := make([]string, len(images))
	for i := range images {
		out[i] = "wide " + string(rune('0'+images[i].Width))
	}

	return out, nil
}

func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// picture is a width x 2 picture whose pixels count up from first.
func picture(width int, first uint8) valobj.Gray {
	g := valobj.Gray{Width: width, Height: 2, Stride: width + 3, Pix: make([]uint8, (width+3)*2)}

	for y := range 2 {
		for x := range width {
			g.Pix[y*g.Stride+x] = first + uint8(y*width+x)
		}
	}

	return g
}

func TestAdapterIsThePort(t *testing.T) {
	a, err := NewAdapter(quiet(), filepath.Join(t.TempDir(), "none.json"))
	require.NoError(t, err)

	var _ ports.TextRecognizer = a
}

// The fingerprint is the picture's size and pixels, not what lies beyond
// its rows.
func TestFingerprint(t *testing.T) {
	a, b := picture(4, 10), picture(4, 10)
	b.Pix[4] = 99 // beyond the first row's width

	ka, ok := Fingerprint(&a)
	require.True(t, ok)

	kb, ok := Fingerprint(&b)
	require.True(t, ok)
	assert.Equal(t, ka, kb)
	assert.Len(t, ka, 2*fingerprintBytes)

	c := picture(4, 11)
	kc, _ := Fingerprint(&c)
	assert.NotEqual(t, ka, kc, "another pixel")

	// The same bytes in another shape are another picture.
	d := valobj.Gray{Width: 2, Height: 4, Stride: 2, Pix: []uint8{10, 11, 12, 13, 14, 15, 16, 17}}
	e := valobj.Gray{Width: 4, Height: 2, Stride: 4, Pix: []uint8{10, 11, 12, 13, 14, 15, 16, 17}}
	kd, _ := Fingerprint(&d)
	ke, _ := Fingerprint(&e)
	assert.NotEqual(t, kd, ke)
	assert.Equal(t, ka, ke)

	_, ok = Fingerprint(&valobj.Gray{Width: 4, Height: 2, Stride: 4, Pix: make([]uint8, 5)})
	assert.False(t, ok)
}

// Answers are recorded from a real recognizer once, written, and then given
// from the file without it.
func TestRecordThenAnswer(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "text.json")
	real := &fakeRecognizer{}

	recording, err := NewAdapter(quiet(), path, WithRecorder(real))
	require.NoError(t, err)

	images := []valobj.Gray{picture(3, 0), picture(5, 0), picture(3, 0)}

	lines, err := recording.ReadLines(ctx, images)
	require.NoError(t, err)
	assert.Equal(t, []string{"wide 3", "wide 5", "wide 3"}, lines)
	assert.Equal(t, 2, real.shown, "a picture already answered is not shown again")
	assert.Equal(t, 3, recording.Asked())
	assert.Equal(t, 2, recording.Added())
	assert.Zero(t, recording.Missed())
	require.NoError(t, recording.Save())

	replaying, err := NewAdapter(quiet(), path)
	require.NoError(t, err)

	lines, err = replaying.ReadLines(ctx, []valobj.Gray{picture(5, 0), picture(3, 0), picture(7, 0)})
	require.NoError(t, err)
	assert.Equal(t, []string{"wide 5", "wide 3", ""}, lines, "an unknown picture reads as nothing")
	assert.Equal(t, 1, replaying.Missed())
	assert.Zero(t, replaying.Added())

	// Writing it again gives the same file: the keys are in order.
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, replaying.Save())

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestFailures(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	bad := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte("{"), fileMode))

	var file *ErrFile

	_, err := NewAdapter(quiet(), bad)
	require.ErrorAs(t, err, &file)
	assert.Equal(t, bad, file.Path)
	assert.Contains(t, err.Error(), bad)

	// The recorder's failure comes back as it is, and nothing is kept.
	real := &fakeRecognizer{err: &valobj.ErrTimeout{Op: "text"}}
	a, err := NewAdapter(quiet(), filepath.Join(dir, "text.json"), WithRecorder(real))
	require.NoError(t, err)

	_, err = a.ReadLines(ctx, []valobj.Gray{picture(3, 0)})
	assert.Same(t, real.err, err)
	assert.Zero(t, a.Added())

	real.err, real.lines = nil, []string{"a", "b"}

	var count *valobj.ErrTextCount

	_, err = a.ReadLines(ctx, []valobj.Gray{picture(3, 0)})
	require.ErrorAs(t, err, &count)

	var malformed *ErrBadImage

	_, err = a.ReadLines(ctx, []valobj.Gray{{Width: 3, Height: 3}})
	require.ErrorAs(t, err, &malformed)
	assert.NotEmpty(t, err.Error())

	stopped, cancel := context.WithCancel(ctx)
	cancel()

	_, err = a.ReadLines(stopped, []valobj.Gray{picture(3, 0)})
	assert.ErrorIs(t, err, context.Canceled)

	// A folder that is not there cannot be written to.
	gone, err := NewAdapter(quiet(), filepath.Join(dir, "none", "text.json"))
	require.NoError(t, err)
	require.ErrorAs(t, gone.Save(), &file)
}
