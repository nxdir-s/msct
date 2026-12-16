package main

import (
	"encoding/binary"
	"slices"
	"strconv"
)

// The resource types msct.exe carries (winuser.h).
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
)

const (
	// langEnUS is the language every resource is filed under.
	langEnUS = 0x0409
	// groupIconID, versionID and manifestID are the one resource of each of
	// those types. A manifest with ID 1 is the one the loader applies to the
	// process (CREATEPROCESS_MANIFEST_RESOURCE_ID).
	groupIconID = 1
	versionID   = 1
	manifestID  = 1

	// resDirSize is an IMAGE_RESOURCE_DIRECTORY, resEntrySize an
	// IMAGE_RESOURCE_DIRECTORY_ENTRY and resDataSize an
	// IMAGE_RESOURCE_DATA_ENTRY.
	resDirSize   = 16
	resEntrySize = 8
	resDataSize  = 16
	// resSubdir marks an entry's offset as a subdirectory's.
	resSubdir = 0x80000000

	// grpHeaderSize is a GRPICONDIR and grpEntrySize a GRPICONDIRENTRY,
	// which is packed to WORDs: 14 bytes, not 16.
	grpHeaderSize = 6
	grpEntrySize  = 14
)

// The COFF object (.syso) that carries the resources.
const (
	coffMachineAMD64 = 0x8664
	coffHeaderSize   = 20
	coffSectionSize  = 40
	coffRelocSize    = 10
	coffSymbolSize   = 18

	// coffRsrcFlags is IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ:
	// the flags the Go linker's loadpe files as read-only data, and that it
	// takes as the resources when the section is named .rsrc.
	coffRsrcFlags = 0x00000040 | 0x40000000

	// relAMD64Addr32NB is IMAGE_REL_AMD64_ADDR32NB: the linker writes the
	// target's RVA, here the .rsrc section's RVA plus the stored addend.
	relAMD64Addr32NB = 3

	// symClassStatic is IMAGE_SYM_CLASS_STATIC, the class of a section
	// symbol.
	symClassStatic = 3
	// coffMaxRelocs is the most a section header can count without
	// IMAGE_SCN_LNK_NRELOC_OVFL.
	coffMaxRelocs = 0xFFFF
)

// resource is one leaf of the resource tree: its type, its ID and its bytes,
// filed under langEnUS.
type resource struct {
	typ  uint32
	id   uint32
	data []byte
}

// resources returns the leaves for an icon, a version block and a manifest:
// one RT_ICON per picture (IDs 1, 2, ... in the icon's order), the
// RT_GROUP_ICON that lists them, the RT_VERSION and the RT_MANIFEST.
func resources(images []iconImage, versionBlock, manifest []byte) []resource {
	out := make([]resource, 0, len(images)+3)

	group := make([]byte, grpHeaderSize+grpEntrySize*len(images))
	binary.LittleEndian.PutUint16(group[2:], icoTypeIcon)
	binary.LittleEndian.PutUint16(group[4:], uint16(len(images)))

	for i := range images {
		img := &images[i]
		id := uint32(i + 1)
		entry := group[grpHeaderSize+grpEntrySize*i:]
		entry[0] = sideByte(img.side)
		entry[1] = sideByte(img.side)
		binary.LittleEndian.PutUint16(entry[4:], 1)
		binary.LittleEndian.PutUint16(entry[6:], icoBitCount)
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(img.data)))
		binary.LittleEndian.PutUint16(entry[12:], uint16(id))

		out = append(out, resource{typ: rtIcon, id: id, data: img.data})
	}

	out = append(out,
		resource{typ: rtGroupIcon, id: groupIconID, data: group},
		resource{typ: rtVersion, id: versionID, data: versionBlock},
		resource{typ: rtManifest, id: manifestID, data: manifest},
	)

	return out
}

// rsrcSection is the laid-out .rsrc section: its bytes, and the offsets of
// the OffsetToData fields that need a relocation, each already holding the
// offset of its data within the section (the addend).
type rsrcSection struct {
	data   []byte
	relocs []uint32
}

// align8 rounds n up to a multiple of eight.
func align8(n int) int {
	return (n + 7) &^ 7
}

// layoutRsrc lays the resource tree out the way rc.exe and cvtres do: every
// directory first (the root, then one per type, then one per type and ID),
// then the data entries, then the data, each blob on an 8-byte boundary.
// IDs within a directory are in ascending order, as the loader's binary
// search needs.
func layoutRsrc(leaves []resource) (*rsrcSection, error) {
	sorted := slices.Clone(leaves)
	slices.SortStableFunc(sorted, func(a, b resource) int {
		if a.typ != b.typ {
			return int(a.typ) - int(b.typ)
		}

		return int(a.id) - int(b.id)
	})

	for i := 1; i < len(sorted); i++ {
		if sorted[i].typ == sorted[i-1].typ && sorted[i].id == sorted[i-1].id {
			return nil, &ErrBadResource{"type " + strconv.Itoa(int(sorted[i].typ)) + " ID " + strconv.Itoa(int(sorted[i].id)) + " is given twice"}
		}
	}

	// types[i] is the index in sorted of the first leaf of the i-th type.
	types := make([]int, 0, 4)
	for i := range sorted {
		if i == 0 || sorted[i].typ != sorted[i-1].typ {
			types = append(types, i)
		}
	}

	// The sizes of the three directory levels: the root lists the types,
	// each type directory lists its IDs, each ID directory its one language.
	rootSize := resDirSize + resEntrySize*len(types)
	typesSize := resDirSize*len(types) + resEntrySize*len(sorted)
	idsSize := (resDirSize + resEntrySize) * len(sorted)
	entriesAt := rootSize + typesSize + idsSize

	dataAt := make([]int, len(sorted))
	end := align8(entriesAt + resDataSize*len(sorted))

	for i := range sorted {
		dataAt[i] = end
		end = align8(end + len(sorted[i].data))
	}

	sect := &rsrcSection{data: make([]byte, end), relocs: make([]uint32, 0, len(sorted))}
	buf := sect.data

	putDir(buf[0:], 0, len(types))

	typeAt := rootSize
	idAt := rootSize + typesSize

	for t := range types {
		first := types[t]
		last := len(sorted)

		if t+1 < len(types) {
			last = types[t+1]
		}

		putEntry(buf[resDirSize+resEntrySize*t:], sorted[first].typ, uint32(typeAt)|resSubdir)
		putDir(buf[typeAt:], 0, last-first)

		for i := first; i < last; i++ {
			putEntry(buf[typeAt+resDirSize+resEntrySize*(i-first):], sorted[i].id, uint32(idAt)|resSubdir)

			putDir(buf[idAt:], 0, 1)

			entryAt := entriesAt + resDataSize*i
			putEntry(buf[idAt+resDirSize:], langEnUS, uint32(entryAt))

			binary.LittleEndian.PutUint32(buf[entryAt:], uint32(dataAt[i]))
			binary.LittleEndian.PutUint32(buf[entryAt+4:], uint32(len(sorted[i].data)))
			copy(buf[dataAt[i]:], sorted[i].data)

			sect.relocs = append(sect.relocs, uint32(entryAt))
			idAt += resDirSize + resEntrySize
		}

		typeAt += resDirSize + resEntrySize*(last-first)
	}

	return sect, nil
}

// putDir writes an IMAGE_RESOURCE_DIRECTORY with no date and no version that
// counts named and ID entries.
func putDir(b []byte, named, ids int) {
	binary.LittleEndian.PutUint16(b[12:], uint16(named))
	binary.LittleEndian.PutUint16(b[14:], uint16(ids))
}

// putEntry writes an IMAGE_RESOURCE_DIRECTORY_ENTRY.
func putEntry(b []byte, id, offset uint32) {
	binary.LittleEndian.PutUint32(b[0:], id)
	binary.LittleEndian.PutUint32(b[4:], offset)
}

// encodeCOFF wraps the .rsrc section in an amd64 COFF object, which the Go
// linker loads from a .syso beside a package (cmd/link/internal/loadpe) and
// places as the image's .rsrc (ld/pe.go, addpersrc). The layout: the file
// header, one section header, the section's bytes, its relocations (one
// IMAGE_REL_AMD64_ADDR32NB against symbol 0 per data entry), then the
// symbol table, which holds the section symbol ".rsrc" (static, value 0) and
// its auxiliary section record, and an empty string table.
func encodeCOFF(sect *rsrcSection) ([]byte, error) {
	if len(sect.relocs) > coffMaxRelocs {
		return nil, &ErrBadResource{strconv.Itoa(len(sect.relocs)) + " relocations are more than a section header counts"}
	}

	rawAt := coffHeaderSize + coffSectionSize
	relocAt := rawAt + len(sect.data)
	symAt := relocAt + coffRelocSize*len(sect.relocs)
	const symbols = 2

	out := make([]byte, symAt+coffSymbolSize*symbols+4)

	// IMAGE_FILE_HEADER.
	binary.LittleEndian.PutUint16(out[0:], coffMachineAMD64)
	binary.LittleEndian.PutUint16(out[2:], 1)
	binary.LittleEndian.PutUint32(out[8:], uint32(symAt))
	binary.LittleEndian.PutUint32(out[12:], symbols)

	// IMAGE_SECTION_HEADER.
	sh := out[coffHeaderSize:]
	copy(sh[0:8], ".rsrc")
	binary.LittleEndian.PutUint32(sh[16:], uint32(len(sect.data)))
	binary.LittleEndian.PutUint32(sh[20:], uint32(rawAt))
	binary.LittleEndian.PutUint32(sh[24:], uint32(relocAt))
	binary.LittleEndian.PutUint16(sh[32:], uint16(len(sect.relocs)))
	binary.LittleEndian.PutUint32(sh[36:], coffRsrcFlags)

	copy(out[rawAt:], sect.data)

	for i := range sect.relocs {
		r := out[relocAt+coffRelocSize*i:]
		binary.LittleEndian.PutUint32(r[0:], sect.relocs[i])
		binary.LittleEndian.PutUint32(r[4:], 0)
		binary.LittleEndian.PutUint16(r[8:], relAMD64Addr32NB)
	}

	// Symbol 0: ".rsrc", section 1, value 0, type 0, static, one aux record.
	sym := out[symAt:]
	copy(sym[0:8], ".rsrc")
	binary.LittleEndian.PutUint16(sym[12:], 1)
	sym[16] = symClassStatic
	sym[17] = 1

	// Its IMAGE_AUX_SYMBOL section definition: length, relocations, line
	// numbers (none), checksum (none), number and selection (no COMDAT).
	aux := out[symAt+coffSymbolSize:]
	binary.LittleEndian.PutUint32(aux[0:], uint32(len(sect.data)))
	binary.LittleEndian.PutUint16(aux[4:], uint16(len(sect.relocs)))

	// The string table: only its own 4-byte size.
	binary.LittleEndian.PutUint32(out[symAt+coffSymbolSize*symbols:], 4)

	return out, nil
}

// buildSyso returns the .syso for the pictures, the version and the manifest.
func buildSyso(images []iconImage, v *version, manifest []byte) ([]byte, error) {
	sect, err := layoutRsrc(resources(images, encodeVersion(v), manifest))
	if err != nil {
		return nil, err
	}

	return encodeCOFF(sect)
}
