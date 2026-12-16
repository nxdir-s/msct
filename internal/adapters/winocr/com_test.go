package winocr

import (
	"crypto/sha1"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pinterfaceIID is the IID the Windows Runtime gives a parameterized
// interface: a UUID version 5 (SHA-1) over the pinterface namespace,
// 11F47AD5-7B73-42C0-ABAE-878B1E16ADEE, and the interface's type signature
// in UTF-8 (the Windows Runtime type system's specification, "Guid
// generation for parameterized types").
func pinterfaceIID(t *testing.T, signature string) guid {
	t.Helper()

	namespace, ok := parseGUID("11F47AD5-7B73-42C0-ABAE-878B1E16ADEE")
	require.True(t, ok)

	var data [16]byte

	binary.BigEndian.PutUint32(data[0:4], namespace.Data1)
	binary.BigEndian.PutUint16(data[4:6], namespace.Data2)
	binary.BigEndian.PutUint16(data[6:8], namespace.Data3)
	copy(data[8:16], namespace.Data4[:])

	sum := sha1.Sum(append(data[:], signature...))

	var g guid

	g.Data1 = binary.BigEndian.Uint32(sum[0:4])
	g.Data2 = binary.BigEndian.Uint16(sum[4:6])
	g.Data3 = binary.BigEndian.Uint16(sum[6:8])&0x0FFF | 0x5000
	copy(g.Data4[:], sum[8:16])
	g.Data4[0] = g.Data4[0]&0x3F | 0x80

	return g
}

// sig is an IID as a type signature writes it: lower case, in braces.
func sig(t *testing.T, iid string) string {
	t.Helper()

	g, ok := parseGUID(iid)
	require.True(t, ok, iid)

	return "{" + g.String() + "}"
}

// runtimeClass is the signature of a runtime class: its name and its
// default interface.
func runtimeClass(t *testing.T, name, defaultIID string) string {
	t.Helper()

	return "rc(" + name + ";" + sig(t, defaultIID) + ")"
}

func pinterface(t *testing.T, generic string, args ...string) string {
	t.Helper()

	return "pinterface(" + sig(t, generic) + ";" + strings.Join(args, ";") + ")"
}

// TestTheAlgorithmGivesKnownIIDs checks pinterfaceIID against IIDs that
// windows.foundation.collections.h and windows.foundation.h list for
// interfaces of the standard types, which do not depend on the adapter's
// own IIDs.
func TestTheAlgorithmGivesKnownIIDs(t *testing.T) {
	assert.Equal(t, "2f13c006-a03a-5f69-b090-75a43e33423e", pinterfaceIID(t, pinterface(t, piidVectorView, "string")).String(),
		"IVectorView<HSTRING>")
	assert.Equal(t, "cdb5efb3-5788-509d-9be1-71ccb8a3362a", pinterfaceIID(t, pinterface(t, piidAsyncOperation, "b1")).String(),
		"IAsyncOperation<boolean>")
	assert.Equal(t, "e2fcc7c1-3bfc-5a0b-b2b0-72e769d1cb7e",
		pinterfaceIID(t, pinterface(t, "FAA585EA-6214-4217-AFDA-7F46DE5869B3", "string")).String(), "IIterable<HSTRING>")
}

// TestTheParameterizedIIDsAreComputed computes each parameterized IID the
// adapter asks for from its signature. Each signature holds the IID of
// OcrResult's, OcrLine's or OcrWord's default interface, so a match also
// checks those.
func TestTheParameterizedIIDsAreComputed(t *testing.T) {
	tests := []struct {
		name      string
		signature string
		iid       string
	}{
		{
			"IAsyncOperation<OcrResult>",
			pinterface(t, piidAsyncOperation, runtimeClass(t, "Windows.Media.Ocr.OcrResult", iidOcrResult)),
			iidAsyncOperationOcrResult,
		},
		{
			"IVectorView<OcrLine>",
			pinterface(t, piidVectorView, runtimeClass(t, "Windows.Media.Ocr.OcrLine", iidOcrLine)),
			iidVectorViewOcrLine,
		},
		{
			"IVectorView<OcrWord>",
			pinterface(t, piidVectorView, runtimeClass(t, "Windows.Media.Ocr.OcrWord", iidOcrWord)),
			iidVectorViewOcrWord,
		},
	}

	for i := range tests {
		tt := &tests[i]

		want, ok := parseGUID(tt.iid)
		require.True(t, ok)
		assert.Equal(t, want, pinterfaceIID(t, tt.signature), tt.name+": "+tt.signature)
	}

	assert.Equal(t,
		"pinterface({9fc2b0bb-e446-44e2-aa61-9cab8f636af2};rc(Windows.Media.Ocr.OcrResult;{9bd235b2-175b-3d6a-92e2-388c206e2f63}))",
		tests[0].signature, "the signature as the specification writes it")
}

func TestEveryIIDParsesAndNoneIsUsedTwice(t *testing.T) {
	all := interfaces()
	seen := map[guid]string{}

	for i := range all {
		in := &all[i]

		g, ok := parseGUID(in.iid)
		require.True(t, ok, in.name+": "+in.iid)
		assert.Equal(t, strings.ToLower(in.iid), g.String(), in.name)

		if other, dup := seen[g]; dup {
			t.Errorf("%s and %s have the same IID %s", in.name, other, in.iid)
		}

		seen[g] = in.name
	}

	assert.Len(t, seen, 14)
}

// TestTheSlotsAreAfterTheBaseInterfaces: an interface's own methods come
// after IUnknown's three and IInspectable's three, but IBufferByteAccess,
// which derives from IUnknown alone, starts at 3. The generic interfaces'
// slots are the ones the standard headers fix.
func TestTheSlotsAreAfterTheBaseInterfaces(t *testing.T) {
	assert.Equal(t, 0, slotQueryInterface)
	assert.Equal(t, 2, slotRelease)
	assert.Equal(t, 4, slotGetRuntimeClassName)
	assert.Equal(t, 3, slotBufferByteAccessBuffer)

	for _, slot := range []int{
		slotOcrEngineStaticsTryCreateFromLanguage, slotOcrEngineStaticsTryCreateFromUserProfileLanguages,
		slotLanguageFactoryCreateLanguage, slotBufferFactoryCreate, slotBufferPutLength,
		slotSoftwareBitmapStaticsCreateCopyFromBuffer, slotOcrEngineRecognizeAsync, slotAsyncInfoStatus,
		slotAsyncInfoErrorCode, slotAsyncInfoCancel, slotAsyncOperationGetResults, slotVectorViewGetAt,
		slotVectorViewSize, slotOcrResultLines, slotOcrLineWords, slotOcrWordBoundingRect, slotOcrWordText,
	} {
		assert.GreaterOrEqual(t, slot, 6)
	}

	assert.Equal(t, []int{7, 8, 9}, []int{slotAsyncInfoStatus, slotAsyncInfoErrorCode, slotAsyncInfoCancel}, "IAsyncInfo")
	assert.Equal(t, 8, slotAsyncOperationGetResults, "IAsyncOperation<T>: after put_Completed and get_Completed")
	assert.Equal(t, []int{6, 7}, []int{slotVectorViewGetAt, slotVectorViewSize}, "IVectorView<T>")
	assert.Equal(t, slotOcrEngineStaticsTryCreateFromLanguage+1, slotOcrEngineStaticsTryCreateFromUserProfileLanguages)
	assert.Equal(t, slotOcrWordBoundingRect+1, slotOcrWordText)
}

func TestTheEnumerationsAreTheSDKs(t *testing.T) {
	assert.Equal(t, []uint32{0, 1, 2, 3}, []uint32{asyncStarted, asyncCompleted, asyncCanceled, asyncError}, "AsyncStatus")
	assert.Equal(t, uintptr(87), bitmapPixelFormatBgra8, "BitmapPixelFormat_Bgra8")
}
