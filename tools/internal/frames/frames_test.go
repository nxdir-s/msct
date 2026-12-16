package frames

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestStamp(t *testing.T) {
	at := time.Date(2026, 12, 11, 16, 5, 9, 42_000_000, time.UTC)
	assert.Equal(t, "20261211-160509.042", Stamp(at))
}

func TestSavePNGKeepsColoursAndSkipsStridePadding(t *testing.T) {
	// 2x1 pixels, B G R A, with four bytes of padding in the row.
	frame := &valobj.Frame{
		Pix:    []uint8{10, 20, 30, 0, 40, 50, 60, 255, 9, 9, 9, 9},
		Stride: 12,
		Width:  2,
		Height: 1,
	}

	path := filepath.Join(t.TempDir(), "sub", "shot.png")
	require.NoError(t, SavePNG(path, frame))

	file, err := os.Open(path)
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)
	assert.Equal(t, 2, img.Bounds().Dx())
	assert.Equal(t, 1, img.Bounds().Dy())

	r, g, b, a := img.At(0, 0).RGBA()
	assert.Equal(t, []uint32{30, 20, 10, 255}, []uint32{r >> 8, g >> 8, b >> 8, a >> 8})

	r, g, b, a = img.At(1, 0).RGBA()
	assert.Equal(t, []uint32{60, 50, 40, 255}, []uint32{r >> 8, g >> 8, b >> 8, a >> 8})
}

func TestSavePNGReportsAnUnwritablePath(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))

	err := SavePNG(filepath.Join(blocker, "shot.png"), &valobj.Frame{Pix: make([]uint8, 4), Stride: 4, Width: 1, Height: 1})

	var target *ErrWrite
	require.ErrorAs(t, err, &target)
}

func TestGrayClipsToTheFrame(t *testing.T) {
	frame := &valobj.Frame{
		Pix: []uint8{
			0, 0, 0, 255, 255, 255, 255, 255,
			255, 0, 0, 255, 0, 0, 255, 255,
		},
		Stride: 8,
		Width:  2,
		Height: 2,
	}

	g, ok := Gray(frame, valobj.Rect{X: 1, Y: 0, W: 5, H: 5})
	require.True(t, ok)
	assert.Equal(t, 1, g.Width)
	assert.Equal(t, 2, g.Height)
	assert.Equal(t, []uint8{255, 76}, g.Pix)

	_, ok = Gray(frame, valobj.Rect{X: 2, Y: 0, W: 1, H: 1})
	assert.False(t, ok)
}

func TestResize(t *testing.T) {
	g := valobj.Gray{Pix: []uint8{0, 100, 200, 100}, Stride: 2, Width: 2, Height: 2}

	same := Resize(g, 2)
	assert.Equal(t, g.Pix, same.Pix)

	big := Resize(g, 4)
	assert.Equal(t, 4, big.Width)
	assert.Equal(t, 4, big.Height)
	assert.Equal(t, uint8(0), big.Pix[0])
	assert.Equal(t, uint8(100), big.Pix[3])
	assert.Equal(t, uint8(100), big.Pix[15])

	assert.Zero(t, Resize(valobj.Gray{}, 10).Width)
}

func TestLoadPNGReadsBackWhatSavePNGWrote(t *testing.T) {
	frame := &valobj.Frame{
		Pix:    []uint8{10, 20, 30, 255, 40, 50, 60, 255, 9, 9, 9, 9, 70, 80, 90, 255, 1, 2, 3, 255, 9, 9, 9, 9},
		Stride: 12,
		Width:  2,
		Height: 2,
	}

	path := filepath.Join(t.TempDir(), "shot.png")
	require.NoError(t, SavePNG(path, frame))

	got, err := LoadPNG(path)
	require.NoError(t, err)
	assert.Equal(t, 2, got.Width)
	assert.Equal(t, 2, got.Height)
	assert.Equal(t, 8, got.Stride)
	assert.InDelta(t, 1.0, got.Scale, 0)
	assert.Equal(t, []uint8{10, 20, 30, 255, 40, 50, 60, 255, 70, 80, 90, 255, 1, 2, 3, 255}, got.Pix)
}

func TestLoadPNGReadsEveryKindOfFixture(t *testing.T) {
	// A colour PNG without alpha and one with: the alpha is dropped.
	bar, err := LoadPNG("../../../testdata/frames/exp_win-1024x768.png")
	require.NoError(t, err)
	assert.Equal(t, 143, bar.Width)
	assert.Equal(t, 28, bar.Height)

	row, err := LoadPNG("../../../testdata/frames/party_row_gh7_0.png")
	require.NoError(t, err)
	assert.Equal(t, 160, row.Width)
	assert.Equal(t, 17, row.Height)

	for i := range row.Width * row.Height {
		require.Equal(t, uint8(0xff), row.Pix[i*4+3])
	}
}

func TestLoadPNGFailsWithATypedError(t *testing.T) {
	var bad *ErrRead

	_, err := LoadPNG(filepath.Join(t.TempDir(), "none.png"))
	require.ErrorAs(t, err, &bad)
	assert.Contains(t, err.Error(), "none.png")

	path := filepath.Join(t.TempDir(), "text.png")
	require.NoError(t, os.WriteFile(path, []byte("not a picture"), 0o644))

	_, err = LoadPNG(path)
	require.ErrorAs(t, err, &bad)
}
