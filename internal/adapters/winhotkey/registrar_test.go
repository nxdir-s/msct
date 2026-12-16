package winhotkey

import (
	"bytes"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

const (
	// fakeThread is the thread id the fakeQueue hands out.
	fakeThread uint32 = 4242
	// fakeBroken is a message the fakeQueue answers with an error, as a
	// GetMessageW that answers -1.
	fakeBroken uint32 = 0xFFFF

	// short is the wait of the tests that wait for a timeout.
	short time.Duration = 50 * time.Millisecond
)

// fakeQueue is a thread's message queue and the hotkeys registered on it.
// Its messages are a channel: post puts one there, next takes the next. It
// keeps the calls in order, and notes anything Windows would not allow: a
// post before the queue was made, or an id registered twice.
type fakeQueue struct {
	mu sync.Mutex

	msgs chan message
	// opening, when not nil, holds open until it is closed.
	opening chan struct{}

	opened     bool
	earlyPost  bool
	doubled    bool
	calls      []string
	registered map[uint32]winKey
	quits      int

	// taken is the codes another application has, drop is true while the
	// wakes and the quits are lost, and stuck the error unregister answers
	// (it lets the key go all the same).
	taken map[uint32]bool
	drop  bool
	stuck error
}

func newFakeQueue() *fakeQueue {
	return &fakeQueue{msgs: make(chan message, 64), registered: map[uint32]winKey{}, taken: map[uint32]bool{}}
}

func (f *fakeQueue) open() uint32 {
	if f.opening != nil {
		<-f.opening
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.opened = true

	return fakeThread
}

func (f *fakeQueue) next() (message, error) {
	m := <-f.msgs
	if m.kind == fakeBroken {
		return message{}, &valobj.ErrPlatform{Op: opRead, Code: 87}
	}

	return m, nil
}

func (f *fakeQueue) register(id uint32, key winKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "register "+strconv.Itoa(int(id)))

	if _, ok := f.registered[id]; ok {
		f.doubled = true
	}

	if f.taken[key.code] {
		return callErr(opRegister, key.name, 0, syscall.Errno(1409))
	}

	f.registered[id] = key

	return nil
}

func (f *fakeQueue) unregister(id uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "unregister "+strconv.Itoa(int(id)))

	_, ok := f.registered[id]
	delete(f.registered, id)

	if f.stuck != nil {
		return f.stuck
	}

	if !ok {
		// ERROR_HOTKEY_NOT_REGISTERED.
		return callErr(opUnregister, "", 0, syscall.Errno(1419))
	}

	return nil
}

func (f *fakeQueue) post(thread uint32, m message) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.opened {
		f.earlyPost = true
	}

	if thread != fakeThread {
		// ERROR_INVALID_THREAD_ID.
		return callErr(opPost, "", 0, syscall.Errno(1444))
	}

	if m.kind == wmQuit {
		f.quits++
	}

	if f.drop && (m.kind == wmWake || m.kind == wmQuit) {
		return nil
	}

	f.msgs <- m

	return nil
}

// deliver puts m on the queue as the system would: a WM_HOTKEY, or a
// message the fakeQueue answers with an error.
func (f *fakeQueue) deliver(m message) {
	f.msgs <- m
}

func (f *fakeQueue) setDrop(drop bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.drop = drop
}

func (f *fakeQueue) setStuck(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stuck = err
}

// state is what the fakeQueue saw.
type state struct {
	opened     bool
	earlyPost  bool
	doubled    bool
	calls      []string
	registered map[uint32]winKey
	quits      int
}

func (f *fakeQueue) state() state {
	f.mu.Lock()
	defer f.mu.Unlock()

	return state{
		opened:     f.opened,
		earlyPost:  f.earlyPost,
		doubled:    f.doubled,
		calls:      slices.Clone(f.calls),
		registered: maps.Clone(f.registered),
		quits:      f.quits,
	}
}

// start is a registrar over sys that waits wait, closed at the end of the
// test unless the test closed it.
func start(t *testing.T, sys *fakeQueue, wait time.Duration) *registrar {
	t.Helper()

	r, err := newRegistrar(quiet(), sys, wait)
	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, r.Close())
	})

	return r
}

func key(name string) valobj.Hotkey {
	h, ok := valobj.ParseHotkey(name)
	if !ok {
		panic("not a hotkey: " + name)
	}

	return h
}

// ended is true once the registrar's thread has ended.
func ended(r *registrar) bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

func TestTheQueueIsMadeBeforeAnythingIsPosted(t *testing.T) {
	sys := newFakeQueue()
	sys.opening = make(chan struct{})

	go func() {
		time.Sleep(20 * time.Millisecond)
		close(sys.opening)
	}()

	r := start(t, sys, waitFor)
	assert.Equal(t, fakeThread, r.thread)

	require.NoError(t, r.Register(1, key("Shift+1")))

	got := sys.state()
	assert.True(t, got.opened)
	assert.False(t, got.earlyPost, "nothing is posted before the queue is made")
	assert.Equal(t, map[uint32]winKey{1: {code: 0x31, modifiers: modShift | modNoRepeat, name: "Shift+1"}}, got.registered)
}

func TestAThreadThatDoesNotStartInTime(t *testing.T) {
	sys := newFakeQueue()
	sys.opening = make(chan struct{})

	_, err := newRegistrar(quiet(), sys, short)

	var late *valobj.ErrTimeout
	require.ErrorAs(t, err, &late)
	assert.Equal(t, opStart, late.Op)

	// When it starts after all, it is told to end at once.
	close(sys.opening)
	require.Eventually(t, func() bool { return sys.state().quits == 1 }, 5*time.Second, time.Millisecond)
}

func TestRegisterLetsAnIDGoFirst(t *testing.T) {
	sys := newFakeQueue()
	r := start(t, sys, waitFor)

	require.NoError(t, r.Register(1, key("Shift+1")))
	require.NoError(t, r.Register(1, key("Ctrl+K")), "registering under the same id replaces it")

	got := sys.state()
	assert.False(t, got.doubled, "an id is never registered twice")
	assert.Equal(t, []string{"register 1", "unregister 1", "register 1"}, got.calls)
	assert.Equal(t, map[uint32]winKey{1: {code: 0x4B, modifiers: modControl | modNoRepeat, name: "Ctrl+K"}}, got.registered)

	require.NoError(t, r.Unregister(1))
	assert.Empty(t, sys.state().registered)

	// An id with nothing under it is an error, with no system call.
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Unregister(1), &platform)
	assert.Equal(t, opUnregister, platform.Op)
	assert.Len(t, sys.state().calls, 4)
}

func TestATakenKeyIsErrTaken(t *testing.T) {
	sys := newFakeQueue()
	sys.taken[0x74] = true

	r := start(t, sys, waitFor)

	var taken *hotkeys.ErrTaken

	require.ErrorAs(t, r.Register(1, key("Ctrl+F5")), &taken)
	assert.Equal(t, "Ctrl+F5", taken.Key)

	// It is not counted as registered: there is nothing to let go.
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Unregister(1), &platform)
	assert.Equal(t, []string{"register 1"}, sys.state().calls)

	require.NoError(t, r.Register(2, key("Ctrl+F6")), "another key is free")
}

func TestKeysThatCannotBeRegistered(t *testing.T) {
	sys := newFakeQueue()
	r := start(t, sys, waitFor)

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Register(1, valobj.Hotkey{Key: "1"}), &platform, "a plain number is no hotkey")
	assert.Equal(t, opRegister, platform.Op)

	require.ErrorAs(t, r.Register(maxID+1, key("Shift+1")), &platform, "no room past the last id")

	require.NoError(t, r.Register(maxID, key("Shift+1")))
	assert.Equal(t, []string{"register 49151"}, sys.state().calls, "only the last was asked of the system")
}

func TestAPressArrivesOnPresses(t *testing.T) {
	sys := newFakeQueue()
	r := start(t, sys, waitFor)

	require.NoError(t, r.Register(2, key("Shift+2")))

	// A press for an id not registered, and the system's own ids
	// (IDHOT_SNAPWINDOW, -1), are dropped; the registered one comes.
	sys.deliver(message{kind: wmHotkey, wParam: 3})
	sys.deliver(message{kind: wmHotkey, wParam: ^uintptr(0)})
	sys.deliver(message{kind: wmHotkey, wParam: 2})

	select {
	case id := <-r.Presses():
		assert.Equal(t, uint32(2), id)
	case <-time.After(5 * time.Second):
		t.Fatal("the press did not come")
	}

	// A message the registrar does not know is passed over.
	sys.deliver(message{kind: 0x0113})

	// The thread never waits for the gate: the presses it has no room for
	// are dropped, and requests are still answered.
	for range pressQueue + 3 {
		sys.deliver(message{kind: wmHotkey, wParam: 2})
	}

	require.NoError(t, r.Register(4, key("Shift+4")))
	assert.Len(t, r.Presses(), pressQueue)
}

// TestARequestNotAnsweredInTime: a wake that is lost leaves the request on
// the channel. It times out, and is run at the next wake, before the
// request that wake is for: the gate's let-go after a timeout finds the key
// registered.
func TestARequestNotAnsweredInTime(t *testing.T) {
	sys := newFakeQueue()
	r := start(t, sys, short)

	sys.setDrop(true)

	var late *valobj.ErrTimeout

	require.ErrorAs(t, r.Register(1, key("Shift+1")), &late)
	assert.Equal(t, opRegister, late.Op)
	assert.Equal(t, short, late.After)
	assert.Empty(t, sys.state().calls, "nothing was run")

	sys.setDrop(false)

	require.NoError(t, r.Unregister(1))
	assert.Equal(t, []string{"register 1", "unregister 1"}, sys.state().calls)
	assert.Empty(t, sys.state().registered)
}

func TestRequestsFromSeveralGoroutines(t *testing.T) {
	sys := newFakeQueue()
	r := start(t, sys, waitFor)

	keys := valobj.HotkeyKeys()

	var wg sync.WaitGroup

	for i := range 20 {
		wg.Go(func() {
			assert.NoError(t, r.Register(uint32(i+1), valobj.Hotkey{Ctrl: true, Key: keys[i]}))
		})
	}

	wg.Wait()

	got := sys.state()
	assert.Len(t, got.registered, 20)
	assert.False(t, got.doubled)
}

func TestCloseLetsEverythingGoAndEndsTheThread(t *testing.T) {
	sys := newFakeQueue()

	r, err := newRegistrar(quiet(), sys, waitFor)
	require.NoError(t, err)

	require.NoError(t, r.Register(1, key("Shift+1")))
	require.NoError(t, r.Register(2, key("Shift+2")))
	require.NoError(t, r.Register(3, key("Shift+3")))

	require.NoError(t, r.Close())
	assert.True(t, ended(r))
	assert.Empty(t, sys.state().registered)
	assert.Equal(t, 1, sys.state().quits)

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Register(1, key("Shift+1")), &platform, "no thread to register on")
	assert.Equal(t, detailEnded, platform.Detail)

	require.NoError(t, r.Close(), "closing again answers the same")
	assert.Equal(t, 1, sys.state().quits)
}

// TestCloseReportsAKeyThatWouldNotGo: the first failure is Close's answer,
// the ones after it are logged, and every key is let go all the same.
func TestCloseReportsAKeyThatWouldNotGo(t *testing.T) {
	sys := newFakeQueue()

	var log bytes.Buffer

	r, err := newRegistrar(slog.New(slog.NewTextHandler(&log, nil)), sys, waitFor)
	require.NoError(t, err)

	require.NoError(t, r.Register(1, key("Shift+1")))
	require.NoError(t, r.Register(2, key("Shift+2")))

	stuck := &valobj.ErrPlatform{Op: opUnregister, Code: 5}
	sys.setStuck(stuck)

	assert.Same(t, stuck, r.Close())
	assert.Contains(t, log.String(), "could not unregister a hotkey")
	assert.Empty(t, sys.state().registered)
}

func TestCloseWaitsAtMost(t *testing.T) {
	sys := newFakeQueue()

	r, err := newRegistrar(quiet(), sys, short)
	require.NoError(t, err)

	sys.setDrop(true)

	var late *valobj.ErrTimeout

	require.ErrorAs(t, r.Close(), &late)
	assert.Equal(t, opClose, late.Op)

	// The quit comes late after all: the thread ends.
	sys.deliver(message{kind: wmQuit})
	require.Eventually(t, func() bool { return ended(r) }, 5*time.Second, time.Millisecond)
}

// TestARequestLeftWhenTheThreadEndsIsNeverRun: a request whose wake was
// lost is refused when the thread ends, and never run.
func TestARequestLeftWhenTheThreadEndsIsNeverRun(t *testing.T) {
	sys := newFakeQueue()

	r, err := newRegistrar(quiet(), sys, short)
	require.NoError(t, err)

	sys.setDrop(true)

	var late *valobj.ErrTimeout

	require.ErrorAs(t, r.Register(1, key("Shift+1")), &late)

	sys.setDrop(false)

	require.NoError(t, r.Close())
	assert.Empty(t, sys.state().calls)
}

func TestAQueueThatCannotBeReadEndsTheThread(t *testing.T) {
	sys := newFakeQueue()

	r, err := newRegistrar(quiet(), sys, waitFor)
	require.NoError(t, err)

	require.NoError(t, r.Register(1, key("Shift+1")))

	sys.deliver(message{kind: fakeBroken})
	require.Eventually(t, func() bool { return ended(r) }, 5*time.Second, time.Millisecond)

	assert.Empty(t, sys.state().registered, "what was registered is let go")

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Unregister(1), &platform)
	assert.Equal(t, detailEnded, platform.Detail)

	require.ErrorAs(t, r.Close(), &platform, "Close answers why the thread ended")
	assert.Equal(t, opRead, platform.Op)
	assert.Zero(t, sys.state().quits, "an ended thread is not told to end")
}
