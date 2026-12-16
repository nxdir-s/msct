package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/png"
	"strconv"
	"strings"
	"unicode/utf16"
)

// -check reads a linked exe on its own terms: the PE headers through
// debug/pe, then the resource directory walked here, sharing nothing with
// the writer's layout code, so a mistake in one is not hidden by the other.

const (
	// peResourceDir is IMAGE_DIRECTORY_ENTRY_RESOURCE.
	peResourceDir = 2
	// peSubsystemGUI and peSubsystemConsole are the two subsystems Go
	// links (-H=windowsgui picks the first).
	peSubsystemGUI     = 2
	peSubsystemConsole = 3

	// chkHighBit marks a directory entry's offset as a subdirectory and its
	// name as a string.
	chkHighBit = 0x80000000
)

// requiredStrings are the version strings -check insists on.
func requiredStrings() []string {
	return []string{"FileDescription", "FileVersion", "InternalName", "OriginalFilename", "ProductName", "ProductVersion"}
}

// report is what -check found in an exe.
type report struct {
	subsystem string
	machine   string
	// icons are the sides of the group icon's pictures, in its order.
	icons []int
	// fixedVersion is the fixed part's file version, "a.b.c.d".
	fixedVersion string
	// strings are the version strings, in their order.
	strings      [][2]string
	manifest     int
	dpiAwareness string
}

// text is the report as -check prints it.
func (r *report) text(path string) string {
	var b strings.Builder

	b.WriteString(path + ": " + r.machine + ", " + r.subsystem + "\n")

	sides := make([]string, len(r.icons))
	for i := range r.icons {
		sides[i] = strconv.Itoa(r.icons[i])
	}

	b.WriteString("icon: " + strconv.Itoa(len(r.icons)) + " pictures, " + strings.Join(sides, ", ") + " px\n")
	b.WriteString("version: " + r.fixedVersion + "\n")

	for i := range r.strings {
		b.WriteString("  " + r.strings[i][0] + ": " + r.strings[i][1] + "\n")
	}

	dpi := r.dpiAwareness
	if len(dpi) == 0 {
		dpi = "(none)"
	}

	b.WriteString("manifest: " + strconv.Itoa(r.manifest) + " bytes, dpiAwareness " + dpi + "\n")

	return b.String()
}

// checkExe opens the exe at path and checks its resources.
func checkExe(path string) (rep *report, err error) {
	f, err := pe.Open(path)
	if err != nil {
		return nil, &ErrRead{path, err}
	}

	defer func() {
		closeErr := f.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			rep, err = nil, &ErrRead{path, closeErr}

			return
		}

		warn(&ErrRead{path, closeErr})
	}()

	return checkImage(f)
}

// peImage reads bytes by RVA from the sections of a PE file.
type peImage struct {
	f *pe.File
}

// read returns size bytes at rva, which must lie inside one section's raw
// data.
func (m *peImage) read(rva, size uint32) ([]byte, error) {
	for i := range m.f.Sections {
		s := m.f.Sections[i]
		if rva < s.VirtualAddress || rva-s.VirtualAddress >= s.Size {
			continue
		}

		off := rva - s.VirtualAddress
		if size > s.Size-off {
			return nil, &ErrCheck{"the exe", "RVA " + hex(rva) + " + " + strconv.Itoa(int(size)) + " runs past section " + s.Name}
		}

		data, err := s.Data()
		if err != nil {
			return nil, &ErrCheck{"the exe", "section " + s.Name + " does not read: " + err.Error()}
		}

		if uint64(off)+uint64(size) > uint64(len(data)) {
			return nil, &ErrCheck{"the exe", "section " + s.Name + " is cut short"}
		}

		return data[off : off+size], nil
	}

	return nil, &ErrCheck{"the exe", "RVA " + hex(rva) + " is in no section"}
}

// hex spells n as 0x… for the messages.
func hex(n uint32) string {
	return "0x" + strconv.FormatUint(uint64(n), 16)
}

// checkImage checks the resources of an opened PE file.
func checkImage(f *pe.File) (*report, error) {
	rep := &report{machine: "machine " + hex(uint32(f.FileHeader.Machine))}

	switch f.FileHeader.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		rep.machine = "amd64"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		rep.machine = "arm64"
	}

	var (
		dir       pe.DataDirectory
		subsystem uint16
	)

	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		if oh.NumberOfRvaAndSizes <= peResourceDir {
			return nil, &ErrCheck{"the exe", "has no resource directory"}
		}

		dir, subsystem = oh.DataDirectory[peResourceDir], oh.Subsystem
	case *pe.OptionalHeader32:
		if oh.NumberOfRvaAndSizes <= peResourceDir {
			return nil, &ErrCheck{"the exe", "has no resource directory"}
		}

		dir, subsystem = oh.DataDirectory[peResourceDir], oh.Subsystem
	default:
		return nil, &ErrCheck{"the exe", "is an object file, not an image"}
	}

	switch subsystem {
	case peSubsystemGUI:
		rep.subsystem = "windows GUI"
	case peSubsystemConsole:
		rep.subsystem = "console"
	default:
		rep.subsystem = "subsystem " + strconv.Itoa(int(subsystem))
	}

	if dir.VirtualAddress == 0 || dir.Size == 0 {
		return nil, &ErrCheck{"the exe", "has no resources"}
	}

	img := &peImage{f: f}

	tree, err := img.read(dir.VirtualAddress, dir.Size)
	if err != nil {
		return nil, err
	}

	leaves, err := walkResources(tree, img)
	if err != nil {
		return nil, err
	}

	if err := checkIcon(leaves, rep); err != nil {
		return nil, err
	}

	if err := checkVersion(leaves, rep); err != nil {
		return nil, err
	}

	if err := checkManifest(leaves, rep); err != nil {
		return nil, err
	}

	return rep, nil
}

// leafKey names a resource by its type and ID.
type leafKey struct {
	typ uint32
	id  uint32
}

// walkResources reads the three levels of the resource directory (type, ID,
// language) and returns every leaf's data by type and ID. Named entries are
// skipped: msct.exe has none. A resource in several languages keeps the
// first.
func walkResources(tree []byte, img *peImage) (map[leafKey][]byte, error) {
	leaves := map[leafKey][]byte{}

	types, err := readDir(tree, 0)
	if err != nil {
		return nil, err
	}

	for i := range types {
		name := "type " + strconv.Itoa(int(types[i].id))
		if !types[i].subdir {
			return nil, &ErrCheck{"the resources", name + " points at data, not at a directory of IDs"}
		}

		ids, err := readDir(tree, types[i].offset)
		if err != nil {
			return nil, err
		}

		for j := range ids {
			name := name + " ID " + strconv.Itoa(int(ids[j].id))
			if !ids[j].subdir {
				return nil, &ErrCheck{"the resources", name + " points at data, not at a directory of languages"}
			}

			langs, err := readDir(tree, ids[j].offset)
			if err != nil {
				return nil, err
			}

			if len(langs) == 0 {
				return nil, &ErrCheck{"the resources", name + " has no language"}
			}

			if langs[0].subdir {
				return nil, &ErrCheck{"the resources", name + " has a fourth directory level"}
			}

			data, err := readLeaf(tree, langs[0].offset, img)
			if err != nil {
				return nil, err
			}

			leaves[leafKey{types[i].id, ids[j].id}] = data
		}
	}

	return leaves, nil
}

// dirEntry is one ID entry of a resource directory.
type dirEntry struct {
	id     uint32
	offset uint32
	subdir bool
}

// readDir reads the IMAGE_RESOURCE_DIRECTORY at offset in tree and its ID
// entries.
func readDir(tree []byte, offset uint32) ([]dirEntry, error) {
	if uint64(offset)+16 > uint64(len(tree)) {
		return nil, &ErrCheck{"the resources", "a directory at " + hex(offset) + " lies outside the tree"}
	}

	named := int(binary.LittleEndian.Uint16(tree[offset+12:]))
	ids := int(binary.LittleEndian.Uint16(tree[offset+14:]))
	at := uint64(offset) + 16

	if at+8*uint64(named+ids) > uint64(len(tree)) {
		return nil, &ErrCheck{"the resources", "the directory at " + hex(offset) + " runs past the tree"}
	}

	out := make([]dirEntry, 0, ids)

	for k := range named + ids {
		e := tree[at+8*uint64(k):]
		name := binary.LittleEndian.Uint32(e[0:])
		target := binary.LittleEndian.Uint32(e[4:])

		if name&chkHighBit != 0 {
			continue
		}

		out = append(out, dirEntry{id: name, offset: target &^ chkHighBit, subdir: target&chkHighBit != 0})
	}

	for k := 1; k < len(out); k++ {
		if out[k].id <= out[k-1].id {
			return nil, &ErrCheck{"the resources", "the IDs of the directory at " + hex(offset) + " are not in ascending order"}
		}
	}

	return out, nil
}

// readLeaf reads the IMAGE_RESOURCE_DATA_ENTRY at offset in tree and the
// data its RVA names.
func readLeaf(tree []byte, offset uint32, img *peImage) ([]byte, error) {
	if uint64(offset)+16 > uint64(len(tree)) {
		return nil, &ErrCheck{"the resources", "a data entry at " + hex(offset) + " lies outside the tree"}
	}

	rva := binary.LittleEndian.Uint32(tree[offset:])
	size := binary.LittleEndian.Uint32(tree[offset+4:])

	return img.read(rva, size)
}

// checkIcon finds the group icon (the lowest RT_GROUP_ICON ID, which
// Explorer shows) and checks that every picture it lists is an RT_ICON of
// the listed size whose PNG has the listed sides. Old-style DIB pictures
// are counted by their entry alone.
func checkIcon(leaves map[leafKey][]byte, rep *report) error {
	group, ok := lowest(leaves, 14)
	if !ok {
		return &ErrCheck{"the icon", "there is no RT_GROUP_ICON"}
	}

	if len(group) < 6 || binary.LittleEndian.Uint16(group[0:]) != 0 || binary.LittleEndian.Uint16(group[2:]) != 1 {
		return &ErrCheck{"the icon", "the RT_GROUP_ICON is not an icon directory"}
	}

	count := int(binary.LittleEndian.Uint16(group[4:]))
	if count == 0 || len(group) < 6+14*count {
		return &ErrCheck{"the icon", "the RT_GROUP_ICON lists " + strconv.Itoa(count) + " pictures in " + strconv.Itoa(len(group)) + " bytes"}
	}

	for k := range count {
		e := group[6+14*k:]
		side := int(e[0])

		if side == 0 {
			side = 256
		}

		if e[1] != e[0] {
			return &ErrCheck{"the icon", "picture " + strconv.Itoa(k) + " is not square"}
		}

		size := binary.LittleEndian.Uint32(e[8:])
		id := uint32(binary.LittleEndian.Uint16(e[12:]))

		data, ok := leaves[leafKey{3, id}]
		if !ok {
			return &ErrCheck{"the icon", "picture " + strconv.Itoa(k) + " names RT_ICON " + strconv.Itoa(int(id)) + ", which is missing"}
		}

		if uint32(len(data)) != size {
			return &ErrCheck{"the icon", "RT_ICON " + strconv.Itoa(int(id)) + " holds " + strconv.Itoa(len(data)) + " bytes, the group says " + strconv.Itoa(int(size))}
		}

		if bytes.HasPrefix(data, []byte(pngMagic)) {
			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				return &ErrCheck{"the icon", "RT_ICON " + strconv.Itoa(int(id)) + "'s PNG does not decode: " + err.Error()}
			}

			if cfg.Width != side || cfg.Height != side {
				return &ErrCheck{"the icon", "RT_ICON " + strconv.Itoa(int(id)) + " is " + strconv.Itoa(cfg.Width) + " x " + strconv.Itoa(cfg.Height) + ", the group says " + strconv.Itoa(side)}
			}
		}

		rep.icons = append(rep.icons, side)
	}

	return nil
}

// lowest returns the data of the resource of type typ with the lowest ID.
func lowest(leaves map[leafKey][]byte, typ uint32) ([]byte, bool) {
	var (
		best   []byte
		bestID uint32
		found  bool
	)

	for key, data := range leaves {
		if key.typ != typ || (found && key.id >= bestID) {
			continue
		}

		best, bestID, found = data, key.id, true
	}

	return best, found
}

// vNode is one block of a VS_VERSIONINFO as -check reads it.
type vNode struct {
	// length is the block's wLength.
	length   int
	key      string
	text     bool
	value    []byte
	children []vNode
}

// align4 rounds n up to a multiple of four.
func align4(n int) int {
	return (n + 3) &^ 3
}

// parseVNode reads the block at the start of b: the header, the key up to
// its NUL, the value after the key's padding (2 bytes per wValueLength for
// text, 1 for binary), then children, each on a DWORD, up to wLength.
func parseVNode(b []byte) (*vNode, error) {
	if len(b) < 6 {
		return nil, &ErrCheck{"the version", "a block is cut short"}
	}

	n := &vNode{length: int(binary.LittleEndian.Uint16(b[0:]))}
	valueLength := int(binary.LittleEndian.Uint16(b[2:]))
	n.text = binary.LittleEndian.Uint16(b[4:]) == 1

	if n.length < 6 || n.length > len(b) {
		return nil, &ErrCheck{"the version", "a block's wLength " + strconv.Itoa(n.length) + " does not fit its " + strconv.Itoa(len(b)) + " bytes"}
	}

	b = b[:n.length]
	pos := 6
	var units []uint16

	for {
		if pos+2 > len(b) {
			return nil, &ErrCheck{"the version", "a key has no NUL"}
		}

		u := binary.LittleEndian.Uint16(b[pos:])
		pos += 2

		if u == 0 {
			break
		}

		units = append(units, u)
	}

	n.key = string(utf16.Decode(units))
	pos = align4(pos)

	if n.text {
		valueLength *= 2
	}

	if pos+valueLength > len(b) {
		return nil, &ErrCheck{"the version", "the value of '" + n.key + "' runs past its block"}
	}

	n.value = b[pos : pos+valueLength]
	pos = align4(pos + valueLength)

	for pos < len(b) {
		child, err := parseVNode(b[pos:])
		if err != nil {
			return nil, err
		}

		n.children = append(n.children, *child)
		pos = align4(pos + child.length)
	}

	return n, nil
}

// textValue is a String's value without its NUL.
func (n *vNode) textValue() string {
	units := make([]uint16, 0, len(n.value)/2)

	for k := 0; k+1 < len(n.value); k += 2 {
		u := binary.LittleEndian.Uint16(n.value[k:])
		if u == 0 {
			break
		}

		units = append(units, u)
	}

	return string(utf16.Decode(units))
}

// checkVersion reads the RT_VERSION with ID 1: the VS_VERSION_INFO key, the
// fixed part's signature and file version, every string of every table, and
// that each required string is there and not empty.
func checkVersion(leaves map[leafKey][]byte, rep *report) error {
	data, ok := leaves[leafKey{16, 1}]
	if !ok {
		return &ErrCheck{"the version", "there is no RT_VERSION 1"}
	}

	root, err := parseVNode(data)
	if err != nil {
		return err
	}

	if root.key != "VS_VERSION_INFO" {
		return &ErrCheck{"the version", "the root key is '" + root.key + "'"}
	}

	if len(root.value) != 52 || binary.LittleEndian.Uint32(root.value[0:]) != 0xFEEF04BD {
		return &ErrCheck{"the version", "the fixed part is not a VS_FIXEDFILEINFO"}
	}

	ms := binary.LittleEndian.Uint32(root.value[8:])
	ls := binary.LittleEndian.Uint32(root.value[12:])
	rep.fixedVersion = strconv.Itoa(int(ms>>16)) + "." + strconv.Itoa(int(ms&0xFFFF)) + "." + strconv.Itoa(int(ls>>16)) + "." + strconv.Itoa(int(ls&0xFFFF))

	found := map[string]string{}

	for i := range root.children {
		sfi := &root.children[i]
		if sfi.key != "StringFileInfo" {
			continue
		}

		for j := range sfi.children {
			table := &sfi.children[j]

			for k := range table.children {
				s := &table.children[k]
				value := s.textValue()
				found[s.key] = value
				rep.strings = append(rep.strings, [2]string{s.key, value})
			}
		}
	}

	need := requiredStrings()
	for i := range need {
		if len(found[need[i]]) == 0 {
			return &ErrCheck{"the version", "the string " + need[i] + " is missing or empty"}
		}
	}

	return nil
}

// checkManifest reads the RT_MANIFEST with ID 1, the one the loader applies.
func checkManifest(leaves map[leafKey][]byte, rep *report) error {
	data, ok := leaves[leafKey{24, 1}]
	if !ok {
		return &ErrCheck{"the manifest", "there is no RT_MANIFEST 1"}
	}

	info, err := readManifest(data)
	if err != nil {
		return err
	}

	rep.manifest = len(data)
	rep.dpiAwareness = info.dpiAwareness

	return nil
}
