package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	// icoHeaderSize is an ICONDIR: reserved, type and count, one WORD each.
	icoHeaderSize = 6
	// icoEntrySize is an ICONDIRENTRY in a .ico file.
	icoEntrySize = 16
	// icoTypeIcon is the ICONDIR type of an icon (2 is a cursor).
	icoTypeIcon = 1
	// icoMaxSide is the largest picture an icon entry can describe; its
	// width and height bytes hold 0 for 256.
	icoMaxSide = 256
	// icoBitCount is what every entry declares: the PNGs are 32-bit RGBA.
	icoBitCount = 32
)

// pngMagic opens every PNG file.
const pngMagic = "\x89PNG\r\n\x1a\n"

// iconImage is one picture of an icon: its side in pixels and its PNG bytes,
// stored as they are (Windows Vista and later read PNG-compressed entries at
// every size).
type iconImage struct {
	side int
	data []byte
}

// newIconImage checks that data is a square PNG of at most 256 pixels a side
// and returns it as an icon picture. name is what errors call it.
func newIconImage(name string, data []byte) (*iconImage, error) {
	if !bytes.HasPrefix(data, []byte(pngMagic)) {
		return nil, &ErrBadIcon{name, "not a PNG file"}
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, &ErrBadIcon{name, "the PNG does not decode: " + err.Error()}
	}

	if cfg.Width != cfg.Height {
		return nil, &ErrBadIcon{name, "not square: " + strconv.Itoa(cfg.Width) + " x " + strconv.Itoa(cfg.Height)}
	}

	if cfg.Width < 1 || cfg.Width > icoMaxSide {
		return nil, &ErrBadIcon{name, "a side of " + strconv.Itoa(cfg.Width) + " px is outside 1 to 256"}
	}

	return &iconImage{side: cfg.Width, data: data}, nil
}

// readPNGs reads the icon pictures named by paths, each a PNG file or a
// folder whose *.png files are all taken. The pictures come back smallest
// first; two of the same size are an error.
func readPNGs(paths []string) ([]iconImage, error) {
	files := make([]string, 0, len(paths))

	for i := range paths {
		info, err := os.Stat(paths[i])
		if err != nil {
			return nil, &ErrRead{paths[i], err}
		}

		if !info.IsDir() {
			files = append(files, paths[i])

			continue
		}

		found, err := filepath.Glob(filepath.Join(paths[i], "*.png"))
		if err != nil {
			return nil, &ErrRead{paths[i], err}
		}

		files = append(files, found...)
	}

	if len(files) == 0 {
		return nil, &ErrBadIcon{strings.Join(paths, ", "), "no PNG files"}
	}

	images := make([]iconImage, 0, len(files))

	for i := range files {
		data, err := os.ReadFile(files[i])
		if err != nil {
			return nil, &ErrRead{files[i], err}
		}

		img, err := newIconImage(files[i], data)
		if err != nil {
			return nil, err
		}

		images = append(images, *img)
	}

	return sortImages(images)
}

// sortImages orders the pictures smallest first and refuses two of one size.
func sortImages(images []iconImage) ([]iconImage, error) {
	slices.SortStableFunc(images, func(a, b iconImage) int {
		return a.side - b.side
	})

	for i := 1; i < len(images); i++ {
		if images[i].side == images[i-1].side {
			return nil, &ErrBadIcon{"the pictures", "two are " + strconv.Itoa(images[i].side) + " px"}
		}
	}

	return images, nil
}

// sideByte is how an icon entry stores a side: 0 means 256.
func sideByte(side int) byte {
	if side >= icoMaxSide {
		return 0
	}

	return byte(side)
}

// encodeICO returns a .ico file holding images in their order: the ICONDIR,
// one 16-byte ICONDIRENTRY per picture, then the PNGs back to back.
func encodeICO(images []iconImage) []byte {
	var buf bytes.Buffer

	header := make([]byte, icoHeaderSize)
	binary.LittleEndian.PutUint16(header[2:], icoTypeIcon)
	binary.LittleEndian.PutUint16(header[4:], uint16(len(images)))
	buf.Write(header)

	offset := icoHeaderSize + icoEntrySize*len(images)

	for i := range images {
		img := &images[i]
		entry := make([]byte, icoEntrySize)
		entry[0] = sideByte(img.side)
		entry[1] = sideByte(img.side)
		binary.LittleEndian.PutUint16(entry[4:], 1)
		binary.LittleEndian.PutUint16(entry[6:], icoBitCount)
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(img.data)))
		binary.LittleEndian.PutUint32(entry[12:], uint32(offset))
		buf.Write(entry)

		offset += len(img.data)
	}

	for i := range images {
		buf.Write(images[i].data)
	}

	return buf.Bytes()
}

// decodeICO reads a .ico file back into its pictures, smallest first. Every
// entry must be a PNG whose size matches what the entry says; name is what
// errors call the file.
func decodeICO(name string, data []byte) ([]iconImage, error) {
	if len(data) < icoHeaderSize {
		return nil, &ErrBadIcon{name, "shorter than an ICONDIR"}
	}

	if binary.LittleEndian.Uint16(data[0:]) != 0 || binary.LittleEndian.Uint16(data[2:]) != icoTypeIcon {
		return nil, &ErrBadIcon{name, "not an icon file"}
	}

	count := int(binary.LittleEndian.Uint16(data[4:]))
	if count == 0 {
		return nil, &ErrBadIcon{name, "holds no pictures"}
	}

	if len(data) < icoHeaderSize+icoEntrySize*count {
		return nil, &ErrBadIcon{name, "its directory is cut short"}
	}

	images := make([]iconImage, 0, count)

	for i := range count {
		entry := data[icoHeaderSize+icoEntrySize*i:]
		size := int(binary.LittleEndian.Uint32(entry[8:]))
		offset := int(binary.LittleEndian.Uint32(entry[12:]))

		if offset < 0 || size < 0 || offset > len(data) || size > len(data)-offset {
			return nil, &ErrBadIcon{name, "picture " + strconv.Itoa(i) + " lies outside the file"}
		}

		img, err := newIconImage(name+" picture "+strconv.Itoa(i), data[offset:offset+size])
		if err != nil {
			return nil, err
		}

		if entry[0] != sideByte(img.side) || entry[1] != sideByte(img.side) {
			return nil, &ErrBadIcon{name, "picture " + strconv.Itoa(i) + "'s entry does not match its " + strconv.Itoa(img.side) + " px PNG"}
		}

		images = append(images, *img)
	}

	return sortImages(images)
}
