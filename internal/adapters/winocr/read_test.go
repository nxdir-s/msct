package winocr

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// requireClean fails the test when the fake was misused, and when, once
// the adapter is closed, anything is left: every object released, every
// string deleted, the apartment left.
func requireClean(t *testing.T, f *fakeSystem, a *Adapter) {
	t.Helper()

	assert.NoError(t, a.Close())
	assert.Empty(t, f.misuse, "misuse")
	assert.Empty(t, f.leaks(), "leaks")
}

func TestReadLinesReadsEachPictureInOrder(t *testing.T) {
	f := newFakeSystem()
	// The fake recognizer answers by the picture's width.
	f.read = func(width, _ int, _ []byte) [][]fakeWord {
		switch width {
		case 30 + 2*DefaultPadding:
			return [][]fakeWord{{{left: 4, text: "Rogue"}}}
		case 50 + 2*DefaultPadding:
			return [][]fakeWord{{{left: 4, text: "Bandit"}}}
		default:
			return nil
		}
	}

	a := fakeAdapter(f, newFakeClock())

	lines, err := a.ReadLines(context.Background(), []valobj.Gray{grey(30, 20, 255), grey(40, 20, 255), grey(50, 20, 255)})
	require.NoError(t, err)
	assert.Equal(t, []string{"Rogue", "", "Bandit"}, lines)

	requireClean(t, f, a)
}

func TestReadLinesSortsTheWordsOfEveryLine(t *testing.T) {
	f := newFakeSystem()
	f.read = func(int, int, []byte) [][]fakeWord {
		return [][]fakeWord{
			{{left: 90, text: "Forest"}, {left: 5, text: "Henesys"}},
			{{left: 40, text: "Hunting"}, {left: 200, text: ""}},
			{},
		}
	}

	a := fakeAdapter(f, newFakeClock())

	lines, err := a.ReadLines(context.Background(), []valobj.Gray{grey(60, 30, 255)})
	require.NoError(t, err)
	assert.Equal(t, []string{"Henesys Hunting Forest"}, lines)

	requireClean(t, f, a)
}

func TestTheBitmapIsThePaddedPicture(t *testing.T) {
	f := newFakeSystem()
	a := fakeAdapter(f, newFakeClock(), WithPadding(2))

	img := valobj.Gray{Pix: []uint8{10, 20, 30, 40, 50, 60}, Stride: 3, Width: 3, Height: 2}

	_, err := a.ReadLines(context.Background(), []valobj.Gray{img})
	require.NoError(t, err)
	require.Len(t, f.bitmaps, 1)

	b := f.bitmaps[0]
	want := bgraOf(&img, 2)

	assert.Equal(t, bitmapPixelFormatBgra8, b.format, "Bgra8")
	assert.Equal(t, 7, b.width)
	assert.Equal(t, 6, b.height)
	assert.Equal(t, want.pix, b.pix)

	requireClean(t, f, a)
}

func TestTheSessionIsMadeOnceAndClosed(t *testing.T) {
	f := newFakeSystem()
	a := fakeAdapter(f, newFakeClock())

	for range 3 {
		_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255), grey(20, 20, 255)})
		require.NoError(t, err)
	}

	assert.Equal(t, 1, f.calls[stepEnterMTA])
	assert.Equal(t, 1, f.calls[stepFactoryOcr])
	assert.Equal(t, 1, f.calls[stepFactoryBuffer])
	assert.Equal(t, 1, f.calls[stepFactoryBitmap])
	assert.Equal(t, 1, f.calls[stepTryCreateFromLanguage])
	assert.Zero(t, f.calls[stepTryCreateFromProfile], "en-US is there")
	assert.Equal(t, 6, f.calls[stepRecognize])

	// Between calls, only the session is held.
	assert.Equal(t, []string{kindBufferFactory, kindEngine, kindBitmapStatics}, f.alive())
	assert.Equal(t, 1, f.mta)

	require.NoError(t, a.Close())
	require.NoError(t, a.Close(), "a second Close does nothing")
	assert.Empty(t, f.leaks())

	// A call after Close makes the session again.
	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
	require.NoError(t, err)
	assert.Equal(t, 2, f.calls[stepEnterMTA])

	requireClean(t, f, a)
}

func TestCloseBeforeAnyCallDoesNothing(t *testing.T) {
	f := newFakeSystem()

	require.NoError(t, fakeAdapter(f, newFakeClock()).Close())
	assert.Empty(t, f.calls)
}

func TestCloseAnswersTheApartmentsRefusal(t *testing.T) {
	f := newFakeSystem()
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
	require.NoError(t, err)

	f.fail[stepLeaveMTA] = hrFailForTests

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, a.Close(), &platform)
	assert.Equal(t, int(hrFailForTests), platform.Code)
	assert.Equal(t, []string{"the apartment is held 1 times"}, f.leaks(), "only the apartment, which refused")
	assert.Empty(t, f.misuse)
}

func TestTheLanguageComesFirstThenTheProfile(t *testing.T) {
	t.Run("en-US", func(t *testing.T) {
		f := newFakeSystem()
		a := fakeAdapter(f, newFakeClock())

		_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
		require.NoError(t, err)
		assert.Equal(t, 1, f.calls[stepCreateLanguage])
		assert.Zero(t, f.calls[stepTryCreateFromProfile])

		requireClean(t, f, a)
	})

	t.Run("the profile when en-US is missing", func(t *testing.T) {
		f := newFakeSystem()
		f.installed = map[string]bool{"fr-FR": true}
		a := fakeAdapter(f, newFakeClock())

		lines, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
		require.NoError(t, err)
		assert.Equal(t, []string{"Bandit"}, lines)
		assert.Equal(t, 1, f.calls[stepTryCreateFromLanguage])
		assert.Equal(t, 1, f.calls[stepTryCreateFromProfile])

		requireClean(t, f, a)
	})

	t.Run("another language", func(t *testing.T) {
		f := newFakeSystem()
		f.installed = map[string]bool{"fr-FR": true}
		f.profile = false
		a := fakeAdapter(f, newFakeClock(), WithLanguage("fr-FR"))

		_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
		require.NoError(t, err)

		requireClean(t, f, a)
	})

	t.Run("the profile only", func(t *testing.T) {
		f := newFakeSystem()
		a := fakeAdapter(f, newFakeClock(), WithLanguage(""))

		_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
		require.NoError(t, err)
		assert.Zero(t, f.calls[stepFactoryLanguage])
		assert.Zero(t, f.calls[stepTryCreateFromLanguage])
		assert.Equal(t, 1, f.calls[stepTryCreateFromProfile])

		requireClean(t, f, a)
	})
}

func TestNoLanguageIsErrNoLanguageAndIsTriedAgain(t *testing.T) {
	f := newFakeSystem()
	f.installed = map[string]bool{}
	f.profile = false
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var none *ErrNoLanguage
	require.ErrorAs(t, err, &none)
	assert.Equal(t, "en-US", none.Language)
	assert.Empty(t, f.leaks(), "nothing kept after a session that did not start")
	assert.Zero(t, f.calls[stepRecognize])

	// The language pack is installed: the next call reads.
	f.installed["en-US"] = true

	lines, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
	require.NoError(t, err)
	assert.Equal(t, []string{"Bandit"}, lines)

	requireClean(t, f, a)

	_, err = fakeAdapter(newFakeSystem(), newFakeClock(), WithLanguage("")).ReadLines(context.Background(), []valobj.Gray{grey(1, 1, 0)})
	require.NoError(t, err)

	f = newFakeSystem()
	f.profile = false

	_, err = fakeAdapter(f, newFakeClock(), WithLanguage("")).ReadLines(context.Background(), []valobj.Gray{grey(1, 1, 0)})
	require.ErrorAs(t, err, &none)
	assert.Empty(t, none.Language)
}

// TestEveryFailureReleasesEverything fails each step in turn: the call
// answers the step's error, and nothing is left once the adapter is
// closed.
func TestEveryFailureReleasesEverything(t *testing.T) {
	all := steps()

	for i := range all {
		step := all[i]

		t.Run(step, func(t *testing.T) {
			f := newFakeSystem()
			f.read = func(int, int, []byte) [][]fakeWord {
				return [][]fakeWord{{{left: 1, text: "Bandit"}, {left: 9, text: "Rogue"}}, {{left: 5, text: "x"}}}
			}

			if step == stepTryCreateFromProfile {
				f.installed = map[string]bool{}
			}

			f.fail[step] = hrFailForTests
			a := fakeAdapter(f, newFakeClock())

			_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255), grey(20, 20, 0)})

			var platform *valobj.ErrPlatform
			require.ErrorAs(t, err, &platform)
			assert.Equal(t, int(hrFailForTests), platform.Code)
			assert.Positive(t, f.calls[step])

			requireClean(t, f, a)
		})
	}
}

// TestEveryMissingObjectReleasesEverything has each call that answers an
// object answer none, as a call that succeeds may.
func TestEveryMissingObjectReleasesEverything(t *testing.T) {
	all := objectSteps()

	for i := range all {
		step := all[i]

		t.Run(step, func(t *testing.T) {
			f := newFakeSystem()
			f.null[step] = true
			a := fakeAdapter(f, newFakeClock())

			_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

			var platform *valobj.ErrPlatform
			require.ErrorAs(t, err, &platform)
			assert.Equal(t, detailNoObject, platform.Detail)

			requireClean(t, f, a)
		})
	}
}

func TestARecognitionIsPolledUntilItAnswers(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted, asyncStarted, asyncStarted, asyncCompleted}
	c := newFakeClock()
	a := fakeAdapter(f, c)

	lines, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
	require.NoError(t, err)
	assert.Equal(t, []string{"Bandit"}, lines)
	assert.Equal(t, 4, f.calls[stepStatus])
	assert.Equal(t, 3, c.sleeps, "one sleep between polls")
	assert.Equal(t, time.Date(2026, 12, 16, 9, 0, 0, int(3*time.Millisecond), time.UTC), c.t, "a millisecond each")

	requireClean(t, f, a)
}

func TestARecognitionThatDoesNotAnswerIsCancelled(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted}
	c := newFakeClock()
	a := fakeAdapter(f, c, WithTimeout(20*time.Millisecond))

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var timeout *valobj.ErrTimeout
	require.ErrorAs(t, err, &timeout)
	assert.Equal(t, opRead, timeout.Op)
	assert.Equal(t, 20*time.Millisecond, timeout.After)
	assert.Equal(t, 20, c.sleeps)
	require.Len(t, f.operations, 1)
	assert.True(t, f.operations[0].cancelled)
	assert.Zero(t, f.calls[stepGetResults])

	requireClean(t, f, a)
}

func TestARefusedCancelIsOnlyLogged(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted}
	f.fail[stepCancel] = hrFailForTests
	a := fakeAdapter(f, newFakeClock(), WithTimeout(5*time.Millisecond))

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var timeout *valobj.ErrTimeout
	require.ErrorAs(t, err, &timeout)
	assert.Equal(t, 1, f.calls[stepCancel])

	requireClean(t, f, a)
}

func TestACancelledContextCancelsTheRecognition(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted}
	c := newFakeClock()
	c.onSleep = func(n int) {
		if n == 3 {
			cancel()
		}
	}

	a := fakeAdapter(f, c)

	_, err := a.ReadLines(ctx, []valobj.Gray{grey(20, 20, 255)})
	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, f.operations, 1)
	assert.True(t, f.operations[0].cancelled)

	requireClean(t, f, a)
}

// TestTheContextsDeadlineIsATimeout runs on the real clock: the context's
// deadline comes long before the adapter's timeout.
func TestTheContextsDeadlineIsATimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted}
	a := NewAdapter(quiet(), withSystem(f))

	start := time.Now()

	_, err := a.ReadLines(ctx, []valobj.Gray{grey(20, 20, 255)})

	var timeout *valobj.ErrTimeout
	require.ErrorAs(t, err, &timeout)
	assert.LessOrEqual(t, timeout.After, 30*time.Millisecond)
	assert.Less(t, time.Since(start), 5*time.Second)
	require.Len(t, f.operations, 1)
	assert.True(t, f.operations[0].cancelled)

	requireClean(t, f, a)
}

func TestARecognitionThatFailsCarriesItsCode(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted, asyncError}
	f.errorCode = uintptr(hrOutOfMemory)
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opRead, platform.Op)
	assert.Equal(t, int(hrOutOfMemory), platform.Code)
	assert.Equal(t, "0x8007000e, out of memory", platform.Detail)
	assert.Zero(t, f.calls[stepGetResults])

	requireClean(t, f, a)
}

func TestARecognitionThatFailsWithoutACode(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncError}
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, detailNoCode, platform.Detail)

	requireClean(t, f, a)

	f = newFakeSystem()
	f.statuses = []uint32{asyncError}
	f.fail[stepErrorCode] = hrFailForTests
	a = fakeAdapter(f, newFakeClock())

	_, err = a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opErrorCode, platform.Op)

	requireClean(t, f, a)
}

func TestARecognitionTheSystemCancelled(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{asyncStarted, asyncCanceled}
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, detailCanceled, platform.Detail)

	requireClean(t, f, a)
}

func TestAnUnknownStatusIsAFailure(t *testing.T) {
	f := newFakeSystem()
	f.statuses = []uint32{7}
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opStatus, platform.Op)
	assert.Equal(t, "an unknown status 7", platform.Detail)

	requireClean(t, f, a)
}

func TestACountPastBeliefIsAFailure(t *testing.T) {
	f := newFakeSystem()
	f.size = maxItems + 1
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opSize, platform.Op)
	assert.Zero(t, f.calls[stepLinesGetAt])

	requireClean(t, f, a)
}

// TestAWrongInterfaceIsCaught: an answer that is not the interface a slot
// was believed to answer fails at QueryInterface, before any of its slots
// is called.
func TestAWrongInterfaceIsCaught(t *testing.T) {
	f := newFakeSystem()
	f.fail[stepQueryOperation] = uintptr(hrNoInterface)
	a := fakeAdapter(f, newFakeClock())

	_, err := a.ReadLines(context.Background(), []valobj.Gray{grey(20, 20, 255)})

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, int(hrNoInterface), platform.Code)
	assert.Zero(t, f.calls[stepStatus], "not polled")
	require.Len(t, f.operations, 1)
	assert.True(t, f.operations[0].cancelled, "a recognition that did start is cancelled")

	requireClean(t, f, a)
}
