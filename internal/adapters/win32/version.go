package win32

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// A program's version resource (GetFileVersionInfoW's block, a
// VS_VERSIONINFO) is read here, in plain Go, rather than with
// VerQueryValueW: the block is a tree of nodes, each a header of three
// 16-bit words (its length in bytes, its value's length, its type: 1 for
// text), a NUL-terminated UTF-16 key, padding to 32 bits, the value, padding
// to 32 bits, and the node's children up to its length.
//
//	VS_VERSION_INFO      (value: VS_FIXEDFILEINFO)
//	  StringFileInfo
//	    040904b0         (a string table: language and code page in hex)
//	      FileDescription (value: the text)
//	  VarFileInfo
//	    Translation      (value: pairs of 16-bit language and code page)

// versionNode is one node of a version resource.
type versionNode struct {
	key   string
	value []byte
	// children is the bytes of the node's children, and size the node's
	// whole length in bytes.
	children []byte
	size     int
}

// readVersionNode reads the node at the start of b. It is false when b does
// not hold a whole node.
func readVersionNode(b []byte) (versionNode, bool) {
	const header = 6

	if len(b) < header {
		return versionNode{}, false
	}

	size := int(binary.LittleEndian.Uint16(b[0:]))
	valueLength := int(binary.LittleEndian.Uint16(b[2:]))
	text := binary.LittleEndian.Uint16(b[4:]) == 1

	if size < header || size > len(b) {
		return versionNode{}, false
	}

	block := b[:size]

	key, ok := utf16Key(block, header)
	if !ok {
		return versionNode{}, false
	}

	valueStart := min(align4(key.end), size)

	valueBytes := valueLength
	if text {
		valueBytes *= 2
	}

	valueEnd := min(valueStart+valueBytes, size)
	childStart := min(align4(valueEnd), size)

	return versionNode{
		key:      key.text,
		value:    block[valueStart:valueEnd],
		children: block[childStart:],
		size:     size,
	}, true
}

// versionKey is a node's key and where the NUL that ends it ends.
type versionKey struct {
	text string
	end  int
}

// utf16Key reads the NUL-terminated UTF-16 key that starts at from. It is
// false without a NUL.
func utf16Key(b []byte, from int) (versionKey, bool) {
	units := make([]uint16, 0, 16)

	for i := from; i+1 < len(b); i += 2 {
		u := binary.LittleEndian.Uint16(b[i:])
		if u == 0 {
			return versionKey{text: string(utf16.Decode(units)), end: i + 2}, true
		}

		units = append(units, u)
	}

	return versionKey{}, false
}

// utf16Text is b as UTF-16 text, up to its first NUL.
func utf16Text(b []byte) string {
	units := make([]uint16, 0, len(b)/2)

	for i := 0; i+1 < len(b); i += 2 {
		u := binary.LittleEndian.Uint16(b[i:])
		if u == 0 {
			break
		}

		units = append(units, u)
	}

	return string(utf16.Decode(units))
}

// align4 is n rounded up to a multiple of 4.
func align4(n int) int {
	return (n + 3) &^ 3
}

// versionChildren is the nodes in b, a node's children, in order.
func versionChildren(b []byte) []versionNode {
	var nodes []versionNode

	for off := 0; off < len(b); {
		node, ok := readVersionNode(b[off:])
		if !ok {
			break
		}

		nodes = append(nodes, node)
		off += align4(node.size)
	}

	return nodes
}

// fileDescription is the FileDescription of a version resource: from the
// string table of the first language the resource lists under Translation
// that has one, else from the first table that has one. It is false when
// the block holds none or cannot be read.
func fileDescription(block []byte) (string, bool) {
	root, ok := readVersionNode(block)
	if !ok || root.key != "VS_VERSION_INFO" {
		return "", false
	}

	var tables []versionNode

	var languages []string

	top := versionChildren(root.children)

	for i := range top {
		switch top[i].key {
		case "StringFileInfo":
			tables = append(tables, versionChildren(top[i].children)...)
		case "VarFileInfo":
			languages = append(languages, translations(top[i].children)...)
		}
	}

	for i := range languages {
		for j := range tables {
			if !strings.EqualFold(tables[j].key, languages[i]) {
				continue
			}

			if text, ok := describedIn(&tables[j]); ok {
				return text, true
			}
		}
	}

	for j := range tables {
		if text, ok := describedIn(&tables[j]); ok {
			return text, true
		}
	}

	return "", false
}

// translations is the string table keys a VarFileInfo's Translation lists,
// in its order: each language and code page as eight hex digits.
func translations(children []byte) []string {
	var keys []string

	vars := versionChildren(children)

	for i := range vars {
		if vars[i].key != "Translation" {
			continue
		}

		v := vars[i].value

		for off := 0; off+3 < len(v); off += 4 {
			language := binary.LittleEndian.Uint16(v[off:])
			codePage := binary.LittleEndian.Uint16(v[off+2:])
			keys = append(keys, fmt.Sprintf("%04x%04x", language, codePage))
		}
	}

	return keys
}

// describedIn is the FileDescription of one string table, without the
// spaces around it. It is false when the table has none, or an empty one.
func describedIn(table *versionNode) (string, bool) {
	stringsIn := versionChildren(table.children)

	for i := range stringsIn {
		if stringsIn[i].key != "FileDescription" {
			continue
		}

		text := strings.TrimSpace(utf16Text(stringsIn[i].value))
		if len(text) != 0 {
			return text, true
		}
	}

	return "", false
}
