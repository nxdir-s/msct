package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pngOf returns a w x h PNG with a gradient, so pictures of one size differ
// from each other's bytes only by size.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 200, A: 255})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

// imagesOf returns sorted icon pictures of the given sides.
func imagesOf(t *testing.T, sides ...int) []iconImage {
	t.Helper()

	images := make([]iconImage, 0, len(sides))
	for i := range sides {
		img, err := newIconImage("test", pngOf(t, sides[i], sides[i]))
		require.NoError(t, err)

		images = append(images, *img)
	}

	images, err := sortImages(images)
	require.NoError(t, err)

	return images
}

func TestICORoundTrip(t *testing.T) {
	images := imagesOf(t, 256, 16, 32)
	require.Len(t, images, 3)
	assert.Equal(t, []int{16, 32, 256}, []int{images[0].side, images[1].side, images[2].side})

	data := encodeICO(images)

	// ICONDIR: reserved 0, type 1 (icon), three pictures.
	assert.Equal(t, []byte{0, 0, 1, 0, 3, 0}, data[:6])

	// The 256 px entry stores its sides as 0; the first picture starts
	// right after the three 16-byte entries.
	last := data[6+16*2:]
	assert.Equal(t, byte(0), last[0])
	assert.Equal(t, byte(0), last[1])
	assert.Equal(t, uint16(1), binary.LittleEndian.Uint16(last[4:]))
	assert.Equal(t, uint16(32), binary.LittleEndian.Uint16(last[6:]))
	assert.Equal(t, uint32(6+16*3), binary.LittleEndian.Uint32(data[6+12:]))

	back, err := decodeICO("round trip", data)
	require.NoError(t, err)
	require.Len(t, back, 3)

	for i := range back {
		assert.Equal(t, images[i].side, back[i].side)
		assert.Equal(t, images[i].data, back[i].data)
	}
}

func TestICORefusesBadPictures(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"not a PNG", []byte("GIF89a")},
		{"not square", pngOf(t, 16, 32)},
		{"too large", pngOf(t, 300, 300)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newIconImage(tc.name, tc.data)

			var bad *ErrBadIcon
			assert.ErrorAs(t, err, &bad)
		})
	}

	_, err := sortImages(append(imagesOf(t, 16), imagesOf(t, 16)...))

	var bad *ErrBadIcon
	assert.ErrorAs(t, err, &bad)
}

func TestICORefusesBadFiles(t *testing.T) {
	good := encodeICO(imagesOf(t, 16, 32))

	// The second entry's size grown past the end of the file.
	long := bytes.Clone(good)
	binary.LittleEndian.PutUint32(long[6+16+8:], uint32(len(good)))

	// The first entry claims 24 px for a 16 px PNG.
	wrongSide := bytes.Clone(good)
	wrongSide[6] = 24
	wrongSide[7] = 24

	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"a cursor", []byte{0, 0, 2, 0, 1, 0}},
		{"no pictures", []byte{0, 0, 1, 0, 0, 0}},
		{"directory cut short", good[:6+16]},
		{"picture outside the file", long},
		{"entry and PNG disagree", wrongSide},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeICO(tc.name, tc.data)

			var bad *ErrBadIcon
			assert.ErrorAs(t, err, &bad)
		})
	}
}

func TestReadPNGsTakesFilesAndFolders(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.png"), pngOf(t, 48, 48), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.png"), pngOf(t, 16, 16), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a picture"), 0o600))

	single := filepath.Join(t.TempDir(), "big.png")
	require.NoError(t, os.WriteFile(single, pngOf(t, 256, 256), 0o600))

	images, err := readPNGs([]string{dir, single})
	require.NoError(t, err)
	require.Len(t, images, 3)
	assert.Equal(t, []int{16, 48, 256}, []int{images[0].side, images[1].side, images[2].side})

	_, err = readPNGs([]string{t.TempDir()})

	var bad *ErrBadIcon
	assert.ErrorAs(t, err, &bad)

	_, err = readPNGs([]string{filepath.Join(dir, "missing.png")})

	var read *ErrRead
	assert.ErrorAs(t, err, &read)
}

func TestTheCheckedInIcon(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "packaging", "icon", "msct.ico"))
	require.NoError(t, err)

	images, err := decodeICO("msct.ico", data)
	require.NoError(t, err)

	sides := make([]int, len(images))
	for i := range images {
		sides[i] = images[i].side
	}

	assert.Equal(t, []int{16, 24, 32, 48, 64, 128, 256}, sides)
}
