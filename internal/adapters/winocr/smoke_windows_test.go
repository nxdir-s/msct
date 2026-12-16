//go:build windows

package winocr

import (
	"context"
	"errors"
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

// These tests reach the real Windows.Media.Ocr. They need no window and no
// desktop. The ones that read skip where Windows has no OCR language for
// en-US or the user's languages (*ErrNoLanguage); the others check the
// plumbing, the IIDs and the slots, with no language at all.

// classCrop is where the class name sits in one of the committed
// status-bar frames (testdata/frames/status_gh*.png), cut by hand: the same
// crops as adapters/vision's read_test.go.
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

// readOrSkip reads images with a new adapter, closed at the end of the
// test, and skips the test where Windows has no OCR language.
func readOrSkip(t *testing.T, images []valobj.Gray) []string {
	t.Helper()

	adapter := NewAdapter(quiet())

	t.Cleanup(func() {
		assert.NoError(t, adapter.Close())
	})

	texts, err := adapter.ReadLines(context.Background(), images)

	var none *ErrNoLanguage
	if errors.As(err, &none) {
		t.Skip("Windows has no OCR language here: " + err.Error())
	}

	require.NoError(t, err)
	require.Len(t, texts, len(images))

	return texts
}

// TestReadLinesReadsTheClassName is the smoke test of the real recognizer,
// with the crops and the heights adapters/vision's is held to.
func TestReadLinesReadsTheClassName(t *testing.T) {
	crops := classCrops()
	heights := []int{36, 48, 60}

	for i := range crops {
		crop := &crops[i]
		line := loadGray(t, crop.file, crop.rect)

		images := make([]valobj.Gray, len(heights))
		for j := range heights {
			images[j] = resize(line, heights[j])
		}

		texts := readOrSkip(t, images)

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

	assert.Equal(t, []string{"Rogue", "", "Bandit"}, readOrSkip(t, []valobj.Gray{rogue, blank, bandit}))
}

func TestReadLinesAcceptsAShortLastRow(t *testing.T) {
	// Stride 8, width 6: the last row stops at the width, as a sub-image's
	// does.
	g := valobj.Gray{Pix: make([]uint8, 8*39+6), Stride: 8, Width: 6, Height: 40}

	assert.Equal(t, []string{""}, readOrSkip(t, []valobj.Gray{g}))
}

// inTheApartment is the real system inside the multithreaded apartment,
// left at the end of the test.
func inTheApartment(t *testing.T) system {
	t.Helper()

	sys := newSystem(quiet())

	cookie, err := sys.enterMTA()
	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, sys.leaveMTA(cookie))
	})

	return sys
}

// className is the runtime class of obj, from IInspectable's
// GetRuntimeClassName.
func className(t *testing.T, sys system, obj uintptr) string {
	t.Helper()

	h, err := sys.get("GetRuntimeClassName", obj, slotGetRuntimeClassName)
	require.NoError(t, err)

	name := sys.stringOf(h)
	require.NoError(t, sys.deleteString(h))

	return name
}

// TestStringsRoundTrip makes an HSTRING and reads it back.
func TestStringsRoundTrip(t *testing.T) {
	sys := inTheApartment(t)

	for _, s := range []string{"en-US", "Henesys Hunting Ground I", "Ellinia ★ é"} {
		h, err := sys.newString(s)
		require.NoError(t, err)
		assert.Equal(t, s, sys.stringOf(h))
		require.NoError(t, sys.deleteString(h))
	}

	h, err := sys.newString("")
	require.NoError(t, err)
	assert.Zero(t, h, "the empty string is the null HSTRING")
	assert.Empty(t, sys.stringOf(0))
}

// TestTheFactoriesAreThere asks for each runtime class's factory or statics
// by the IID com.go gives it: a wrong IID is E_NOINTERFACE here. It needs
// no OCR language.
func TestTheFactoriesAreThere(t *testing.T) {
	sys := inTheApartment(t)

	for _, c := range []struct{ class, iid string }{
		{classOcrEngine, iidOcrEngineStatics},
		{classLanguage, iidLanguageFactory},
		{classBuffer, iidBufferFactory},
		{classSoftwareBitmap, iidSoftwareBitmapStatics},
	} {
		f, err := sys.factory(c.class, c.iid)

		var platform *valobj.ErrPlatform
		if errors.As(err, &platform) && uint32(platform.Code) == hrClassNotRegistered {
			t.Skip(c.class + " is not registered here")
		}

		require.NoError(t, err, c.class)
		require.NotZero(t, f, c.class)
		sys.release(f)
	}
}

// TestTheSlotsAnswerWhatTheyShould makes a language, a buffer and a bitmap
// the way the adapter does, and asks each for its runtime class, which
// shows that the slots that made them are the right ones. With an OCR
// language it checks the recognizer too.
func TestTheSlotsAnswerWhatTheyShould(t *testing.T) {
	sys := inTheApartment(t)
	a := NewAdapter(quiet(), withSystem(sys))

	languages, err := sys.factory(classLanguage, iidLanguageFactory)
	require.NoError(t, err)

	defer sys.release(languages)

	tag, err := sys.newString("en-US")
	require.NoError(t, err)

	language, err := a.object(opLanguage, languages, slotLanguageFactoryCreateLanguage, tag)
	require.NoError(t, err)
	require.NoError(t, sys.deleteString(tag))

	defer sys.release(language)

	assert.Equal(t, classLanguage, className(t, sys, language))

	s := &session{}

	s.bufferFactory, err = sys.factory(classBuffer, iidBufferFactory)
	require.NoError(t, err)

	defer sys.release(s.bufferFactory)

	s.bitmapStatics, err = sys.factory(classSoftwareBitmap, iidSoftwareBitmapStatics)
	require.NoError(t, err)

	defer sys.release(s.bitmapStatics)

	buffer, err := a.object(opBuffer, s.bufferFactory, slotBufferFactoryCreate, 64)
	require.NoError(t, err)
	assert.Equal(t, classBuffer, className(t, sys, buffer))
	sys.release(buffer)

	img := grey(4, 2, 128)

	bitmap, err := a.bitmap(s, bgraOf(&img, 1))
	require.NoError(t, err)
	assert.Equal(t, classSoftwareBitmap, className(t, sys, bitmap))
	sys.release(bitmap)

	engine, err := a.newEngine()

	var none *ErrNoLanguage
	if errors.As(err, &none) {
		t.Skip("Windows has no OCR language here: " + err.Error())
	}

	require.NoError(t, err)
	assert.Equal(t, classOcrEngine, className(t, sys, engine))
	sys.release(engine)
}
