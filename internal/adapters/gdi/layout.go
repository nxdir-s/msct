package gdi

import "unsafe"

// The Win32 structures and constants the adapter passes to the system. They
// are written out here, in a file with no build tag, because
// golang.org/x/sys/windows builds on Windows only: the plain Go of the
// adapter, and its tests on every system, need them too. layout_test.go
// holds each structure's size to the one the Windows SDK documents, which is
// the same on amd64 and arm64 (none of them holds a pointer).

// rect is a RECT: a rectangle in pixels, right and bottom excluded.
type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// bitmapInfoHeader is a BITMAPINFOHEADER.
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// bitmapInfo is a BITMAPINFO: the header and one RGBQUAD, which a 32-bit
// BI_RGB bitmap does not use.
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

// dibOf is the BITMAPINFO of the DIB section a picture of the given size is
// drawn into: 32 bits per pixel, BI_RGB, and a negative height, which makes
// it top-down (the top row first). Its rows are width*4 bytes, a multiple of
// four already, so they have no padding.
func dibOf(area size) bitmapInfo {
	return bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       area.width,
			Height:      -area.height,
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
		},
	}
}

const (
	// pwClientOnly and pwRenderFullContent are PrintWindow's
	// PW_CLIENTONLY and PW_RENDERFULLCONTENT (Windows 8.1 and later: the
	// window as DWM composes it, DirectX content included).
	pwClientOnly        uint32 = 0x00000001
	pwRenderFullContent uint32 = 0x00000002

	// biRGB is BITMAPINFOHEADER's BI_RGB: no compression.
	biRGB uint32 = 0
	// dibRGBColors is CreateDIBSection's DIB_RGB_COLORS.
	dibRGBColors uintptr = 0

	// monitorDefaultToNearest is MonitorFromWindow's
	// MONITOR_DEFAULTTONEAREST, and mdtEffectiveDPI GetDpiForMonitor's
	// MDT_EFFECTIVE_DPI.
	monitorDefaultToNearest uintptr = 2
	mdtEffectiveDPI         uintptr = 0
)

// hgdiError is SelectObject's HGDI_ERROR, a pseudo handle of -1.
const hgdiError int32 = -1

// errInvalidWindowHandle is ERROR_INVALID_WINDOW_HANDLE: the window is
// gone.
const errInvalidWindowHandle int = 1400

// signed is v as a pointer-sized argument, sign-extended as Windows expects
// of a negative int or of a 32-bit handle on a 64-bit system.
func signed(v int32) uintptr {
	return uintptr(v)
}

// handleOf is the window handle behind a window ID: the ID is the handle's
// low 32 bits (as adapters/win32 hands them out), sign-extended as Windows
// does.
func handleOf(id uint32) uintptr {
	return signed(int32(id))
}
