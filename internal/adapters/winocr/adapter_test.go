package winocr

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestNewAdapterOptions(t *testing.T) {
	a := NewAdapter(quiet())
	assert.Equal(t, DefaultTimeout, a.timeout)
	assert.Equal(t, DefaultPadding, a.padding)
	assert.Equal(t, DefaultLanguage, a.language)
	assert.Equal(t, "en-US", a.language)
	assert.Equal(t, time.Millisecond, a.every)
	assert.NotNil(t, a.sys)

	a = NewAdapter(quiet(), WithTimeout(2*time.Second), WithTimeout(0), WithPadding(3), WithPadding(-1), WithLanguage("fr-FR"))
	assert.Equal(t, 2*time.Second, a.timeout)
	assert.Equal(t, 3, a.padding)
	assert.Equal(t, "fr-FR", a.language)

	a = NewAdapter(quiet(), WithPadding(0), WithLanguage(""))
	assert.Zero(t, a.padding)
	assert.Empty(t, a.language)
}

func TestReadLinesOfNothingIsNothing(t *testing.T) {
	f := newFakeSystem()

	lines, err := fakeAdapter(f, newFakeClock()).ReadLines(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, lines)
	assert.Empty(t, f.calls, "no system call")
}

func TestReadLinesRefusesAMalformedImage(t *testing.T) {
	tests := []struct {
		name string
		img  valobj.Gray
	}{
		{"empty", valobj.Gray{}},
		{"stride below width", valobj.Gray{Pix: make([]uint8, 16), Stride: 2, Width: 4, Height: 4}},
		{"too few pixels", valobj.Gray{Pix: make([]uint8, 15), Stride: 4, Width: 4, Height: 4}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSystem()

			_, err := fakeAdapter(f, newFakeClock()).ReadLines(context.Background(), []valobj.Gray{grey(4, 4, 255), tt.img})

			var bad *ErrBadImage
			require.ErrorAs(t, err, &bad)
			assert.Equal(t, 1, bad.Index)
			assert.Empty(t, f.calls, "no system call for a bad batch")
		})
	}
}

func TestReadLinesStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	f := newFakeSystem()

	_, err := fakeAdapter(f, newFakeClock()).ReadLines(ctx, []valobj.Gray{grey(4, 4, 255)})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f.calls)
}

func TestErrorsSayWhatHappened(t *testing.T) {
	assert.Equal(t, "image 2 is empty or shorter than its size says", (&ErrBadImage{Index: 2}).Error())
	assert.Equal(t, "no Windows OCR language is installed for en-US or the user's languages", (&ErrNoLanguage{Language: "en-US"}).Error())
	assert.Equal(t, "no Windows OCR language is installed for the user's languages", (&ErrNoLanguage{}).Error())
}

func TestTimeoutForTakesTheSoonerDeadline(t *testing.T) {
	a := NewAdapter(quiet(), WithTimeout(time.Hour))
	assert.Equal(t, time.Hour, a.timeoutFor(context.Background()))

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	got := a.timeoutFor(ctx)
	assert.LessOrEqual(t, got, time.Minute)
	assert.Greater(t, got, 50*time.Second)
}
