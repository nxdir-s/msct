package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`

// testSyso returns a .syso with 16 and 256 px pictures, version 0.9.0 and
// testManifest.
func testSyso(t *testing.T) ([]iconImage, []byte) {
	t.Helper()

	images := imagesOf(t, 16, 256)

	v, err := parseVersion("0.9.0")
	require.NoError(t, err)

	syso, err := buildSyso(images, v, []byte(testManifest))
	require.NoError(t, err)

	return images, syso
}

// TestSysoReadsBackWithDebugPE checks the COFF object as the Go linker's
// loadpe reads it: one .rsrc section of read-only initialised data, one
// ADDR32NB relocation per data entry against symbol 0, and symbol 0 the
// static section symbol ".rsrc" with its auxiliary record.
func TestSysoReadsBackWithDebugPE(t *testing.T) {
	images, syso := testSyso(t)

	f, err := pe.NewFile(bytes.NewReader(syso))
	require.NoError(t, err)

	assert.Equal(t, uint16(pe.IMAGE_FILE_MACHINE_AMD64), f.FileHeader.Machine)
	assert.Equal(t, uint16(0), f.FileHeader.SizeOfOptionalHeader)
	assert.Nil(t, f.OptionalHeader)
	require.Len(t, f.Sections, 1)

	s := f.Sections[0]
	assert.Equal(t, ".rsrc", s.Name)
	assert.Equal(t, uint32(pe.IMAGE_SCN_CNT_INITIALIZED_DATA|pe.IMAGE_SCN_MEM_READ), s.Characteristics)
	assert.Equal(t, uint32(0), s.VirtualAddress)
	assert.Zero(t, s.Size%8)

	data, err := s.Data()
	require.NoError(t, err)

	// Five leaves: two RT_ICON, the group, the version, the manifest.
	require.Len(t, s.Relocs, 5)

	got := make([][]byte, 0, len(s.Relocs))

	for i := range s.Relocs {
		r := s.Relocs[i]
		assert.Equal(t, uint16(3), r.Type, "IMAGE_REL_AMD64_ADDR32NB")
		assert.Equal(t, uint32(0), r.SymbolTableIndex)

		// The relocated field is a data entry's OffsetToData, holding
		// the data's offset in the section as the addend; Size follows.
		addend := binary.LittleEndian.Uint32(data[r.VirtualAddress:])
		size := binary.LittleEndian.Uint32(data[r.VirtualAddress+4:])
		assert.Zero(t, addend%8)
		require.LessOrEqual(t, int(addend+size), len(data))

		got = append(got, data[addend:addend+size])
	}

	assert.Equal(t, images[0].data, got[0], "RT_ICON 1")
	assert.Equal(t, images[1].data, got[1], "RT_ICON 2")
	assert.Equal(t, []byte(testManifest), got[4], "RT_MANIFEST 1")

	// The symbol table: the section symbol and its auxiliary record.
	require.Len(t, f.COFFSymbols, 2)
	require.Len(t, f.Symbols, 1)

	sym := f.Symbols[0]
	assert.Equal(t, ".rsrc", sym.Name)
	assert.Equal(t, int16(1), sym.SectionNumber)
	assert.Equal(t, uint32(0), sym.Value)
	assert.Equal(t, uint16(0), sym.Type)
	assert.Equal(t, uint8(3), sym.StorageClass, "IMAGE_SYM_CLASS_STATIC")

	aux, err := f.COFFSymbolReadSectionDefAux(0)
	require.NoError(t, err)
	assert.Equal(t, s.Size, aux.Size)
	assert.Equal(t, uint16(5), aux.NumRelocs)
}

// TestSysoDirectoryLayout checks the resource tree's offsets against values
// worked out by hand for five leaves of four types.
//
//	  0 root: 16 + 4 entries x 8                 = 48
//	 48 RT_ICON dir, 2 IDs (32); 80 RT_GROUP_ICON (24); 104 RT_VERSION (24); 128 RT_MANIFEST (24)
//	152 five ID directories, one language each, 24 bytes apiece
//	272 five data entries, 16 bytes apiece
//	352 the first data, each blob on 8 bytes
func TestSysoDirectoryLayout(t *testing.T) {
	images := imagesOf(t, 16, 256)
	sect, err := layoutRsrc(resources(images, []byte("version"), []byte(testManifest)))
	require.NoError(t, err)

	b := sect.data
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(b[at:]) }
	u16 := func(at int) uint16 { return binary.LittleEndian.Uint16(b[at:]) }

	assert.Equal(t, uint16(0), u16(12), "the root has no named entries")
	assert.Equal(t, uint16(4), u16(14))

	for _, tc := range []struct {
		entry int
		id    uint32
		dir   uint32
	}{
		{16, 3, 48},
		{24, 14, 80},
		{32, 16, 104},
		{40, 24, 128},
	} {
		assert.Equal(t, tc.id, u32(tc.entry))
		assert.Equal(t, tc.dir|0x80000000, u32(tc.entry+4))
	}

	assert.Equal(t, uint16(2), u16(48+14), "RT_ICON lists two IDs")
	assert.Equal(t, uint32(1), u32(48+16))
	assert.Equal(t, uint32(152)|0x80000000, u32(48+20))
	assert.Equal(t, uint32(2), u32(48+24))
	assert.Equal(t, uint32(176)|0x80000000, u32(48+28))

	// The first ID directory: language 0x0409, pointing at the first data
	// entry (no high bit).
	assert.Equal(t, uint16(1), u16(152+14))
	assert.Equal(t, uint32(0x0409), u32(152+16))
	assert.Equal(t, uint32(272), u32(152+20))

	assert.Equal(t, []uint32{272, 288, 304, 320, 336}, sect.relocs)
	assert.Equal(t, uint32(352), u32(272))
	assert.Equal(t, uint32(len(images[0].data)), u32(276))

	// The group icon lists both pictures: 6 + 2 x 14 bytes.
	group := b[u32(304) : u32(304)+u32(308)]
	require.Len(t, group, 34)
	assert.Equal(t, []byte{0, 0, 1, 0, 2, 0}, group[:6])
	assert.Equal(t, byte(16), group[6])
	assert.Equal(t, uint16(1), binary.LittleEndian.Uint16(group[6+12:]))
	assert.Equal(t, byte(0), group[20], "256 px is stored as 0")
	assert.Equal(t, uint32(len(images[1].data)), binary.LittleEndian.Uint32(group[20+8:]))
	assert.Equal(t, uint16(2), binary.LittleEndian.Uint16(group[20+12:]))
}

func TestLayoutRefusesTwins(t *testing.T) {
	_, err := layoutRsrc([]resource{{typ: rtManifest, id: 1}, {typ: rtManifest, id: 1}})

	var bad *ErrBadResource
	assert.ErrorAs(t, err, &bad)
}

// TestSysoPassesTheCheck walks the object's section with -check's reader:
// in an object the section's RVA is 0, so the addends are the RVAs.
func TestSysoPassesTheCheck(t *testing.T) {
	_, syso := testSyso(t)

	f, err := pe.NewFile(bytes.NewReader(syso))
	require.NoError(t, err)

	data, err := f.Sections[0].Data()
	require.NoError(t, err)

	leaves, err := walkResources(data, &peImage{f: f})
	require.NoError(t, err)
	assert.Len(t, leaves, 5)

	rep := &report{}
	require.NoError(t, checkIcon(leaves, rep))
	require.NoError(t, checkVersion(leaves, rep))
	require.NoError(t, checkManifest(leaves, rep))

	assert.Equal(t, []int{16, 256}, rep.icons)
	assert.Equal(t, "0.9.0.0", rep.fixedVersion)
	assert.Equal(t, "PerMonitorV2", rep.dpiAwareness)
}
