package winocr

import (
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// The structures the adapter passes to and gets from the Windows Runtime.
// They are written out here, in a file with no build tag, because
// golang.org/x/sys/windows builds on Windows only: the plain Go of the
// adapter, and its tests on every system, need them too. layout_test.go
// holds each one to the size the Windows SDK gives it, the same on amd64 and
// arm64 (none of them holds a pointer).

// guid is a GUID (guiddef.h): an interface's IID as QueryInterface and
// RoGetActivationFactory take it.
type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// parseGUID reads a GUID written as the SDK's headers write an IID,
// "5A14BC41-5B76-3140-B680-8825562683AC", in either case and without
// braces. It is false for anything else.
func parseGUID(s string) (guid, bool) {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return guid{}, false
	}

	b, err := hex.DecodeString(s[0:8] + s[9:13] + s[14:18] + s[19:23] + s[24:36])
	if err != nil {
		return guid{}, false
	}

	g := guid{
		Data1: binary.BigEndian.Uint32(b[0:4]),
		Data2: binary.BigEndian.Uint16(b[4:6]),
		Data3: binary.BigEndian.Uint16(b[6:8]),
	}

	copy(g.Data4[:], b[8:16])

	return g, true
}

// String is the GUID in lower case without braces, as a WinRT type
// signature writes it.
func (g guid) String() string {
	var b [16]byte

	binary.BigEndian.PutUint32(b[0:4], g.Data1)
	binary.BigEndian.PutUint16(b[4:6], g.Data2)
	binary.BigEndian.PutUint16(b[6:8], g.Data3)
	copy(b[8:16], g.Data4[:])

	h := hex.EncodeToString(b[:])

	return strings.Join([]string{h[0:8], h[8:12], h[12:16], h[16:20], h[20:32]}, "-")
}

// bounds is a Windows.Foundation.Rect (windows.foundation.h, Windows SDK
// 10.0.22621.0): four FLOAT, in pixels of the picture. IOcrWord's
// get_BoundingRect writes one through an out pointer.
type bounds struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}
