//go:build windows

package wintest

import (
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Window is a real top-level window, open until Close.
type Window struct {
	procs *procs
	hwnd  uintptr

	// finished is what the window's thread ended with.
	finished chan error

	once     sync.Once
	closeErr error
}

// procs is the system procedures the window uses.
type procs struct {
	registerClass    *windows.LazyProc
	unregisterClass  *windows.LazyProc
	createWindow     *windows.LazyProc
	defWindowProc    *windows.LazyProc
	showWindow       *windows.LazyProc
	showWindowAsync  *windows.LazyProc
	isIconic         *windows.LazyProc
	getMessage       *windows.LazyProc
	translateMessage *windows.LazyProc
	dispatchMessage  *windows.LazyProc
	postMessage      *windows.LazyProc
	createSolidBrush *windows.LazyProc
	deleteObject     *windows.LazyProc
}

func newProcs() *procs {
	user32 := windows.NewLazySystemDLL("user32.dll")
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")

	return &procs{
		registerClass:    user32.NewProc("RegisterClassExW"),
		unregisterClass:  user32.NewProc("UnregisterClassW"),
		createWindow:     user32.NewProc("CreateWindowExW"),
		defWindowProc:    user32.NewProc("DefWindowProcW"),
		showWindow:       user32.NewProc("ShowWindow"),
		showWindowAsync:  user32.NewProc("ShowWindowAsync"),
		isIconic:         user32.NewProc("IsIconic"),
		getMessage:       user32.NewProc("GetMessageW"),
		translateMessage: user32.NewProc("TranslateMessage"),
		dispatchMessage:  user32.NewProc("DispatchMessageW"),
		postMessage:      user32.NewProc("PostMessageW"),
		createSolidBrush: gdi32.NewProc("CreateSolidBrush"),
		deleteObject:     gdi32.NewProc("DeleteObject"),
	}
}

// New opens a window as spec says, shown without taking the focus, on a
// locked thread of its own that pumps its messages until Close.
func New(spec Spec) (*Window, error) {
	w := &Window{procs: newProcs(), finished: make(chan error, 1)}
	ready := make(chan uintptr, 1)

	go w.run(spec, ready)

	select {
	case h := <-ready:
		w.hwnd = h

		return w, nil
	case err := <-w.finished:
		if err == nil {
			return nil, &valobj.ErrPlatform{Op: "creating the test window", Detail: "its thread ended"}
		}

		return nil, err
	case <-time.After(waitFor):
		return nil, &valobj.ErrTimeout{Op: "creating the test window", After: waitFor}
	}
}

// Handle is the window's HWND, and ID the window ID the win32 adapter gives
// it.
func (w *Window) Handle() uintptr {
	return w.hwnd
}

func (w *Window) ID() uint32 {
	return uint32(w.hwnd)
}

// Minimize minimises the window and Restore restores it, each waiting until
// it has happened.
func (w *Window) Minimize() error {
	return w.show(swMinimize, true)
}

func (w *Window) Restore() error {
	return w.show(swRestore, false)
}

// show posts cmd to the window's thread (ShowWindowAsync, as the window is
// another thread's) and waits until the window is iconic or not.
func (w *Window) show(cmd uintptr, iconic bool) error {
	r1, _, e := w.procs.showWindowAsync.Call(w.hwnd, cmd)
	if err := callErr("showing the test window", r1, e); err != nil {
		return err
	}

	deadline := time.Now().Add(waitFor)

	for time.Now().Before(deadline) {
		r1, _, _ := w.procs.isIconic.Call(w.hwnd)
		if (r1 != 0) == iconic {
			return nil
		}

		time.Sleep(10 * time.Millisecond)
	}

	return &valobj.ErrTimeout{Op: "showing the test window", After: waitFor}
}

// Close closes the window and waits for its thread to end. Closing it again
// answers what the first Close did.
func (w *Window) Close() error {
	w.once.Do(func() {
		w.closeErr = w.close()
	})

	return w.closeErr
}

func (w *Window) close() error {
	r1, _, e := w.procs.postMessage.Call(w.hwnd, wmClose, 0, 0)
	if err := callErr("closing the test window", r1, e); err != nil {
		return err
	}

	select {
	case err := <-w.finished:
		return err
	case <-time.After(waitFor):
		return &valobj.ErrTimeout{Op: "closing the test window", After: waitFor}
	}
}

// run is the window's thread: it stays locked, and so ends with the
// goroutine.
func (w *Window) run(spec Spec, ready chan<- uintptr) {
	runtime.LockOSThread()

	w.finished <- w.loop(spec, ready)
}

// loop makes the window, hands its handle to ready, and pumps its messages
// until it is destroyed (DefWindowProcW destroys it on WM_CLOSE). It
// unregisters its class and deletes its brush on the way out.
func (w *Window) loop(spec Spec, ready chan<- uintptr) (err error) {
	p := w.procs

	var module windows.Handle

	if err := windows.GetModuleHandleEx(0, nil, &module); err != nil {
		return callErr("finding the module", 0, err)
	}

	brush, _, e := p.createSolidBrush.Call(uintptr(spec.Color))
	if err := callErr("making the brush", brush, e); err != nil {
		return err
	}

	defer func() {
		r1, _, e := p.deleteObject.Call(brush)
		err = withCleanup(err, callErr("deleting the brush", r1, e))
	}()

	// The thread's ID makes the class name unique among the open test
	// windows.
	className, err := windows.UTF16PtrFromString("msct-wintest-" + strconv.FormatUint(uint64(windows.GetCurrentThreadId()), 10))
	if err != nil {
		return err
	}

	title, err := windows.UTF16PtrFromString(spec.Title)
	if err != nil {
		return err
	}

	class := wndClassEx{
		WndProc:    p.defWindowProc.Addr(),
		Instance:   uintptr(module),
		Background: brush,
		ClassName:  className,
	}
	class.Size = uint32(unsafe.Sizeof(class))

	r1, _, e := p.registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if err := callErr("registering the window class", r1, e); err != nil {
		return err
	}

	defer func() {
		r1, _, e := p.unregisterClass.Call(uintptr(unsafe.Pointer(className)), uintptr(module))
		err = withCleanup(err, callErr("unregistering the window class", r1, e))
	}()

	exStyle := uint32(0)
	if spec.Topmost {
		exStyle |= wsExTopmost
	}

	h, _, e := p.createWindow.Call(uintptr(exStyle), uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		uintptr(wsPopup), uintptr(spec.X), uintptr(spec.Y), uintptr(spec.Width), uintptr(spec.Height), 0, 0,
		uintptr(module), 0)
	if err := callErr("creating the test window", h, e); err != nil {
		return err
	}

	// ShowWindow answers whether the window was visible before, not
	// whether it worked: it has no error to give.
	_, _, _ = p.showWindow.Call(h, swShowNoActivate)

	ready <- h

	var m msg

	for {
		r1, _, e := p.getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r1) == -1 {
			return callErr("reading the test window's messages", 0, e)
		}

		if r1 == 0 {
			return nil
		}

		// Neither has an error to give: TranslateMessage answers whether
		// it translated, DispatchMessageW what the window procedure did.
		_, _, _ = p.translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = p.dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))

		if !windows.IsWindow(windows.HWND(h)) {
			return nil
		}
	}
}
