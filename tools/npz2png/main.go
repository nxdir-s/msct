// Command npz2png converts the uint8 arrays of a NumPy .npz file to PNG
// files, without loss, so the Go build can read them with image/png.
//
//	GOOS=darwin go run ./tools/npz2png [-o DIR] [-bgr] FILE.npz...
//
// An .npz is a zip of .npy arrays. Each array becomes
// DIR/<file>.<array>.png (DIR defaults to the .npz's own folder):
//
//   - a 2-D array (rows, columns) becomes a grey picture;
//   - a 3-D array (rows, columns, 1) becomes a grey picture;
//   - a 3-D array (rows, columns, 3 or 4) becomes an RGB or RGBA picture,
//     its channels taken in the stored order, or as B, G, R(, A) with -bgr
//     (OpenCV's order).
//
// Only C-ordered uint8 arrays are supported; anything else is an error. The
// NPY header is parsed here; no array is ever unpickled or executed.
package main

import (
	"archive/zip"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// maxArrayBytes bounds one decompressed .npy member.
	maxArrayBytes = 256 << 20

	npyMagic = "\x93NUMPY"
	npyExt   = ".npy"
)

// ErrOpen is an .npz file or one of its members that could not be read.
type ErrOpen struct {
	path string
	err  error
}

func (e *ErrOpen) Error() string {
	return "reading " + e.path + ": " + e.err.Error()
}

func (e *ErrOpen) Unwrap() error {
	return e.err
}

// ErrBadNpy is an .npy member whose header does not parse.
type ErrBadNpy struct {
	name   string
	reason string
}

func (e *ErrBadNpy) Error() string {
	return "array '" + e.name + "': " + e.reason
}

// ErrUnsupportedArray is a well-formed array this tool does not convert.
type ErrUnsupportedArray struct {
	name   string
	reason string
}

func (e *ErrUnsupportedArray) Error() string {
	return "array '" + e.name + "' is not supported: " + e.reason
}

// ErrWrite is a PNG that could not be written.
type ErrWrite struct {
	path string
	err  error
}

func (e *ErrWrite) Error() string {
	return "writing " + e.path + ": " + e.err.Error()
}

func (e *ErrWrite) Unwrap() error {
	return e.err
}

// array is one uint8 array of an .npz: its name, its shape and its bytes in
// C order.
type array struct {
	name  string
	shape []int
	data  []byte
}

// shapeText spells the shape the way NumPy prints it, such as "(46, 820)".
func (a *array) shapeText() string {
	parts := make([]string, len(a.shape))
	for i := range a.shape {
		parts[i] = strconv.Itoa(a.shape[i])
	}

	return "(" + strings.Join(parts, ", ") + ")"
}

func main() {
	out := flag.String("o", "", "folder to write the PNGs to (default: next to each .npz)")
	bgr := flag.Bool("bgr", false, "3- and 4-channel arrays are stored B, G, R(, A)")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "usage: npz2png [-o DIR] [-bgr] FILE.npz...")
		os.Exit(2)
	}

	for i := range files {
		dir := *out
		if len(dir) == 0 {
			dir = filepath.Dir(files[i])
		}

		written, err := convert(files[i], dir, *bgr)
		for j := range written {
			fmt.Println(written[j])
		}

		if err != nil {
			warn(err)
			os.Exit(1)
		}
	}
}

// warn reports err on standard error, as the tool reports every error. A
// close that fails after another error is reported with it.
func warn(err error) {
	fmt.Fprintln(os.Stderr, "npz2png: "+err.Error())
}

// convert writes every array of the .npz at path as a PNG in dir and returns
// one line per file written: "<array> uint8 <shape> -> <png path>".
func convert(path, dir string, bgr bool) ([]string, error) {
	arrays, err := readNpz(path)
	if err != nil {
		return nil, err
	}

	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	written := make([]string, 0, len(arrays))

	for i := range arrays {
		a := &arrays[i]

		img, err := toImage(a, bgr)
		if err != nil {
			return written, err
		}

		dest := filepath.Join(dir, base+"."+a.name+".png")
		if err := writePNG(dest, img); err != nil {
			return written, err
		}

		written = append(written, a.name+" uint8 "+a.shapeText()+" -> "+dest)
	}

	return written, nil
}

// readNpz returns the arrays of the .npz at path, in the zip's order.
func readNpz(path string) (arrays []array, err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, &ErrOpen{path, err}
	}

	defer func() {
		closeErr := z.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			arrays, err = nil, &ErrOpen{path, closeErr}

			return
		}

		warn(&ErrOpen{path, closeErr})
	}()

	arrays = make([]array, 0, len(z.File))

	for i := range z.File {
		f := z.File[i]

		name, ok := arrayName(f.Name)
		if !ok {
			return nil, &ErrBadNpy{f.Name, "member name must be <letters, digits, _ or ->" + npyExt}
		}

		if f.UncompressedSize64 > maxArrayBytes {
			return nil, &ErrUnsupportedArray{name, "larger than " + strconv.Itoa(maxArrayBytes) + " bytes"}
		}

		raw, err := readMember(f)
		if err != nil {
			return nil, &ErrOpen{path + ":" + f.Name, err}
		}

		a, err := parseNpy(name, raw)
		if err != nil {
			return nil, err
		}

		arrays = append(arrays, *a)
	}

	return arrays, nil
}

// readMember returns the decompressed bytes of one zip member, refusing more
// than maxArrayBytes whatever the zip's directory claims.
func readMember(f *zip.File) (raw []byte, err error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}

	defer func() {
		closeErr := r.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			raw, err = nil, closeErr

			return
		}

		warn(&ErrOpen{f.Name, closeErr})
	}()

	raw, err = io.ReadAll(io.LimitReader(r, maxArrayBytes+1))
	if err != nil {
		return nil, err
	}

	if len(raw) > maxArrayBytes {
		return nil, &ErrUnsupportedArray{f.Name, "larger than " + strconv.Itoa(maxArrayBytes) + " bytes"}
	}

	return raw, nil
}

// arrayName is the array a zip member holds: "bar" for "bar.npy". It is false
// for a name that would not be safe as part of a file name.
func arrayName(member string) (string, bool) {
	name, ok := strings.CutSuffix(member, npyExt)
	if !ok || len(name) == 0 {
		return "", false
	}

	for i := range len(name) {
		c := name[i]

		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return "", false
		}
	}

	return name, true
}

// parseNpy reads one .npy file: the magic, the version, the header (a Python
// dict literal with descr, fortran_order and shape) and the data after it.
func parseNpy(name string, raw []byte) (*array, error) {
	if len(raw) < len(npyMagic)+4 || string(raw[:len(npyMagic)]) != npyMagic {
		return nil, &ErrBadNpy{name, "not an NPY file"}
	}

	major := raw[len(npyMagic)]
	pos := len(npyMagic) + 2

	var headerLen int

	switch major {
	case 1:
		headerLen = int(binary.LittleEndian.Uint16(raw[pos:]))
		pos += 2
	case 2, 3:
		if len(raw) < pos+4 {
			return nil, &ErrBadNpy{name, "truncated header"}
		}

		headerLen = int(binary.LittleEndian.Uint32(raw[pos:]))
		pos += 4
	default:
		return nil, &ErrBadNpy{name, "unknown NPY version " + strconv.Itoa(int(major))}
	}

	if headerLen < 0 || headerLen > len(raw)-pos {
		return nil, &ErrBadNpy{name, "truncated header"}
	}

	header := string(raw[pos : pos+headerLen])
	data := raw[pos+headerLen:]

	descr, ok := quoted(header, "descr")
	if !ok {
		return nil, &ErrBadNpy{name, "header has no plain 'descr'"}
	}

	switch descr {
	case "|u1", "<u1", ">u1", "=u1", "u1":
	default:
		return nil, &ErrUnsupportedArray{name, "dtype " + descr + " is not uint8"}
	}

	fortran, ok := value(header, "fortran_order")
	if !ok {
		return nil, &ErrBadNpy{name, "header has no 'fortran_order'"}
	}

	if !strings.HasPrefix(fortran, "False") {
		return nil, &ErrUnsupportedArray{name, "Fortran order"}
	}

	shape, ok := tuple(header, "shape")
	if !ok {
		return nil, &ErrBadNpy{name, "header has no readable 'shape'"}
	}

	want := 1
	for i := range shape {
		if shape[i] != 0 && want > maxArrayBytes/shape[i] {
			return nil, &ErrUnsupportedArray{name, "larger than " + strconv.Itoa(maxArrayBytes) + " bytes"}
		}

		want *= shape[i]
	}

	if want != len(data) {
		return nil, &ErrBadNpy{name, "shape needs " + strconv.Itoa(want) + " bytes, file holds " + strconv.Itoa(len(data))}
	}

	return &array{name: name, shape: shape, data: data}, nil
}

// value returns what follows 'key': in an NPY header, up to the end of the
// header, with leading spaces removed.
func value(header, key string) (string, bool) {
	_, rest, ok := strings.Cut(header, "'"+key+"'")
	if !ok {
		return "", false
	}

	rest = strings.TrimLeft(rest, " ")

	rest, ok = strings.CutPrefix(rest, ":")
	if !ok {
		return "", false
	}

	return strings.TrimLeft(rest, " "), true
}

// quoted returns the string value of key, such as "|u1" for 'descr': '|u1'.
// It is false when the value is not a plain string (a structured dtype).
func quoted(header, key string) (string, bool) {
	rest, ok := value(header, key)
	if !ok {
		return "", false
	}

	rest, ok = strings.CutPrefix(rest, "'")
	if !ok {
		return "", false
	}

	text, _, ok := strings.Cut(rest, "'")

	return text, ok
}

// tuple returns the integers of key's tuple value: (46, 820), (46,) or ().
func tuple(header, key string) ([]int, bool) {
	rest, ok := value(header, key)
	if !ok {
		return nil, false
	}

	rest, ok = strings.CutPrefix(rest, "(")
	if !ok {
		return nil, false
	}

	inside, _, ok := strings.Cut(rest, ")")
	if !ok {
		return nil, false
	}

	fields := strings.Split(inside, ",")
	dims := make([]int, 0, len(fields))

	for i := range fields {
		field := strings.TrimSpace(fields[i])
		if len(field) == 0 {
			continue
		}

		n, err := strconv.Atoi(field)
		if err != nil || n < 0 {
			return nil, false
		}

		dims = append(dims, n)
	}

	return dims, true
}

// toImage wraps the array's bytes as a picture, copying nothing for grey
// arrays. Colour arrays are written as non-premultiplied RGBA, so no value
// is changed.
func toImage(a *array, bgr bool) (image.Image, error) {
	if len(a.shape) != 2 && len(a.shape) != 3 {
		return nil, &ErrUnsupportedArray{a.name, "shape " + a.shapeText() + " is not 2-D or 3-D"}
	}

	h, w := a.shape[0], a.shape[1]
	if h == 0 || w == 0 {
		return nil, &ErrUnsupportedArray{a.name, "shape " + a.shapeText() + " is empty"}
	}

	channels := 1
	if len(a.shape) == 3 {
		channels = a.shape[2]
	}

	rect := image.Rect(0, 0, w, h)

	switch channels {
	case 1:
		return &image.Gray{Pix: a.data, Stride: w, Rect: rect}, nil
	case 3, 4:
		img := image.NewNRGBA(rect)

		first, third := 0, 2
		if bgr {
			first, third = 2, 0
		}

		for i := range w * h {
			src := a.data[i*channels : i*channels+channels]
			dst := img.Pix[i*4 : i*4+4]

			dst[0] = src[first]
			dst[1] = src[1]
			dst[2] = src[third]
			dst[3] = 0xff

			if channels == 4 {
				dst[3] = src[3]
			}
		}

		return img, nil
	default:
		return nil, &ErrUnsupportedArray{a.name, "shape " + a.shapeText() + " has " + strconv.Itoa(channels) + " channels"}
	}
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return &ErrWrite{path, err}
	}

	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, img); err != nil {
		if closeErr := f.Close(); closeErr != nil {
			warn(&ErrWrite{path, closeErr})
		}

		return &ErrWrite{path, err}
	}

	if err := f.Close(); err != nil {
		return &ErrWrite{path, err}
	}

	return nil
}
