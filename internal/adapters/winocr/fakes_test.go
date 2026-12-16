package winocr

import (
	"io"
	"log/slog"
	"sort"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// The kinds of the fake's objects: each is one interface of one object.
const (
	kindOcrStatics      = "IOcrEngineStatics"
	kindLanguageFactory = "ILanguageFactory"
	kindLanguage        = "ILanguage"
	kindEngine          = "IOcrEngine"
	kindBufferFactory   = "IBufferFactory"
	kindBuffer          = "IBuffer"
	kindByteAccess      = "IBufferByteAccess"
	kindBitmapStatics   = "ISoftwareBitmapStatics"
	kindBitmap          = "ISoftwareBitmap"
	kindAnswer          = "IAsyncOperation (as answered)"
	kindOperation       = "IAsyncOperation<OcrResult>"
	kindAsyncInfo       = "IAsyncInfo"
	kindResult          = "IOcrResult"
	kindLinesAnswer     = "IVectorView<OcrLine> (as answered)"
	kindLines           = "IVectorView<OcrLine>"
	kindLine            = "IOcrLine"
	kindWordsAnswer     = "IVectorView<OcrWord> (as answered)"
	kindWords           = "IVectorView<OcrWord>"
	kindWord            = "IOcrWord"
)

// fakeWord is one word the fake recognizer finds.
type fakeWord struct {
	left float32
	text string
}

// fakeState is what the interfaces of one fake object share.
type fakeState struct {
	// A buffer: its capacity, its length and its bytes.
	capacity int
	length   int
	bytes    []byte

	// A bitmap: its size, format and pixels.
	format uintptr
	width  int
	height int
	pix    []byte

	// A language: its tag.
	tag string

	// An operation: what it found, the statuses it answers in turn (the
	// last one for ever), and whether it was cancelled.
	found     [][]fakeWord
	statuses  []uint32
	polls     int
	cancelled bool

	// A vector of lines or of words, and a line or a word.
	lines [][]fakeWord
	words []fakeWord
	word  fakeWord
}

// fakeObject is one reference-counted interface pointer.
type fakeObject struct {
	kind  string
	refs  int
	state *fakeState
}

// fakeSystem is the Windows Runtime in memory. Every object it answers
// starts with one reference, which the adapter must release exactly once;
// leaks lists what is left, and misuse what was done wrong (a release too
// many, a call on a released object or a string that is not live).
type fakeSystem struct {
	objects map[uintptr]*fakeObject
	strings map[uintptr]string
	// memory maps the address IBufferByteAccess answers to its buffer.
	memory map[uintptr]*fakeState
	next   uintptr
	mta    int
	cookie uintptr

	// installed are the languages the recognizer has; profile is true
	// when one of the user's profile languages is installed.
	installed map[string]bool
	profile   bool

	// read is what the recognizer finds in a bitmap; statuses the
	// statuses each recognition answers, Completed when empty.
	read     func(width, height int, pix []byte) [][]fakeWord
	statuses []uint32
	// errorCode is IAsyncInfo's get_ErrorCode.
	errorCode uintptr
	// size, when not 0, is what every get_Size answers.
	size uint32

	// fail makes a step answer an HRESULT, and null makes it answer no
	// object, by the step's name (see step).
	fail map[string]uintptr
	null map[string]bool

	// calls counts the steps, by name.
	calls  map[string]int
	misuse []string
	// bitmaps are the bitmaps made, in order.
	bitmaps []*fakeState
	// operations are the recognitions started, in order.
	operations []*fakeState
}

func newFakeSystem() *fakeSystem {
	return &fakeSystem{
		objects:   map[uintptr]*fakeObject{},
		strings:   map[uintptr]string{},
		memory:    map[uintptr]*fakeState{},
		next:      0x1000,
		installed: map[string]bool{"en-US": true},
		profile:   true,
		read: func(int, int, []byte) [][]fakeWord {
			return [][]fakeWord{{{left: 10, text: "Bandit"}}}
		},
		fail:  map[string]uintptr{},
		null:  map[string]bool{},
		calls: map[string]int{},
	}
}

// step names a step for fail, null and calls.
const (
	stepEnterMTA                      = "CoIncrementMTAUsage"
	stepLeaveMTA                      = "CoDecrementMTAUsage"
	stepNewString                     = "WindowsCreateString"
	stepDeleteString                  = "WindowsDeleteString"
	stepCreateBuffer                  = "IBufferFactory.Create"
	stepPutLength                     = "IBuffer.put_Length"
	stepBufferBytes                   = "IBufferByteAccess.Buffer"
	stepCreateBitmap                  = "ISoftwareBitmapStatics.CreateCopyFromBuffer"
	stepCreateLanguage                = "ILanguageFactory.CreateLanguage"
	stepTryCreateFromLanguage         = "IOcrEngineStatics.TryCreateFromLanguage"
	stepTryCreateFromProfile          = "IOcrEngineStatics.TryCreateFromUserProfileLanguages"
	stepRecognize                     = "IOcrEngine.RecognizeAsync"
	stepStatus                        = "IAsyncInfo.get_Status"
	stepErrorCode                     = "IAsyncInfo.get_ErrorCode"
	stepCancel                        = "IAsyncInfo.Cancel"
	stepGetResults                    = "IAsyncOperation.GetResults"
	stepLines                         = "IOcrResult.get_Lines"
	stepLinesSize                     = "IVectorView<OcrLine>.get_Size"
	stepLinesGetAt                    = "IVectorView<OcrLine>.GetAt"
	stepWords                         = "IOcrLine.get_Words"
	stepWordsSize                     = "IVectorView<OcrWord>.get_Size"
	stepWordsGetAt                    = "IVectorView<OcrWord>.GetAt"
	stepWordBounds                    = "IOcrWord.get_BoundingRect"
	stepWordText                      = "IOcrWord.get_Text"
	stepFactoryOcr                    = "factory " + classOcrEngine
	stepFactoryLanguage               = "factory " + classLanguage
	stepFactoryBuffer                 = "factory " + classBuffer
	stepFactoryBitmap                 = "factory " + classSoftwareBitmap
	stepQueryByteAccess               = "QueryInterface IBufferByteAccess"
	stepQueryAsyncInfo                = "QueryInterface IAsyncInfo"
	stepQueryOperation                = "QueryInterface IAsyncOperation<OcrResult>"
	stepQueryLines                    = "QueryInterface IVectorView<OcrLine>"
	stepQueryWords                    = "QueryInterface IVectorView<OcrWord>"
	hrFailForTests            uintptr = 0x80004005
)

// steps is every step that can fail.
func steps() []string {
	return []string{
		stepEnterMTA, stepNewString, stepDeleteString, stepCreateBuffer, stepPutLength, stepBufferBytes,
		stepCreateBitmap, stepCreateLanguage, stepTryCreateFromLanguage, stepTryCreateFromProfile,
		stepRecognize, stepStatus, stepGetResults, stepLines, stepLinesSize, stepLinesGetAt, stepWords,
		stepWordsSize, stepWordsGetAt, stepWordBounds, stepWordText, stepFactoryOcr, stepFactoryLanguage,
		stepFactoryBuffer, stepFactoryBitmap, stepQueryByteAccess, stepQueryAsyncInfo, stepQueryOperation,
		stepQueryLines, stepQueryWords,
	}
}

// objectSteps is every step that answers an object, which may answer none.
func objectSteps() []string {
	return []string{
		stepCreateBuffer, stepBufferBytes, stepCreateBitmap, stepCreateLanguage, stepRecognize,
		stepGetResults, stepLines, stepLinesGetAt, stepWords, stepWordsGetAt,
	}
}

// make is a new object of kind over state, with one reference.
func (f *fakeSystem) make(kind string, state *fakeState) uintptr {
	f.next += 0x10
	f.objects[f.next] = &fakeObject{kind: kind, refs: 1, state: state}

	return f.next
}

// live is obj when it is a live object; else the misuse is noted.
func (f *fakeSystem) live(obj uintptr, what string) (*fakeObject, bool) {
	o, ok := f.objects[obj]
	if !ok || o.refs <= 0 {
		f.misuse = append(f.misuse, what+" on an object that is not live: "+strconv.FormatUint(uint64(obj), 16))

		return nil, false
	}

	return o, true
}

// enter counts a step and answers the failure set for it, if any.
func (f *fakeSystem) enter(step, op string) error {
	f.calls[step]++

	if hr, ok := f.fail[step]; ok {
		return callErr(op, hr)
	}

	return nil
}

// leaks is every object with a reference left, every string not deleted,
// and the apartment not left.
func (f *fakeSystem) leaks() []string {
	var out []string

	for h, o := range f.objects {
		if o.refs != 0 {
			out = append(out, o.kind+" "+strconv.FormatUint(uint64(h), 16)+" has "+strconv.Itoa(o.refs)+" references")
		}
	}

	for h, s := range f.strings {
		out = append(out, "string "+strconv.FormatUint(uint64(h), 16)+" "+strconv.Quote(s)+" not deleted")
	}

	if f.mta != 0 {
		out = append(out, "the apartment is held "+strconv.Itoa(f.mta)+" times")
	}

	sort.Strings(out)

	return out
}

// alive is the kinds of the objects with references left, sorted.
func (f *fakeSystem) alive() []string {
	var out []string

	for _, o := range f.objects {
		if o.refs > 0 {
			out = append(out, o.kind)
		}
	}

	sort.Strings(out)

	return out
}

func (f *fakeSystem) enterMTA() (uintptr, error) {
	if err := f.enter(stepEnterMTA, "keeping the multithreaded apartment"); err != nil {
		return 0, err
	}

	f.mta++
	f.cookie += 0x77

	return f.cookie, nil
}

func (f *fakeSystem) leaveMTA(cookie uintptr) error {
	if cookie == 0 || cookie > f.cookie {
		f.misuse = append(f.misuse, "a cookie the apartment never gave")
	}

	if err := f.enter(stepLeaveMTA, "leaving the multithreaded apartment"); err != nil {
		return err
	}

	f.mta--

	return nil
}

func (f *fakeSystem) factory(class, iid string) (uintptr, error) {
	if err := f.enter("factory "+class, "activating "+class); err != nil {
		return 0, err
	}

	if f.mta <= 0 {
		f.misuse = append(f.misuse, "a factory asked for outside the apartment")
	}

	want := map[string]string{
		classOcrEngine:      iidOcrEngineStatics,
		classLanguage:       iidLanguageFactory,
		classBuffer:         iidBufferFactory,
		classSoftwareBitmap: iidSoftwareBitmapStatics,
	}

	kinds := map[string]string{
		classOcrEngine:      kindOcrStatics,
		classLanguage:       kindLanguageFactory,
		classBuffer:         kindBufferFactory,
		classSoftwareBitmap: kindBitmapStatics,
	}

	if want[class] != iid {
		return 0, callErr("activating "+class, uintptr(hrNoInterface))
	}

	return f.make(kinds[class], &fakeState{}), nil
}

func (f *fakeSystem) query(obj uintptr, iid string) (uintptr, error) {
	o, ok := f.live(obj, "QueryInterface")
	if !ok {
		return 0, callErr("asking for interface "+iid, uintptr(hrPointer))
	}

	type pair struct{ kind, iid string }

	answers := map[pair]string{
		{kindBuffer, iidBufferByteAccess}:           kindByteAccess,
		{kindAnswer, iidAsyncInfo}:                  kindAsyncInfo,
		{kindAnswer, iidAsyncOperationOcrResult}:    kindOperation,
		{kindLinesAnswer, iidVectorViewOcrLine}:     kindLines,
		{kindWordsAnswer, iidVectorViewOcrWord}:     kindWords,
		{kindOperation, iidAsyncInfo}:               kindAsyncInfo,
		{kindAsyncInfo, iidAsyncOperationOcrResult}: kindOperation,
		{kindLines, iidVectorViewOcrLine}:           kindLines,
		{kindWords, iidVectorViewOcrWord}:           kindWords,
		{kindOperation, iidAsyncOperationOcrResult}: kindOperation,
		{kindByteAccess, iidBufferByteAccess}:       kindByteAccess,
		{kindAsyncInfo, iidAsyncInfo}:               kindAsyncInfo,
	}

	names := map[string]string{
		iidBufferByteAccess:        "IBufferByteAccess",
		iidAsyncInfo:               "IAsyncInfo",
		iidAsyncOperationOcrResult: "IAsyncOperation<OcrResult>",
		iidVectorViewOcrLine:       "IVectorView<OcrLine>",
		iidVectorViewOcrWord:       "IVectorView<OcrWord>",
	}

	op := "asking for interface " + iid
	if err := f.enter("QueryInterface "+names[iid], op); err != nil {
		return 0, err
	}

	kind, ok := answers[pair{o.kind, iid}]
	if !ok {
		return 0, callErr(op, uintptr(hrNoInterface))
	}

	return f.make(kind, o.state), nil
}

func (f *fakeSystem) release(obj uintptr) {
	o, ok := f.live(obj, "Release")
	if !ok {
		return
	}

	o.refs--
}

func (f *fakeSystem) call(op string, obj uintptr, slot int, args ...uintptr) error {
	o, ok := f.live(obj, op)
	if !ok {
		return callErr(op, uintptr(hrPointer))
	}

	switch {
	case o.kind == kindBuffer && slot == slotBufferPutLength && len(args) == 1:
		if err := f.enter(stepPutLength, op); err != nil {
			return err
		}

		if int(args[0]) > o.state.capacity {
			return callErr(op, uintptr(hrInvalidArgument))
		}

		o.state.length = int(args[0])

		return nil
	case o.kind == kindAsyncInfo && slot == slotAsyncInfoCancel && len(args) == 0:
		if err := f.enter(stepCancel, op); err != nil {
			return err
		}

		o.state.cancelled = true

		return nil
	}

	f.misuse = append(f.misuse, "no method "+strconv.Itoa(slot)+" with "+strconv.Itoa(len(args))+" arguments to call on "+o.kind)

	return callErr(op, uintptr(hrNotImplemented))
}

// answer is what get answers for a step: the object made, or none when the
// step is set to answer none.
func (f *fakeSystem) answer(step, kind string, state *fakeState) uintptr {
	if f.null[step] {
		return 0
	}

	return f.make(kind, state)
}

func (f *fakeSystem) get(op string, obj uintptr, slot int, args ...uintptr) (uintptr, error) {
	o, ok := f.live(obj, op)
	if !ok {
		return 0, callErr(op, uintptr(hrPointer))
	}

	s := o.state

	switch {
	case o.kind == kindBufferFactory && slot == slotBufferFactoryCreate && len(args) == 1:
		if err := f.enter(stepCreateBuffer, op); err != nil {
			return 0, err
		}

		return f.answer(stepCreateBuffer, kindBuffer, &fakeState{capacity: int(args[0])}), nil
	case o.kind == kindByteAccess && slot == slotBufferByteAccessBuffer && len(args) == 0:
		if err := f.enter(stepBufferBytes, op); err != nil {
			return 0, err
		}

		if f.null[stepBufferBytes] {
			return 0, nil
		}

		f.next += 0x10
		f.memory[0x7000_0000+f.next] = s

		return 0x7000_0000 + f.next, nil
	case o.kind == kindBitmapStatics && slot == slotSoftwareBitmapStaticsCreateCopyFromBuffer && len(args) == 4:
		if err := f.enter(stepCreateBitmap, op); err != nil {
			return 0, err
		}

		buffer, ok := f.live(args[0], "CreateCopyFromBuffer's buffer")
		if !ok || buffer.kind != kindBuffer {
			return 0, callErr(op, uintptr(hrInvalidArgument))
		}

		width, height := int(args[2]), int(args[3])
		if buffer.state.length < width*height*4 || len(buffer.state.bytes) < width*height*4 {
			return 0, callErr(op, uintptr(hrInvalidArgument))
		}

		bitmap := &fakeState{format: args[1], width: width, height: height, pix: append([]byte(nil), buffer.state.bytes[:width*height*4]...)}
		f.bitmaps = append(f.bitmaps, bitmap)

		return f.answer(stepCreateBitmap, kindBitmap, bitmap), nil
	case o.kind == kindLanguageFactory && slot == slotLanguageFactoryCreateLanguage && len(args) == 1:
		if err := f.enter(stepCreateLanguage, op); err != nil {
			return 0, err
		}

		tag, ok := f.strings[args[0]]
		if !ok {
			f.misuse = append(f.misuse, "CreateLanguage with a string that is not live")
		}

		return f.answer(stepCreateLanguage, kindLanguage, &fakeState{tag: tag}), nil
	case o.kind == kindOcrStatics && slot == slotOcrEngineStaticsTryCreateFromLanguage && len(args) == 1:
		if err := f.enter(stepTryCreateFromLanguage, op); err != nil {
			return 0, err
		}

		language, ok := f.live(args[0], "TryCreateFromLanguage's language")
		if !ok || language.kind != kindLanguage {
			return 0, callErr(op, uintptr(hrInvalidArgument))
		}

		if !f.installed[language.state.tag] {
			return 0, nil
		}

		return f.make(kindEngine, &fakeState{}), nil
	case o.kind == kindOcrStatics && slot == slotOcrEngineStaticsTryCreateFromUserProfileLanguages && len(args) == 0:
		if err := f.enter(stepTryCreateFromProfile, op); err != nil {
			return 0, err
		}

		if !f.profile {
			return 0, nil
		}

		return f.make(kindEngine, &fakeState{}), nil
	case o.kind == kindEngine && slot == slotOcrEngineRecognizeAsync && len(args) == 1:
		if err := f.enter(stepRecognize, op); err != nil {
			return 0, err
		}

		bitmap, ok := f.live(args[0], "RecognizeAsync's bitmap")
		if !ok || bitmap.kind != kindBitmap {
			return 0, callErr(op, uintptr(hrInvalidArgument))
		}

		b := bitmap.state
		operation := &fakeState{found: f.read(b.width, b.height, b.pix), statuses: f.statuses}
		f.operations = append(f.operations, operation)

		return f.answer(stepRecognize, kindAnswer, operation), nil
	case o.kind == kindAsyncInfo && slot == slotAsyncInfoStatus && len(args) == 0:
		if err := f.enter(stepStatus, op); err != nil {
			return 0, err
		}

		return uintptr(s.status()), nil
	case o.kind == kindAsyncInfo && slot == slotAsyncInfoErrorCode && len(args) == 0:
		if err := f.enter(stepErrorCode, op); err != nil {
			return 0, err
		}

		return f.errorCode, nil
	case o.kind == kindOperation && slot == slotAsyncOperationGetResults && len(args) == 0:
		if err := f.enter(stepGetResults, op); err != nil {
			return 0, err
		}

		if s.current() != asyncCompleted {
			return 0, callErr(op, uintptr(hrIllegalMethodCall))
		}

		return f.answer(stepGetResults, kindResult, &fakeState{lines: s.found}), nil
	case o.kind == kindResult && slot == slotOcrResultLines && len(args) == 0:
		if err := f.enter(stepLines, op); err != nil {
			return 0, err
		}

		return f.answer(stepLines, kindLinesAnswer, &fakeState{lines: s.lines}), nil
	case o.kind == kindLines && slot == slotVectorViewSize && len(args) == 0:
		if err := f.enter(stepLinesSize, op); err != nil {
			return 0, err
		}

		return f.sizeOf(len(s.lines)), nil
	case o.kind == kindLines && slot == slotVectorViewGetAt && len(args) == 1:
		if err := f.enter(stepLinesGetAt, op); err != nil {
			return 0, err
		}

		if int(args[0]) >= len(s.lines) {
			return 0, callErr(op, uintptr(hrBounds))
		}

		return f.answer(stepLinesGetAt, kindLine, &fakeState{words: s.lines[args[0]]}), nil
	case o.kind == kindLine && slot == slotOcrLineWords && len(args) == 0:
		if err := f.enter(stepWords, op); err != nil {
			return 0, err
		}

		return f.answer(stepWords, kindWordsAnswer, &fakeState{words: s.words}), nil
	case o.kind == kindWords && slot == slotVectorViewSize && len(args) == 0:
		if err := f.enter(stepWordsSize, op); err != nil {
			return 0, err
		}

		return f.sizeOf(len(s.words)), nil
	case o.kind == kindWords && slot == slotVectorViewGetAt && len(args) == 1:
		if err := f.enter(stepWordsGetAt, op); err != nil {
			return 0, err
		}

		if int(args[0]) >= len(s.words) {
			return 0, callErr(op, uintptr(hrBounds))
		}

		return f.answer(stepWordsGetAt, kindWord, &fakeState{word: s.words[args[0]]}), nil
	case o.kind == kindWord && slot == slotOcrWordText && len(args) == 0:
		if err := f.enter(stepWordText, op); err != nil {
			return 0, err
		}

		if len(s.word.text) == 0 {
			return 0, nil
		}

		f.next += 0x10
		f.strings[f.next] = s.word.text

		return f.next, nil
	}

	f.misuse = append(f.misuse, "no method "+strconv.Itoa(slot)+" with "+strconv.Itoa(len(args))+" arguments to get on "+o.kind)

	return 0, callErr(op, uintptr(hrNotImplemented))
}

// sizeOf is a vector's get_Size: its length, or the size set.
func (f *fakeSystem) sizeOf(n int) uintptr {
	if f.size != 0 {
		return uintptr(f.size)
	}

	return uintptr(n)
}

func (f *fakeSystem) rect(op string, obj uintptr, slot int) (bounds, error) {
	o, ok := f.live(obj, op)
	if !ok {
		return bounds{}, callErr(op, uintptr(hrPointer))
	}

	if o.kind != kindWord || slot != slotOcrWordBoundingRect {
		f.misuse = append(f.misuse, "no rect "+strconv.Itoa(slot)+" on "+o.kind)

		return bounds{}, callErr(op, uintptr(hrNotImplemented))
	}

	if err := f.enter(stepWordBounds, op); err != nil {
		return bounds{}, err
	}

	return bounds{X: o.state.word.left, Y: 4, Width: 30, Height: 20}, nil
}

func (f *fakeSystem) newString(s string) (uintptr, error) {
	if err := f.enter(stepNewString, "making a string"); err != nil {
		return 0, err
	}

	f.next += 0x10
	f.strings[f.next] = s

	return f.next, nil
}

func (f *fakeSystem) deleteString(h uintptr) error {
	if _, ok := f.strings[h]; !ok {
		f.misuse = append(f.misuse, "a string deleted that is not live")
	}

	delete(f.strings, h)

	return f.enter(stepDeleteString, "freeing a string")
}

func (f *fakeSystem) stringOf(h uintptr) string {
	if h == 0 {
		return ""
	}

	s, ok := f.strings[h]
	if !ok {
		f.misuse = append(f.misuse, "a string read that is not live")
	}

	return s
}

func (f *fakeSystem) write(dst uintptr, src []byte) {
	s, ok := f.memory[dst]
	if !ok {
		f.misuse = append(f.misuse, "a write to memory that is no buffer's")

		return
	}

	if len(src) > s.capacity {
		f.misuse = append(f.misuse, "a write past a buffer's capacity")

		return
	}

	s.bytes = make([]byte, s.capacity)
	copy(s.bytes, src)
}

// status is an operation's next status, counting the poll.
func (s *fakeState) status() uint32 {
	s.polls++

	return s.current()
}

// current is the status the operation is in after its polls so far.
func (s *fakeState) current() uint32 {
	if s.cancelled {
		return asyncCanceled
	}

	if len(s.statuses) == 0 {
		return asyncCompleted
	}

	return s.statuses[max(min(s.polls, len(s.statuses))-1, 0)]
}

// fakeClock is a clock that moves only when slept on. onSleep, when set,
// runs at every sleep, with the number of sleeps so far.
type fakeClock struct {
	t       time.Time
	sleeps  int
	onSleep func(n int)
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time {
	return c.t
}

func (c *fakeClock) sleep(d time.Duration) {
	c.t = c.t.Add(d)
	c.sleeps++

	if c.onSleep != nil {
		c.onSleep(c.sleeps)
	}
}

// fakeAdapter is an adapter over f, its polling paced by c.
func fakeAdapter(f *fakeSystem, c *fakeClock, opts ...Option) *Adapter {
	return NewAdapter(quiet(), append([]Option{withSystem(f), withClock(c.now, c.sleep)}, opts...)...)
}

// grey is a picture of one grey.
func grey(width, height int, v uint8) valobj.Gray {
	g := valobj.Gray{Pix: make([]uint8, width*height), Stride: width, Width: width, Height: height}
	for i := range g.Pix {
		g.Pix[i] = v
	}

	return g
}
