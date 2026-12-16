//go:build darwin && cgo

package vision

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// classCrop is where the class name sits in one of the committed
// status-bar frames (testdata/frames/status_gh*.png), cut by hand.
type classCrop struct {
	file string
	rect image.Rectangle
	want string
}

func classCrops() []classCrop {
	return []classCrop{
		{"status_gh28.png", image.Rect(400, 52, 570, 106), "Bandit"},
		{"status_gh28_rogue.png", image.Rect(400, 52, 570, 106), "Rogue"},
		{"status_gh11.png", image.Rect(122, 21, 194, 45), "Bandit"},
		{"status_gh7.png", image.Rect(74, 11, 126, 29), "Bandit"},
	}
}

// loadGray cuts rect out of a PNG under testdata/frames as a grey picture.
func loadGray(t *testing.T, name string, rect image.Rectangle) valobj.Gray {
	t.Helper()

	file, err := os.Open(filepath.Join("..", "..", "..", "testdata", "frames", name))
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)

	rect = rect.Intersect(img.Bounds())
	g := valobj.Gray{Pix: make([]uint8, rect.Dx()*rect.Dy()), Stride: rect.Dx(), Width: rect.Dx(), Height: rect.Dy()}

	for y := range rect.Dy() {
		for x := range rect.Dx() {
			r, gr, b, _ := img.At(rect.Min.X+x, rect.Min.Y+y).RGBA()
			g.Pix[y*g.Stride+x] = uint8((299*(r>>8) + 587*(gr>>8) + 114*(b>>8) + 500) / 1000)
		}
	}

	return g
}

// resize scales g to height pixels tall with bilinear sampling, as a
// stand-in for the upscale the domain does before it asks for text.
func resize(g valobj.Gray, height int) valobj.Gray {
	factor := float64(height) / float64(g.Height)
	width := max(1, int(float64(g.Width)*factor+0.5))
	out := valobj.Gray{Pix: make([]uint8, width*height), Stride: width, Width: width, Height: height}

	for y := range height {
		sy := min(max((float64(y)+0.5)/factor-0.5, 0), float64(g.Height-1))
		y0 := min(int(sy), g.Height-1)
		y1 := min(y0+1, g.Height-1)
		fy := sy - float64(y0)

		for x := range width {
			sx := min(max((float64(x)+0.5)/factor-0.5, 0), float64(g.Width-1))
			x0 := min(int(sx), g.Width-1)
			x1 := min(x0+1, g.Width-1)
			fx := sx - float64(x0)

			top := float64(g.Pix[y0*g.Stride+x0])*(1-fx) + float64(g.Pix[y0*g.Stride+x1])*fx
			bottom := float64(g.Pix[y1*g.Stride+x0])*(1-fx) + float64(g.Pix[y1*g.Stride+x1])*fx
			out.Pix[y*width+x] = uint8(top*(1-fy) + bottom*fy + 0.5)
		}
	}

	return out
}

// TestReadLinesReadsTheClassName is the smoke test of the real Vision
// framework: it needs no permission and no window, only macOS.
func TestReadLinesReadsTheClassName(t *testing.T) {
	adapter := NewAdapter(quietLogger())
	crops := classCrops()
	heights := []int{36, 48, 60}

	for i := range crops {
		crop := &crops[i]
		line := loadGray(t, crop.file, crop.rect)

		images := make([]valobj.Gray, len(heights))
		for j := range heights {
			images[j] = resize(line, heights[j])
		}

		texts, err := adapter.ReadLines(context.Background(), images)
		require.NoError(t, err, crop.file)
		require.Len(t, texts, len(heights))

		for j := range heights {
			t.Logf("%s at %d px: %q", crop.file, heights[j], texts[j])
			assert.Equal(t, crop.want, texts[j], crop.file+" at "+strconv.Itoa(heights[j])+" px")
		}
	}
}

func TestReadLinesKeepsOrderAndLeavesBlanksEmpty(t *testing.T) {
	crops := classCrops()
	bandit := resize(loadGray(t, crops[0].file, crops[0].rect), 60)
	rogue := resize(loadGray(t, crops[1].file, crops[1].rect), 60)
	blank := valobj.Gray{Pix: make([]uint8, 200*60), Stride: 200, Width: 200, Height: 60}

	texts, err := NewAdapter(quietLogger()).ReadLines(context.Background(), []valobj.Gray{rogue, blank, bandit})
	require.NoError(t, err)
	assert.Equal(t, []string{"Rogue", "", "Bandit"}, texts)
}

func TestReadLinesAcceptsAShortLastRow(t *testing.T) {
	// Stride 8, width 6: the last row stops at the width, as a sub-image's
	// does.
	g := valobj.Gray{Pix: make([]uint8, 8*39+6), Stride: 8, Width: 6, Height: 40}

	texts, err := NewAdapter(quietLogger()).ReadLines(context.Background(), []valobj.Gray{g})
	require.NoError(t, err)
	assert.Equal(t, []string{""}, texts)
}
