package main

import (
	"archive/zip"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// npy builds a version 1 .npy file for a plain dtype the way NumPy writes it.
func npy(descr, order, shape string, data []byte) []byte {
	return npyWith("{'descr': '"+descr+"', 'fortran_order': "+order+", 'shape': "+shape+", }", data)
}

// npyWith builds a version 1 .npy file around header, a Python dict literal,
// padded with spaces to a multiple of 64 bytes and ended by a newline.
func npyWith(header string, data []byte) []byte {
	pad := 64 - (len(npyMagic)+4+len(header)+1)%64
	header += strings.Repeat(" ", pad) + "\n"

	raw := []byte(npyMagic)
	raw = append(raw, 1, 0)
	raw = binary.LittleEndian.AppendUint16(raw, uint16(len(header)))
	raw = append(raw, header...)

	return append(raw, data...)
}

// member is one file of a test .npz.
type member struct {
	name string
	raw  []byte
}

// writeNpz writes members as a deflated zip and returns its path.
func writeNpz(t *testing.T, file string, members []member) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), file)

	f, err := os.Create(path)
	require.NoError(t, err)

	z := zip.NewWriter(f)

	for i := range members {
		w, err := z.Create(members[i].name)
		require.NoError(t, err)

		_, err = w.Write(members[i].raw)
		require.NoError(t, err)
	}

	require.NoError(t, z.Close())
	require.NoError(t, f.Close())

	return path
}

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()

	f, err := os.Open(path)
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, f.Close())
	}()

	img, err := png.Decode(f)
	require.NoError(t, err)

	return img
}

// ramp returns n bytes counting up from zero and wrapping, so every channel
// of every pixel differs from its neighbours.
func ramp(n int) []byte {
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(i * 7)
	}

	return data
}

func TestConvertGray(t *testing.T) {
	data := ramp(3 * 5)
	path := writeNpz(t, "pic.npz", []member{{name: "bar.npy", raw: npy("|u1", "False", "(3, 5)", data)}})
	out := t.TempDir()

	written, err := convert(path, out, false)
	require.NoError(t, err)

	dest := filepath.Join(out, "pic.bar.png")
	assert.Equal(t, []string{"bar uint8 (3, 5) -> " + dest}, written)

	img, ok := readPNG(t, dest).(*image.Gray)
	require.True(t, ok, "a 2-D array must come out as a grey PNG")
	assert.Equal(t, image.Rect(0, 0, 5, 3), img.Rect)
	assert.Equal(t, data, img.Pix)
}

func TestConvertChannels(t *testing.T) {
	tests := []struct {
		name  string
		shape string
		data  []byte
		bgr   bool
		want  []byte
	}{
		{name: "one channel", shape: "(1, 2, 1)", data: []byte{10, 20}, want: []byte{10, 10, 10, 255, 20, 20, 20, 255}},
		{name: "rgb", shape: "(1, 2, 3)", data: []byte{1, 2, 3, 4, 5, 6}, want: []byte{1, 2, 3, 255, 4, 5, 6, 255}},
		{name: "bgr", shape: "(1, 2, 3)", data: []byte{1, 2, 3, 4, 5, 6}, bgr: true, want: []byte{3, 2, 1, 255, 6, 5, 4, 255}},
		{name: "rgba keeps colour under low alpha", shape: "(2, 1, 4)", data: []byte{200, 100, 50, 3, 9, 8, 7, 0}, want: []byte{200, 100, 50, 3, 9, 8, 7, 0}},
		{name: "bgra", shape: "(1, 1, 4)", data: []byte{1, 2, 3, 4}, bgr: true, want: []byte{3, 2, 1, 4}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			path := writeNpz(t, "pic.npz", []member{{name: "a.npy", raw: npy("|u1", "False", tt.shape, tt.data)}})
			out := t.TempDir()

			_, err := convert(path, out, tt.bgr)
			require.NoError(t, err)

			img := readPNG(t, filepath.Join(out, "pic.a.png"))
			bounds := img.Bounds()
			got := make([]byte, 0, len(tt.want))

			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					switch px := img.(type) {
					case *image.Gray:
						v := px.GrayAt(x, y).Y
						got = append(got, v, v, v, 255)
					case *image.RGBA:
						c := px.RGBAAt(x, y)
						got = append(got, c.R, c.G, c.B, c.A)
					case *image.NRGBA:
						c := px.NRGBAAt(x, y)
						got = append(got, c.R, c.G, c.B, c.A)
					default:
						require.Failf(t, "unexpected image type", "%T", img)
					}
				}
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConvertSeveralArrays(t *testing.T) {
	path := writeNpz(t, "two.npz", []member{
		{name: "first.npy", raw: npy("|u1", "False", "(1, 1)", []byte{1})},
		{name: "second_2.npy", raw: npy("<u1", "False", "(2, 1)", []byte{2, 3})},
	})
	out := t.TempDir()

	written, err := convert(path, out, false)
	require.NoError(t, err)
	require.Len(t, written, 2)

	assert.FileExists(t, filepath.Join(out, "two.first.png"))
	assert.FileExists(t, filepath.Join(out, "two.second_2.png"))
}

func TestConvertRefuses(t *testing.T) {
	long := npy("|u1", "False", "(2, 2)", []byte{1, 2, 3, 4})

	v9 := npy("|u1", "False", "(1, 1)", []byte{1})
	v9[len(npyMagic)] = 9

	tests := []struct {
		name    string
		member  member
		wantErr string
	}{
		{name: "float", member: member{"a.npy", npy("<f4", "False", "(1, 1)", make([]byte, 4))}, wantErr: "array 'a' is not supported: dtype <f4 is not uint8"},
		{name: "uint16", member: member{"a.npy", npy("<u2", "False", "(1, 1)", make([]byte, 2))}, wantErr: "dtype <u2 is not uint8"},
		{name: "structured dtype", member: member{"a.npy", npyWith("{'descr': [('x', '|u1')], 'fortran_order': False, 'shape': (1,), }", []byte{1})}, wantErr: "header has no plain 'descr'"},
		{name: "fortran order", member: member{"a.npy", npy("|u1", "True", "(1, 1)", []byte{1})}, wantErr: "array 'a' is not supported: Fortran order"},
		{name: "one dimension", member: member{"a.npy", npy("|u1", "False", "(4,)", []byte{1, 2, 3, 4})}, wantErr: "shape (4) is not 2-D or 3-D"},
		{name: "four dimensions", member: member{"a.npy", npy("|u1", "False", "(1, 1, 1, 1)", []byte{1})}, wantErr: "shape (1, 1, 1, 1) is not 2-D or 3-D"},
		{name: "two channels", member: member{"a.npy", npy("|u1", "False", "(1, 1, 2)", []byte{1, 2})}, wantErr: "has 2 channels"},
		{name: "empty", member: member{"a.npy", npy("|u1", "False", "(0, 5)", nil)}, wantErr: "shape (0, 5) is empty"},
		{name: "short data", member: member{"a.npy", long[:len(long)-1]}, wantErr: "shape needs 4 bytes, file holds 3"},
		{name: "long data", member: member{"a.npy", append(long[:len(long):len(long)], 9)}, wantErr: "shape needs 4 bytes, file holds 5"},
		{name: "negative shape", member: member{"a.npy", npy("|u1", "False", "(-1, 2)", nil)}, wantErr: "header has no readable 'shape'"},
		{name: "huge shape", member: member{"a.npy", npy("|u1", "False", "(4294967296, 4294967296)", nil)}, wantErr: "larger than"},
		{name: "not npy", member: member{"a.npy", []byte("PK\x03\x04 not an array")}, wantErr: "array 'a': not an NPY file"},
		{name: "unknown version", member: member{"a.npy", v9}, wantErr: "unknown NPY version 9"},
		{name: "truncated header", member: member{"a.npy", []byte(npyMagic + "\x01\x00\xff\x00{")}, wantErr: "truncated header"},
		{name: "path in name", member: member{"../a.npy", long}, wantErr: "member name must be"},
		{name: "not an array", member: member{"readme.txt", []byte("hello")}, wantErr: "member name must be"},
		{name: "no name", member: member{".npy", long}, wantErr: "member name must be"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			path := writeNpz(t, "pic.npz", []member{tt.member})
			out := t.TempDir()

			written, err := convert(path, out, false)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Empty(t, written)

			left, err := os.ReadDir(out)
			require.NoError(t, err)
			assert.Empty(t, left, "nothing may be written for an array that is refused")
		})
	}
}

func TestConvertMissingFile(t *testing.T) {
	_, err := convert(filepath.Join(t.TempDir(), "none.npz"), t.TempDir(), false)
	require.Error(t, err)

	var open *ErrOpen
	require.ErrorAs(t, err, &open)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestNpyVersion2Header(t *testing.T) {
	header := "{'descr': '|u1', 'fortran_order': False, 'shape': (1, 2), }\n"

	raw := []byte(npyMagic)
	raw = append(raw, 2, 0)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(len(header)))
	raw = append(raw, header...)
	raw = append(raw, 7, 8)

	a, err := parseNpy("a", raw)
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, a.shape)
	assert.Equal(t, []byte{7, 8}, a.data)
}

// TestFilterBarAsset checks that the PNG committed in assets/ is exactly
// what this tool makes of the .npz beside it: same size, same grey values.
func TestFilterBarAsset(t *testing.T) {
	assets := filepath.Join("..", "..", "assets")

	arrays, err := readNpz(filepath.Join(assets, "filter_bar.npz"))
	require.NoError(t, err)
	require.Len(t, arrays, 1)

	bar := &arrays[0]
	assert.Equal(t, "bar", bar.name)
	assert.Equal(t, []int{46, 820}, bar.shape)

	img, ok := readPNG(t, filepath.Join(assets, "filter_bar.bar.png")).(*image.Gray)
	require.True(t, ok, "the filter bar must be a grey PNG")
	assert.Equal(t, image.Rect(0, 0, 820, 46), img.Rect)
	assert.Equal(t, bar.data, img.Pix)
}
