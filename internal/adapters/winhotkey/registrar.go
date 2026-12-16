package winhotkey

import (
	"log/slog"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	opStart      string = "starting the hotkey thread"
	opRegister   string = "registering a hotkey"
	opUnregister string = "unregistering a hotkey"
	opPost       string = "posting to the hotkey thread"
	opRead       string = "reading the hotkey thread's messages"
	opClose      string = "ending the hotkey thread"

	// detailEnded is the Detail of a request the thread was not there to
	// answer.
	detailEnded string = "the hotkey thread has ended"
)

// queue is the system's side of the registrar: a thread's message queue
// and the hotkey calls. Each method is a system call or two and makes no
// decision. queue_windows.go is the real one; the tests use a fakeQueue.
// What a message means, which request runs when, and what is registered
// under which id, is decided in plain Go in this file.
//
// open, next, register and unregister are called on the registrar's
// thread only, the one whose queue receives WM_HOTKEY; post is called from
// any goroutine.
type queue interface {
	// open makes the calling thread's message queue (PeekMessageW with
	// PM_NOREMOVE) and answers the thread's id.
	open() uint32
	// next waits for the next message on the calling thread's queue
	// (GetMessageW). WM_QUIT is a message like any other here.
	next() (message, error)
	// register is RegisterHotKey(NULL, id, ...): the key's presses come
	// to the calling thread's queue as WM_HOTKEY. A key another hotkey has
	// is *hotkeys.ErrTaken.
	register(id uint32, key winKey) error
	// unregister is UnregisterHotKey(NULL, id).
	unregister(id uint32) error
	// post puts m on thread's queue (PostThreadMessageW).
	post(thread uint32, m message) error
}

// message is one message of the thread's queue: what it is, and its
// wParam (a WM_HOTKEY's id).
type message struct {
	kind   uint32
	wParam uintptr
}

// requestKind is what a request asks the thread to do.
type requestKind int

const (
	requestRegister requestKind = iota
	requestUnregister
)

// request is one call the thread makes for a caller. reply has room for
// the answer, so the thread never waits on a caller that stopped waiting.
type request struct {
	kind  requestKind
	id    uint32
	key   winKey
	reply chan error
}

// registrar is the hotkeys.Registrar on Windows. A hotkey registered with
// no window belongs to the thread that registered it: its presses come to
// that thread's queue as WM_HOTKEY, and only that thread can let it go. So
// one goroutine, locked to its OS thread for its whole life, owns the
// queue and makes every call; Register and Unregister hand it a request
// over a channel and wake it with wmWake.
type registrar struct {
	logger *slog.Logger
	sys    queue
	wait   time.Duration

	// thread is the id of the registrar's thread, known once it started.
	thread   uint32
	requests chan request
	presses  chan uint32

	// finished has what the thread ended with, and done is closed once it
	// has ended.
	finished chan error
	done     chan struct{}

	// ids is what is registered: owned by the thread, never read
	// elsewhere.
	ids map[uint32]bool

	once     sync.Once
	closeErr error
}

// newRegistrar starts the registrar's thread over sys and waits, at most
// wait, until its queue is made: no message is posted to a thread before
// it has one. Each request and the end are waited for at most wait too.
func newRegistrar(logger *slog.Logger, sys queue, wait time.Duration) (*registrar, error) {
	r := &registrar{
		logger:   logger,
		sys:      sys,
		wait:     wait,
		requests: make(chan request, 16),
		presses:  make(chan uint32, pressQueue),
		finished: make(chan error, 1),
		done:     make(chan struct{}),
		ids:      map[uint32]bool{},
	}

	ready := make(chan uint32, 1)

	go r.run(ready)

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case thread := <-ready:
		r.thread = thread

		return r, nil
	case <-timer.C:
		// The thread may yet start: it is then told to end at once.
		go r.abandon(ready)

		return nil, &valobj.ErrTimeout{Op: opStart, After: wait}
	}
}

// abandon ends a thread that started after newRegistrar stopped waiting for
// it.
func (r *registrar) abandon(ready <-chan uint32) {
	select {
	case thread := <-ready:
		if err := r.sys.post(thread, message{kind: wmQuit}); err != nil {
			r.logger.Warn("could not end a late hotkey thread", slog.String("err", err.Error()))
		}
	case <-r.done:
	}
}

// run is the registrar's thread. It stays locked to its OS thread, which
// therefore ends with it, queue and hotkeys included.
func (r *registrar) run(ready chan<- uint32) {
	runtime.LockOSThread()

	defer close(r.done)

	ready <- r.sys.open()

	r.finished <- r.loop()
}

// loop serves the thread's queue until WM_QUIT, or until the queue cannot
// be read, and then lets everything go.
func (r *registrar) loop() error {
	for {
		m, err := r.sys.next()
		if err != nil {
			return r.end(err)
		}

		switch m.kind {
		case wmQuit:
			return r.end(nil)
		case wmWake:
			r.serve()
		case wmHotkey:
			r.press(m.wParam)
		}
	}
}

// serve runs every request waiting on the channel, in the order they came.
// A wake finds the requests of the wakes after it too; those then find
// none.
func (r *registrar) serve() {
	for {
		select {
		case req := <-r.requests:
			req.reply <- r.handle(req)
		default:
			return
		}
	}
}

func (r *registrar) handle(req request) error {
	if req.kind == requestUnregister {
		return r.unregister(req.id)
	}

	return r.register(req.id, req.key)
}

// register registers key under id. An id already registered is let go
// first: RegisterHotKey keeps the old key beside the new one otherwise.
func (r *registrar) register(id uint32, key winKey) error {
	if r.ids[id] {
		if err := r.unregister(id); err != nil {
			return err
		}
	}

	if err := r.sys.register(id, key); err != nil {
		return err
	}

	r.ids[id] = true

	return nil
}

// unregister lets id go. An id with nothing registered under it is
// *valobj.ErrPlatform, with no system call. An id the system will not let
// go is no longer counted as registered all the same; its error says why.
func (r *registrar) unregister(id uint32) error {
	if !r.ids[id] {
		return &valobj.ErrPlatform{Op: opUnregister, Detail: "no such hotkey"}
	}

	delete(r.ids, id)

	return r.sys.unregister(id)
}

// press hands the id of a WM_HOTKEY to the gate. A press for an id that is
// not registered (let go just before) is dropped, and so is one the gate
// has no room for: the thread never waits.
func (r *registrar) press(wParam uintptr) {
	if wParam > uintptr(maxID) {
		return
	}

	id := uint32(wParam)
	if !r.ids[id] {
		return
	}

	select {
	case r.presses <- id:
	default:
	}
}

// end lets every registered id go and answers the requests still waiting.
// It answers err when there is one, and otherwise the first id that could
// not be let go; the failures after the first are logged.
func (r *registrar) end(err error) error {
	r.refuse()

	first := err

	for id := range r.ids {
		delete(r.ids, id)

		uerr := r.sys.unregister(id)
		if uerr == nil {
			continue
		}

		if first == nil {
			first = uerr

			continue
		}

		r.logger.Warn("could not unregister a hotkey", slog.Uint64("id", uint64(id)), slog.String("err", uerr.Error()))
	}

	return first
}

// refuse answers every request still waiting on the channel: the thread is
// ending. One that comes after it finds the thread gone (done is closed).
func (r *registrar) refuse() {
	for {
		select {
		case req := <-r.requests:
			req.reply <- &valobj.ErrPlatform{Op: opOf(req.kind), Detail: detailEnded}
		default:
			return
		}
	}
}

// opOf names what a request of kind does.
func opOf(kind requestKind) string {
	if kind == requestUnregister {
		return opUnregister
	}

	return opRegister
}

// Register registers key under id on the registrar's thread. It answers
// *hotkeys.ErrTaken when another hotkey has the keys, *valobj.ErrTimeout
// when the thread did not answer within the wait (the request may yet be
// run; the gate then does everything again), and *valobj.ErrPlatform for
// a key or an id that cannot be registered, or a call that fails.
func (r *registrar) Register(id uint32, key valobj.Hotkey) error {
	code, ok := toWindows(key)
	if !ok {
		return &valobj.ErrPlatform{Op: opRegister, Detail: "no key code for " + key.String()}
	}

	if id > maxID {
		return &valobj.ErrPlatform{Op: opRegister, Detail: "no hotkey id " + strconv.FormatUint(uint64(id), 10)}
	}

	return r.ask(request{kind: requestRegister, id: id, key: code, reply: make(chan error, 1)})
}

// Unregister lets id go on the registrar's thread, as Register waits.
func (r *registrar) Unregister(id uint32) error {
	return r.ask(request{kind: requestUnregister, id: id, reply: make(chan error, 1)})
}

// ask hands req to the thread, wakes it, and waits at most r.wait in all
// for the answer. A wake that cannot be posted leaves req waiting on the
// channel, to be run at the next wake.
func (r *registrar) ask(req request) error {
	op := opOf(req.kind)

	timer := time.NewTimer(r.wait)
	defer timer.Stop()

	select {
	case <-r.done:
		return &valobj.ErrPlatform{Op: op, Detail: detailEnded}
	default:
	}

	select {
	case r.requests <- req:
	case <-r.done:
		return &valobj.ErrPlatform{Op: op, Detail: detailEnded}
	case <-timer.C:
		return &valobj.ErrTimeout{Op: op, After: r.wait}
	}

	if err := r.sys.post(r.thread, message{kind: wmWake}); err != nil {
		return err
	}

	select {
	case err := <-req.reply:
		return err
	case <-r.done:
		return &valobj.ErrPlatform{Op: op, Detail: detailEnded}
	case <-timer.C:
		return &valobj.ErrTimeout{Op: op, After: r.wait}
	}
}

// Presses delivers the id of every registered hotkey pressed. It is never
// closed.
func (r *registrar) Presses() <-chan uint32 {
	return r.presses
}

// Close has the thread let every hotkey go and end (WM_QUIT), and waits
// for it at most r.wait. It answers the first hotkey that could not be let
// go, or why the thread ended before; closing again answers the same.
func (r *registrar) Close() error {
	r.once.Do(func() {
		r.closeErr = r.close()
	})

	return r.closeErr
}

func (r *registrar) close() error {
	select {
	case <-r.done:
		return <-r.finished
	default:
	}

	if err := r.sys.post(r.thread, message{kind: wmQuit}); err != nil {
		// The thread may have ended meanwhile; then its own answer is the
		// one to give.
		select {
		case <-r.done:
			return <-r.finished
		default:
			return err
		}
	}

	timer := time.NewTimer(r.wait)
	defer timer.Stop()

	select {
	case err := <-r.finished:
		return err
	case <-timer.C:
		return &valobj.ErrTimeout{Op: opClose, After: r.wait}
	}
}
