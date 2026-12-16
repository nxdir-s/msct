package winocr

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The Op of each step's *valobj.ErrPlatform.
const (
	opEngine     string = "making the text recognizer"
	opLanguage   string = "making the recognizer's language"
	opBuffer     string = "making a buffer for a picture"
	opBytes      string = "reaching a buffer's bytes"
	opLength     string = "setting a buffer's length"
	opBitmap     string = "making a bitmap of a picture"
	opRecognize  string = "starting a text recognition"
	opStatus     string = "asking a text recognition's status"
	opErrorCode  string = "asking why a text recognition failed"
	opCancel     string = "cancelling a text recognition"
	opResults    string = "taking a text recognition's result"
	opLines      string = "reading the lines found"
	opWords      string = "reading the words of a line"
	opSize       string = "counting what was found"
	opItem       string = "taking one of what was found"
	opWordBounds string = "reading a word's place"
	opWordText   string = "reading a word's text"

	// detailNoObject is the Detail of a call that succeeded without the
	// object it was to answer.
	detailNoObject string = "the call answered no object"
	// detailCanceled is the Detail of a recognition the system ended as
	// cancelled, which the adapter did not ask for.
	detailCanceled string = "the recognition was cancelled"
	// detailNoCode is the Detail of a recognition that failed and gave a
	// success code for why.
	detailNoCode string = "the recognition failed without an error code"

	// maxItems is the most lines, or words of a line, a result may have.
	// A picture holds one line of a few words; a count past this is not
	// believed, so that a slot that answers something else than a vector
	// does not run the loop for ever.
	maxItems uint32 = 1024
)

// session is what the adapter keeps between calls, each released by end:
// the apartment's cookie, the two factories each picture needs, and the
// recognizer.
type session struct {
	cookie        uintptr
	bufferFactory uintptr
	bitmapStatics uintptr
	engine        uintptr
}

// open is the session, made the first time. When part of it cannot be
// made, what was made is let go, and the next call starts again.
func (a *Adapter) open() (*session, error) {
	if a.live != nil {
		return a.live, nil
	}

	cookie, err := a.sys.enterMTA()
	if err != nil {
		return nil, err
	}

	s := &session{cookie: cookie}

	if err := a.start(s); err != nil {
		if endErr := a.end(s); endErr != nil {
			a.logger.Warn("letting go of a text recognizer that did not start failed", slog.String("err", endErr.Error()))
		}

		return nil, err
	}

	a.live = s

	return s, nil
}

// start makes the session's factories and recognizer.
func (a *Adapter) start(s *session) error {
	var err error

	s.bufferFactory, err = a.sys.factory(classBuffer, iidBufferFactory)
	if err != nil {
		return err
	}

	s.bitmapStatics, err = a.sys.factory(classSoftwareBitmap, iidSoftwareBitmapStatics)
	if err != nil {
		return err
	}

	s.engine, err = a.newEngine()
	if err != nil {
		return err
	}

	return nil
}

// end releases what the session holds and leaves the apartment.
func (a *Adapter) end(s *session) error {
	a.release(s.engine)
	a.release(s.bitmapStatics)
	a.release(s.bufferFactory)

	return a.sys.leaveMTA(s.cookie)
}

// newEngine is the recognizer: for the adapter's language when Windows has
// it, else for the first of the user's profile languages it has, else
// *ErrNoLanguage.
func (a *Adapter) newEngine() (uintptr, error) {
	statics, err := a.sys.factory(classOcrEngine, iidOcrEngineStatics)
	if err != nil {
		return 0, err
	}

	defer a.release(statics)

	if len(a.language) != 0 {
		engine, err := a.engineFor(statics)
		if err != nil {
			return 0, err
		}

		if engine != 0 {
			return engine, nil
		}

		a.logger.Debug("no OCR language for the language asked for: trying the user's", slog.String("language", a.language))
	}

	engine, err := a.sys.get(opEngine, statics, slotOcrEngineStaticsTryCreateFromUserProfileLanguages)
	if err != nil {
		return 0, err
	}

	if engine == 0 {
		return 0, &ErrNoLanguage{Language: a.language}
	}

	return engine, nil
}

// engineFor is the recognizer for the adapter's language, 0 when Windows
// has no OCR language for it.
func (a *Adapter) engineFor(statics uintptr) (uintptr, error) {
	factory, err := a.sys.factory(classLanguage, iidLanguageFactory)
	if err != nil {
		return 0, err
	}

	defer a.release(factory)

	tag, err := a.sys.newString(a.language)
	if err != nil {
		return 0, err
	}

	language, err := a.object(opLanguage, factory, slotLanguageFactoryCreateLanguage, tag)

	err = a.cleanup(err, a.sys.deleteString(tag))
	if err != nil {
		a.release(language)

		return 0, err
	}

	defer a.release(language)

	return a.sys.get(opEngine, statics, slotOcrEngineStaticsTryCreateFromLanguage, language)
}

// read is the line of text in one picture.
func (a *Adapter) read(ctx context.Context, s *session, img *valobj.Gray, timeout time.Duration) (string, error) {
	bitmap, err := a.bitmap(s, bgraOf(img, a.padding))
	if err != nil {
		return "", err
	}

	defer a.release(bitmap)

	result, err := a.recognize(ctx, s.engine, bitmap, timeout)
	if err != nil {
		return "", err
	}

	defer a.release(result)

	words, err := a.words(result)
	if err != nil {
		return "", err
	}

	return lineOf(words), nil
}

// bitmap is a SoftwareBitmap of p: a Buffer of p's size, p's bytes copied
// into it through IBufferByteAccess, and a Bgra8 bitmap copied from it.
func (a *Adapter) bitmap(s *session, p pixels) (uintptr, error) {
	size := uintptr(len(p.pix))

	buffer, err := a.object(opBuffer, s.bufferFactory, slotBufferFactoryCreate, size)
	if err != nil {
		return 0, err
	}

	defer a.release(buffer)

	if err := a.fill(buffer, p.pix); err != nil {
		return 0, err
	}

	if err := a.sys.call(opLength, buffer, slotBufferPutLength, size); err != nil {
		return 0, err
	}

	return a.object(opBitmap, s.bitmapStatics, slotSoftwareBitmapStaticsCreateCopyFromBuffer,
		buffer, bitmapPixelFormatBgra8, uintptr(p.width), uintptr(p.height))
}

// fill copies pix into buffer's bytes.
func (a *Adapter) fill(buffer uintptr, pix []uint8) error {
	access, err := a.sys.query(buffer, iidBufferByteAccess)
	if err != nil {
		return err
	}

	defer a.release(access)

	at, err := a.sys.get(opBytes, access, slotBufferByteAccessBuffer)
	if err != nil {
		return err
	}

	if at == 0 {
		return &valobj.ErrPlatform{Op: opBytes, Detail: detailNoObject}
	}

	a.sys.write(at, pix)

	return nil
}

// recognize reads bitmap with engine, waits for the answer and answers the
// OcrResult. The operation RecognizeAsync answers is asked for as
// IAsyncInfo, whose status is polled, and as IAsyncOperation<OcrResult>,
// which proves the slot gave what it was believed to; when it is not one, a
// recognition that did start is cancelled.
func (a *Adapter) recognize(ctx context.Context, engine, bitmap uintptr, timeout time.Duration) (uintptr, error) {
	answer, err := a.object(opRecognize, engine, slotOcrEngineRecognizeAsync, bitmap)
	if err != nil {
		return 0, err
	}

	defer a.release(answer)

	info, err := a.sys.query(answer, iidAsyncInfo)
	if err != nil {
		return 0, err
	}

	defer a.release(info)

	operation, err := a.sys.query(answer, iidAsyncOperationOcrResult)
	if err != nil {
		a.cancel(info)

		return 0, err
	}

	defer a.release(operation)

	status, err := a.await(ctx, info, timeout)
	if err != nil {
		return 0, err
	}

	switch status {
	case asyncCompleted:
		return a.object(opResults, operation, slotAsyncOperationGetResults)
	case asyncError:
		code, err := a.sys.get(opErrorCode, info, slotAsyncInfoErrorCode)
		if err != nil {
			return 0, err
		}

		if err := callErr(opRead, code); err != nil {
			return 0, err
		}

		return 0, &valobj.ErrPlatform{Op: opRead, Detail: detailNoCode}
	case asyncCanceled:
		return 0, &valobj.ErrPlatform{Op: opRead, Detail: detailCanceled}
	default:
		return 0, &valobj.ErrPlatform{Op: opStatus, Detail: "an unknown status " + strconv.FormatUint(uint64(status), 10)}
	}
}

// await polls info's status every a.every until the recognition is no
// longer running, and answers its status. When timeout passes first, or
// the context ends, the recognition is cancelled: the answer is then
// *valobj.ErrTimeout, or the context's error when it was cancelled.
func (a *Adapter) await(ctx context.Context, info uintptr, timeout time.Duration) (uint32, error) {
	end := a.now().Add(timeout)

	for {
		v, err := a.sys.get(opStatus, info, slotAsyncInfoStatus)
		if err != nil {
			return 0, err
		}

		if status := uint32(v); status != asyncStarted {
			return status, nil
		}

		if ctx.Err() != nil {
			a.cancel(info)

			return 0, stopped(ctx, timeout)
		}

		if !a.now().Before(end) {
			a.cancel(info)

			return 0, &valobj.ErrTimeout{Op: opRead, After: timeout}
		}

		a.sleep(a.every)
	}
}

// cancel asks a recognition the adapter no longer waits for to stop. Its
// answer is not waited for; a refusal is logged.
func (a *Adapter) cancel(info uintptr) {
	if err := a.sys.call(opCancel, info, slotAsyncInfoCancel); err != nil {
		a.logger.Warn("a text recognition could not be cancelled", slog.String("err", err.Error()))
	}
}

// stopped is the error of a wait the context ended: *valobj.ErrTimeout at
// its deadline, its own error when it was cancelled.
func stopped(ctx context.Context, timeout time.Duration) error {
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		return &valobj.ErrTimeout{Op: opRead, After: timeout}
	}

	return err
}

// words is every word of every line of an OcrResult, with its left edge.
func (a *Adapter) words(result uintptr) ([]word, error) {
	var words []word

	lines, err := a.view(opLines, result, slotOcrResultLines, iidVectorViewOcrLine)
	if err != nil {
		return nil, err
	}

	defer a.release(lines)

	err = a.each(lines, func(line uintptr) error {
		return a.wordsOf(line, &words)
	})
	if err != nil {
		return nil, err
	}

	return words, nil
}

// wordsOf adds the words of one OcrLine to words.
func (a *Adapter) wordsOf(line uintptr, words *[]word) error {
	view, err := a.view(opWords, line, slotOcrLineWords, iidVectorViewOcrWord)
	if err != nil {
		return err
	}

	defer a.release(view)

	return a.each(view, func(w uintptr) error {
		box, err := a.sys.rect(opWordBounds, w, slotOcrWordBoundingRect)
		if err != nil {
			return err
		}

		h, err := a.sys.get(opWordText, w, slotOcrWordText)
		if err != nil {
			return err
		}

		text := a.sys.stringOf(h)

		if h != 0 {
			if err := a.sys.deleteString(h); err != nil {
				return err
			}
		}

		*words = append(*words, word{left: box.X, text: text})

		return nil
	})
}

// view is the IVectorView a getter of obj answers, asked for as iid, which
// proves the slot gave a vector of what it was believed to.
func (a *Adapter) view(op string, obj uintptr, slot int, iid string) (uintptr, error) {
	answer, err := a.object(op, obj, slot)
	if err != nil {
		return 0, err
	}

	defer a.release(answer)

	return a.sys.query(answer, iid)
}

// each calls do with every item of an IVectorView, in order, and releases
// each item after it.
func (a *Adapter) each(view uintptr, do func(item uintptr) error) error {
	v, err := a.sys.get(opSize, view, slotVectorViewSize)
	if err != nil {
		return err
	}

	n := uint32(v)
	if n > maxItems {
		return &valobj.ErrPlatform{Op: opSize, Detail: strconv.FormatUint(uint64(n), 10) + " items, more than can be believed"}
	}

	for i := range n {
		item, err := a.object(opItem, view, slotVectorViewGetAt, uintptr(i))
		if err != nil {
			return err
		}

		err = do(item)

		a.release(item)

		if err != nil {
			return err
		}
	}

	return nil
}

// object calls a method of obj that answers an object, and fails when it
// answers none.
func (a *Adapter) object(op string, obj uintptr, slot int, args ...uintptr) (uintptr, error) {
	answer, err := a.sys.get(op, obj, slot, args...)
	if err != nil {
		return 0, err
	}

	if answer == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: detailNoObject}
	}

	return answer, nil
}

// release releases obj, when there is one.
func (a *Adapter) release(obj uintptr) {
	if obj != 0 {
		a.sys.release(obj)
	}
}
