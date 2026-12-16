package winocr

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestBGRAOfPadsWithTheEdgeColour(t *testing.T) {
	// A 3x2 picture whose edge is mostly 200: the margin is 200.
	img := valobj.Gray{Pix: []uint8{200, 200, 10, 200, 200, 200}, Stride: 3, Width: 3, Height: 2}

	p := bgraOf(&img, 1)

	assert.Equal(t, 5, p.width)
	assert.Equal(t, 4, p.height)

	m := []uint8{200, 200, 200, 255}
	px := func(v uint8) []uint8 { return []uint8{v, v, v, 255} }

	var want []uint8
	for range 5 {
		want = append(want, m...)
	}

	want = append(want, m...)
	want = append(want, px(200)...)
	want = append(want, px(200)...)
	want = append(want, px(10)...)
	want = append(want, m...)

	want = append(want, m...)
	want = append(want, px(200)...)
	want = append(want, px(200)...)
	want = append(want, px(200)...)
	want = append(want, m...)

	for range 5 {
		want = append(want, m...)
	}

	assert.Equal(t, want, p.pix)
}

func TestBGRAOfWithoutPadding(t *testing.T) {
	img := valobj.Gray{Pix: []uint8{1, 2, 99, 3, 4, 99}, Stride: 3, Width: 2, Height: 2}

	p := bgraOf(&img, 0)

	assert.Equal(t, 2, p.width)
	assert.Equal(t, 2, p.height)
	assert.Equal(t, []uint8{1, 1, 1, 255, 2, 2, 2, 255, 3, 3, 3, 255, 4, 4, 4, 255}, p.pix, "the stride's extra column is left out")

	p = bgraOf(&img, -3)
	assert.Equal(t, 2, p.width, "a negative margin is none")
}

func TestBGRAOfAcceptsAShortLastRow(t *testing.T) {
	// Stride 4, width 2: the last row stops at the width.
	img := valobj.Gray{Pix: []uint8{5, 6, 0, 0, 7, 8}, Stride: 4, Width: 2, Height: 2}

	p := bgraOf(&img, 1)

	assert.Equal(t, 4, p.width)
	assert.Equal(t, 4, p.height)
	assert.Len(t, p.pix, 4*4*4)

	at := (2*4 + 2) * 4
	assert.Equal(t, []uint8{8, 8, 8, 255}, p.pix[at:at+4])
}

func TestEdgeOfIsTheMedianOfTheOutermostPixels(t *testing.T) {
	// The domain's pictures: dark text on white with a white border.
	white := grey(10, 6, 255)
	white.Pix[2*10+4] = 0
	assert.Equal(t, uint8(255), edgeOf(&white))

	// A raw crop: light text on a dark ground that it touches.
	dark := grey(8, 4, 20)
	dark.Pix[0], dark.Pix[1], dark.Pix[2] = 250, 250, 250
	assert.Equal(t, uint8(20), edgeOf(&dark))

	// One column, one row, one pixel: every pixel is an edge.
	assert.Equal(t, uint8(7), edgeOf(&valobj.Gray{Pix: []uint8{7, 7, 9}, Stride: 1, Width: 1, Height: 3}))
	assert.Equal(t, uint8(3), edgeOf(&valobj.Gray{Pix: []uint8{1, 3, 9, 3}, Stride: 4, Width: 4, Height: 1}))
	assert.Equal(t, uint8(42), edgeOf(&valobj.Gray{Pix: []uint8{42}, Stride: 1, Width: 1, Height: 1}))

	// An even count: the lower middle value.
	assert.Equal(t, uint8(10), edgeOf(&valobj.Gray{Pix: []uint8{10, 30}, Stride: 2, Width: 2, Height: 1}))
}

func TestValid(t *testing.T) {
	assert.True(t, valid(&valobj.Gray{Pix: make([]uint8, 6), Stride: 4, Width: 2, Height: 2}))
	assert.False(t, valid(&valobj.Gray{}))
	assert.False(t, valid(&valobj.Gray{Pix: make([]uint8, 16), Stride: 2, Width: 4, Height: 4}))
	assert.False(t, valid(&valobj.Gray{Pix: make([]uint8, 5), Stride: 4, Width: 2, Height: 2}))
	assert.False(t, valid(&valobj.Gray{Pix: make([]uint8, 4), Stride: 4, Width: 0, Height: 1}))
}
