package winocr

// Every runtime class name, interface ID (IID) and vtable slot the adapter
// uses, each with the public source it was taken from: a header of the
// Windows SDK, version 10.0.22621.0 (Include/10.0.22621.0/winrt and /um),
// or the .idl it is generated from. None of them could be read while this
// was written: the values come from the published headers as they were
// known, and a value marked UNVERIFIED is one the owner should check
// against the header before trusting it. A wrong IID fails safely, with
// E_NOINTERFACE from QueryInterface or RoGetActivationFactory; a wrong slot
// calls the wrong method, which is why each answer the flow depends on is
// checked where it can be (read.go).
//
// A slot counts from the start of the vtable: IUnknown's three methods
// (QueryInterface 0, AddRef 1, Release 2), then IInspectable's three
// (GetIids 3, GetRuntimeClassName 4, GetTrustLevel 5), then the
// interface's own methods in the order the header declares them, a
// property's get_ before its put_. An interface that derives from IUnknown
// alone (IBufferByteAccess) starts its own methods at 3.
//
// com_test.go checks that every IID parses and that none is used twice, and
// computes each parameterized interface's IID from its WinRT type signature
// (a UUID version 5 over the pinterface namespace, as the Windows Runtime
// does), which cross-checks the IIDs of IOcrResult, IOcrLine and IOcrWord
// that the signatures contain.

// The runtime classes. The names are the WinRT type names, which the
// headers spell as RuntimeClass_Windows_..._X.
const (
	// classOcrEngine is Windows.Media.Ocr.OcrEngine (windows.media.ocr.h):
	// static members only, through IOcrEngineStatics.
	classOcrEngine string = "Windows.Media.Ocr.OcrEngine"
	// classLanguage is Windows.Globalization.Language
	// (windows.globalization.h), made through ILanguageFactory.
	classLanguage string = "Windows.Globalization.Language"
	// classBuffer is Windows.Storage.Streams.Buffer
	// (windows.storage.streams.h), made through IBufferFactory.
	classBuffer string = "Windows.Storage.Streams.Buffer"
	// classSoftwareBitmap is Windows.Graphics.Imaging.SoftwareBitmap
	// (windows.graphics.imaging.h): its statics, ISoftwareBitmapStatics.
	classSoftwareBitmap string = "Windows.Graphics.Imaging.SoftwareBitmap"
)

// The interface IDs, as the headers write them in MIDL_INTERFACE(...).
const (
	// iidAsyncInfo is IAsyncInfo (asyncinfo.h, AsyncInfo.idl): a fixed
	// IID, not a parameterized one; every async operation has it.
	iidAsyncInfo string = "00000036-0000-0000-C000-000000000046"
	// iidBufferByteAccess is Windows::Storage::Streams::IBufferByteAccess
	// (robuffer.h), the raw bytes behind an IBuffer.
	iidBufferByteAccess string = "905A0FEF-BC53-11DF-8C49-001E4FC686DA"

	// iidOcrEngineStatics is IOcrEngineStatics (windows.media.ocr.h).
	// UNVERIFIED: check against windows.media.ocr.h.
	iidOcrEngineStatics string = "5BFFA85A-3384-3540-9940-699120D428A8"
	// iidLanguageFactory is ILanguageFactory (windows.globalization.h).
	// UNVERIFIED: check against windows.globalization.h.
	iidLanguageFactory string = "9B0252AC-0C27-44F8-B792-9793FB66C63E"
	// iidBufferFactory is IBufferFactory (windows.storage.streams.h).
	// UNVERIFIED: check against windows.storage.streams.h.
	iidBufferFactory string = "71AF914D-C10F-484B-BC50-14BC623B3A27"
	// iidSoftwareBitmapStatics is ISoftwareBitmapStatics
	// (windows.graphics.imaging.h).
	// UNVERIFIED: check against windows.graphics.imaging.h.
	iidSoftwareBitmapStatics string = "DF0385DB-672F-4A9D-806E-C2442F343E86"

	// iidOcrResult, iidOcrLine and iidOcrWord are the default interfaces
	// of OcrResult, OcrLine and OcrWord (windows.media.ocr.h). They are
	// not asked for: they are part of the signatures of the parameterized
	// IIDs below, whose computed values match the ones the header lists
	// (com_test.go).
	iidOcrResult string = "9BD235B2-175B-3D6A-92E2-388C206E2F63"
	iidOcrLine   string = "0043A16F-E31F-3A24-899C-D444BD088124"
	iidOcrWord   string = "3C2A477A-5CD9-3525-BA2A-23D1E0A68A1D"

	// piidAsyncOperation and piidVectorView are the generic interfaces
	// IAsyncOperation`1 (windows.foundation.h) and IVectorView`1
	// (windows.foundation.collections.h), the first part of a
	// parameterized interface's signature.
	piidAsyncOperation string = "9FC2B0BB-E446-44E2-AA61-9CAB8F636AF2"
	piidVectorView     string = "BBE1FA4C-B0E3-4583-BAEF-1F1B2E483E56"

	// iidAsyncOperationOcrResult is IAsyncOperation<OcrResult*>
	// (__FIAsyncOperation_1_Windows__CMedia__COcr__COcrResult,
	// windows.media.ocr.h), what RecognizeAsync answers. The adapter asks
	// the answer for it to be sure the slot gave the operation.
	iidAsyncOperationOcrResult string = "C7D7118E-AE36-59C0-AC76-7BADEE711C8B"
	// iidVectorViewOcrLine is IVectorView<OcrLine*>
	// (__FIVectorView_1_Windows__CMedia__COcr__COcrLine,
	// windows.media.ocr.h), what IOcrResult's get_Lines answers.
	iidVectorViewOcrLine string = "60C76EAC-8875-5DDB-A19B-65A3936279EA"
	// iidVectorViewOcrWord is IVectorView<OcrWord*>
	// (__FIVectorView_1_Windows__CMedia__COcr__COcrWord,
	// windows.media.ocr.h), what IOcrLine's get_Words answers.
	iidVectorViewOcrWord string = "805A60C7-DF4F-527C-86B2-E29E439A83D2"
)

// The vtable slots.
const (
	// slotQueryInterface and slotRelease are IUnknown's (unknwn.h).
	slotQueryInterface int = 0
	slotRelease        int = 2
	// slotGetRuntimeClassName is IInspectable's (inspectable.h). The
	// adapter does not call it; the Windows-only tests do, to check what a
	// slot answered.
	slotGetRuntimeClassName int = 4

	// slotBufferByteAccessBuffer is IBufferByteAccess::Buffer(byte**)
	// (robuffer.h). IBufferByteAccess derives from IUnknown, not
	// IInspectable, so its one method is slot 3.
	slotBufferByteAccessBuffer int = 3

	// slotOcrEngineStaticsTryCreateFromLanguage and
	// slotOcrEngineStaticsTryCreateFromUserProfileLanguages are
	// IOcrEngineStatics' (windows.media.ocr.h): get_MaxImageDimension 6,
	// get_AvailableRecognizerLanguages 7, IsLanguageSupported 8,
	// TryCreateFromLanguage 9, TryCreateFromUserProfileLanguages 10.
	// UNVERIFIED: the order of IOcrEngineStatics' methods.
	slotOcrEngineStaticsTryCreateFromLanguage             int = 9
	slotOcrEngineStaticsTryCreateFromUserProfileLanguages int = 10

	// slotLanguageFactoryCreateLanguage is ILanguageFactory's one method,
	// CreateLanguage(HSTRING, ILanguage**) (windows.globalization.h).
	slotLanguageFactoryCreateLanguage int = 6

	// slotBufferFactoryCreate is IBufferFactory's one method,
	// Create(UINT32 capacity, IBuffer**) (windows.storage.streams.h).
	slotBufferFactoryCreate int = 6
	// slotBufferPutLength is IBuffer's put_Length(UINT32)
	// (windows.storage.streams.h): get_Capacity 6, get_Length 7,
	// put_Length 8.
	slotBufferPutLength int = 8

	// slotSoftwareBitmapStaticsCreateCopyFromBuffer is
	// ISoftwareBitmapStatics' CreateCopyFromBuffer(IBuffer*,
	// BitmapPixelFormat, INT32 width, INT32 height, ISoftwareBitmap**)
	// (windows.graphics.imaging.h): Copy 6, Convert 7, ConvertWithAlpha 8,
	// CreateCopyFromBuffer 9, CreateCopyWithAlphaFromBuffer 10,
	// CreateCopyFromSurfaceAsync 11, CreateCopyWithAlphaFromSurfaceAsync
	// 12.
	// UNVERIFIED: the order of ISoftwareBitmapStatics' methods.
	slotSoftwareBitmapStaticsCreateCopyFromBuffer int = 9

	// slotOcrEngineRecognizeAsync is IOcrEngine's
	// RecognizeAsync(ISoftwareBitmap*, IAsyncOperation<OcrResult*>**)
	// (windows.media.ocr.h): RecognizeAsync 6, get_RecognizerLanguage 7.
	// UNVERIFIED: the order of IOcrEngine's methods.
	slotOcrEngineRecognizeAsync int = 6

	// slotAsyncInfoStatus, slotAsyncInfoErrorCode and slotAsyncInfoCancel
	// are IAsyncInfo's (asyncinfo.h): get_Id 6, get_Status 7,
	// get_ErrorCode 8, Cancel 9, Close 10.
	slotAsyncInfoStatus    int = 7
	slotAsyncInfoErrorCode int = 8
	slotAsyncInfoCancel    int = 9

	// slotAsyncOperationGetResults is IAsyncOperation<T>'s GetResults
	// (windows.foundation.h): put_Completed 6, get_Completed 7,
	// GetResults 8.
	slotAsyncOperationGetResults int = 8

	// slotVectorViewGetAt and slotVectorViewSize are IVectorView<T>'s
	// (windows.foundation.collections.h): GetAt 6, get_Size 7, IndexOf 8,
	// GetMany 9.
	slotVectorViewGetAt int = 6
	slotVectorViewSize  int = 7

	// slotOcrResultLines is IOcrResult's get_Lines (windows.media.ocr.h):
	// get_Lines 6, get_TextAngle 7, get_Text 8.
	// UNVERIFIED: the order of IOcrResult's methods.
	slotOcrResultLines int = 6
	// slotOcrLineWords is IOcrLine's get_Words (windows.media.ocr.h):
	// get_Words 6, get_Text 7.
	// UNVERIFIED: the order of IOcrLine's methods.
	slotOcrLineWords int = 6
	// slotOcrWordBoundingRect and slotOcrWordText are IOcrWord's
	// (windows.media.ocr.h): get_BoundingRect 6, get_Text 7.
	// UNVERIFIED: the order of IOcrWord's methods.
	slotOcrWordBoundingRect int = 6
	slotOcrWordText         int = 7
)

// AsyncStatus (asyncinfo.h): what IAsyncInfo's get_Status answers.
const (
	asyncStarted   uint32 = 0
	asyncCompleted uint32 = 1
	asyncCanceled  uint32 = 2
	asyncError     uint32 = 3
)

// bitmapPixelFormatBgra8 is BitmapPixelFormat_Bgra8
// (windows.graphics.imaging.h): four bytes a pixel, B, G, R, A.
// CreateCopyFromBuffer without an alpha mode makes the bitmap
// BitmapAlphaMode_Premultiplied; every alpha the adapter writes is 255, so
// premultiplied and straight are the same pixels and the overload with an
// alpha mode is not needed.
const bitmapPixelFormatBgra8 uintptr = 87

// iface is one interface the adapter asks for by IID, for the tests.
type iface struct {
	name string
	iid  string
}

// interfaces is every IID in this file, with the interface's name.
func interfaces() []iface {
	return []iface{
		{"IAsyncInfo", iidAsyncInfo},
		{"IBufferByteAccess", iidBufferByteAccess},
		{"IOcrEngineStatics", iidOcrEngineStatics},
		{"ILanguageFactory", iidLanguageFactory},
		{"IBufferFactory", iidBufferFactory},
		{"ISoftwareBitmapStatics", iidSoftwareBitmapStatics},
		{"IOcrResult", iidOcrResult},
		{"IOcrLine", iidOcrLine},
		{"IOcrWord", iidOcrWord},
		{"IAsyncOperation`1", piidAsyncOperation},
		{"IVectorView`1", piidVectorView},
		{"IAsyncOperation<OcrResult>", iidAsyncOperationOcrResult},
		{"IVectorView<OcrLine>", iidVectorViewOcrLine},
		{"IVectorView<OcrWord>", iidVectorViewOcrWord},
	}
}
