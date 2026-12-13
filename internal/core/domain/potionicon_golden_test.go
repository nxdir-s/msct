package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// potionIconGoldenPath holds what the potion bar's icon matcher made of
// every recorded potion scene before the matcher was shared with the
// inventory's stars (Phase 14): each slot's fingerprint, to the bit, and
// what it was taken for, against the test table and the shipped one.
const potionIconGoldenPath string = "../../../testdata/golden/potion_icons.json"

// envWriteGolden, set to 1, makes TestPotionIconsAreUnchanged write the
// golden file from the code as it is instead of checking against it.
const envWriteGolden string = "MSCT_WRITE_GOLDEN"

// potionIconGolden is one slot's fingerprint (a hash of its bits, "none"
// when the slot gave none, "empty" for a bare one) and what it was taken
// for: item, kind and distance (the float64's bits), per table.
type potionIconGolden struct {
	Print string            `json:"print"`
	Slots map[string]string `json:"slots"`
}

// printHash is a fingerprint's bits as a short hash.
func printHash(fp []float32) string {
	buf := make([]byte, 4*len(fp))

	for i := range fp {
		binary.LittleEndian.PutUint32(buf[4*i:], math.Float32bits(fp[i]))
	}

	sum := sha256.Sum256(buf)

	return hex.EncodeToString(sum[:12])
}

// TestPotionIconsAreUnchanged holds the potion bar's icon matcher to what it
// gave before it was made to serve the stars too: byte-identical
// fingerprints and the same matches on every recorded scene and icon.
func TestPotionIconsAreUnchanged(t *testing.T) {
	t.Parallel()

	doc := loadPotionScenes(t)
	bars := map[string]*PotionBar{
		"test":    testPotionBar(t),
		"shipped": NewPotionBar(DefaultRules(), testPotionTable(t, potionTablePath), testCountFont(t)),
	}

	got := map[string]potionIconGolden{}

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]
		frame := loadFrame(t, potionDir+sc.File)

		for j := range sc.Answer.Slots {
			slot := sc.Answer.Slots[j]
			rect := valobj.Rect{X: slot.Rect[0] - sc.At[0], Y: slot.Rect[1] - sc.At[1], W: slot.Rect[2], H: slot.Rect[3]}
			controller := slot.Style == "controller"
			key := sc.File + "#" + strconv.Itoa(slot.Index)

			if rect.X < 0 || rect.Y < 0 || rect.X+rect.W > frame.Width || rect.Y+rect.H > frame.Height {
				continue
			}

			one := potionIconGolden{Slots: map[string]string{}}

			printed, ok := bars["test"].icons.fingerprint(frame, rect, controller, false)

			switch {
			case ok:
				one.Print = printHash(printed.fp)
			case printed.empty:
				one.Print = "empty"
			default:
				one.Print = "none"
			}

			for name, bar := range bars {
				item := bar.icons.slot(frame, rect, controller, sc.Filtered)
				one.Slots[name] = item.item + "|" + item.kind.String() + "|" + strconv.FormatUint(math.Float64bits(item.dist), 16)
			}

			got[key] = one
		}
	}

	for i := range doc.Icons {
		ic := doc.Icons[i]
		frame := loadFrame(t, potionDir+ic.File)

		printed, ok := bars["test"].icons.fingerprint(frame, valobj.Rect{W: frame.Width, H: frame.Height}, false, true)
		require.True(t, ok, ic.Name)

		got["icon:"+ic.File] = potionIconGolden{Print: printHash(printed.fp)}
	}

	if os.Getenv(envWriteGolden) == "1" {
		data, err := json.MarshalIndent(got, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(potionIconGoldenPath, append(data, '\n'), 0o644))

		return
	}

	data, err := os.ReadFile(potionIconGoldenPath)
	require.NoError(t, err)

	var want map[string]potionIconGolden
	require.NoError(t, json.Unmarshal(data, &want))
	require.NotEmpty(t, want)

	assert.Equal(t, len(want), len(got), "as many slots and icons as recorded")

	for key, w := range want {
		assert.Equal(t, w, got[key], key)
	}
}
