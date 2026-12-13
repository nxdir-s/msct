package pixel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// TestResizeAreaFrameIsOpenCVs holds ResizeAreaFrame to what
// cv2.resize(src, (w, h), interpolation=cv2.INTER_AREA) gave for a 3 x 2
// picture (OpenCV 4.12.0 on this Mac, the one the potion fingerprints were
// checked against): growing both ways, growing one way and shrinking
// the other, shrinking both.
func TestResizeAreaFrameIsOpenCVs(t *testing.T) {
	src := [][][3]uint8{
		{{10, 200, 30}, {250, 0, 90}, {70, 140, 255}},
		{{0, 60, 120}, {180, 220, 5}, {33, 99, 177}},
	}

	f := NewFrame(3, 2)
	for y := range src {
		for x := range src[y] {
			copy(f.Pix[y*f.Stride+x*4:], src[y][x][:])
		}
	}

	tests := []struct {
		w, h int
		want [][][3]uint8
	}{
		{5, 7, [][][3]uint8{
			{{10, 200, 30}, {90, 133, 50}, {250, 0, 90}, {130, 93, 200}, {70, 140, 255}},
			{{10, 200, 30}, {90, 133, 50}, {250, 0, 90}, {130, 93, 200}, {70, 140, 255}},
			{{10, 200, 30}, {90, 133, 50}, {250, 0, 90}, {130, 93, 200}, {70, 140, 255}},
			{{5, 130, 75}, {75, 123, 66}, {215, 110, 48}, {106, 116, 160}, {52, 120, 216}},
			{{0, 60, 120}, {60, 113, 82}, {180, 220, 5}, {82, 139, 120}, {33, 99, 177}},
			{{0, 60, 120}, {60, 113, 82}, {180, 220, 5}, {82, 139, 120}, {33, 99, 177}},
			{{0, 60, 120}, {60, 113, 82}, {180, 220, 5}, {82, 139, 120}, {33, 99, 177}},
		}},
		{4, 3, [][][3]uint8{
			{{10, 200, 30}, {170, 67, 70}, {190, 47, 145}, {70, 140, 255}},
			{{5, 130, 75}, {145, 117, 56}, {160, 113, 104}, {52, 120, 216}},
			{{0, 60, 120}, {120, 167, 43}, {131, 180, 62}, {33, 99, 177}},
		}},
		{2, 1, [][][3]uint8{{{75, 123, 66}, {106, 116, 160}}}},
		{7, 2, [][][3]uint8{
			{{10, 200, 30}, {10, 200, 30}, {170, 67, 70}, {250, 0, 90}, {190, 47, 145}, {70, 140, 255}, {70, 140, 255}},
			{{0, 60, 120}, {0, 60, 120}, {120, 167, 43}, {180, 220, 5}, {131, 180, 62}, {33, 99, 177}, {33, 99, 177}},
		}},
	}

	for i := range tests {
		tt := &tests[i]

		got, ok := ResizeAreaFrame(f, valobj.Rect{W: 3, H: 2}, tt.w, tt.h)
		require.True(t, ok)

		for y := range tt.want {
			for x := range tt.want[y] {
				p := got.Pix[y*got.Stride+x*4:]
				assert.Equal(t, tt.want[y][x], [3]uint8{p[0], p[1], p[2]}, "%dx%d at %d,%d", tt.w, tt.h, x, y)
				assert.Equal(t, uint8(255), p[3])
			}
		}
	}

	_, ok := ResizeAreaFrame(f, valobj.Rect{X: 5, Y: 5, W: 2, H: 2}, 4, 4)
	assert.False(t, ok, "an area outside the picture")
}
