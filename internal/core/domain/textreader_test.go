package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeTextRecognizer is a text recognizer that says what the test wrote
// down: call n gives answers[n], or errs[n] when that is set. A call past
// the end of both gives one empty string per picture. With hang set every
// call waits for its context to end and gives the context's error, as a
// recognizer that never answers.
type fakeTextRecognizer struct {
	answers [][]string
	errs    []error
	hang    bool

	// calls is the pictures of every call, in order, and deadlines whether
	// each call's context had a deadline.
	calls     [][]valobj.Gray
	deadlines []bool
}

func (f *fakeTextRecognizer) ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error) {
	at := len(f.calls)
	f.calls = append(f.calls, images)

	_, limited := ctx.Deadline()
	f.deadlines = append(f.deadlines, limited)

	if f.hang {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	if at < len(f.errs) && f.errs[at] != nil {
		return nil, f.errs[at]
	}

	if at < len(f.answers) {
		return f.answers[at], nil
	}

	return make([]string, len(images)), nil
}

// textTestRules is the default rules with a text timeout short enough for
// a test to wait for.
func textTestRules() Rules {
	rules := DefaultRules()
	rules.Text.TimeoutSeconds = 0.02

	return rules
}

// textTestPictures is n grey pictures, each of another size, so that one
// can be told from the other.
func textTestPictures(n int) []valobj.Gray {
	out := make([]valobj.Gray, 0, n)

	for i := range n {
		out = append(out, pixel.NewGray(10+i, 4+i))
	}

	return out
}

// textTestPause is how long the default rules leave the recognizer alone.
func textTestPause() time.Duration {
	return time.Duration(DefaultRules().Text.PauseSeconds * float64(time.Second))
}

func TestTextReaderDefaults(t *testing.T) {
	// A run may take 15 seconds; after a timeout the reader rests for 60.
	rules := DefaultRules()

	assert.Equal(t, 15.0, rules.Text.TimeoutSeconds)
	assert.Equal(t, 60.0, rules.Text.PauseSeconds)
	assert.Equal(t, 60*time.Second, textTestPause())
}

func TestTextReaderIsThePort(t *testing.T) {
	var reader ports.TextReader = NewTextReader(DefaultRules(), &fakeTextRecognizer{})

	lines, err := reader.ReadLines(context.Background(), textTestPictures(1), testTime())

	require.NoError(t, err)
	assert.Equal(t, []string{""}, lines)
}

func TestTextReaderOneCallForAllPictures(t *testing.T) {
	// Two pictures come back as two texts, from one run for both.
	fake := &fakeTextRecognizer{answers: [][]string{{"first", "", "third"}}}
	reader := NewTextReader(DefaultRules(), fake)
	pictures := textTestPictures(3)

	lines, err := reader.ReadLines(context.Background(), pictures, testTime())

	require.NoError(t, err)
	assert.Equal(t, []string{"first", "", "third"}, lines)
	require.Len(t, fake.calls, 1)
	require.Len(t, fake.calls[0], 3)

	for i := range pictures {
		assert.Equal(t, pictures[i].Width, fake.calls[0][i].Width, "picture %d", i)
		assert.Equal(t, pictures[i].Height, fake.calls[0][i].Height, "picture %d", i)
	}

	assert.Equal(t, []bool{true}, fake.deadlines, "the batch is given a time limit")
	assert.True(t, reader.PausedUntil().IsZero())
}

func TestTextReaderEveryLookIsOneCall(t *testing.T) {
	fake := &fakeTextRecognizer{answers: [][]string{{"a", "b"}, {"c"}}}
	reader := NewTextReader(DefaultRules(), fake)

	first, err := reader.ReadLines(context.Background(), textTestPictures(2), testTime())
	require.NoError(t, err)

	second, err := reader.ReadLines(context.Background(), textTestPictures(1), testTime().Add(time.Second))
	require.NoError(t, err)

	assert.Equal(t, []string{"a", "b"}, first)
	assert.Equal(t, []string{"c"}, second)
	assert.Len(t, fake.calls, 2)
}

func TestTextReaderNoPicturesNoCall(t *testing.T) {
	// No pictures means no run.
	fake := &fakeTextRecognizer{}
	reader := NewTextReader(DefaultRules(), fake)

	lines, err := reader.ReadLines(context.Background(), nil, testTime())
	require.NoError(t, err)
	assert.Empty(t, lines)

	lines, err = reader.ReadLines(context.Background(), []valobj.Gray{}, testTime())
	require.NoError(t, err)
	assert.Empty(t, lines)

	assert.Equal(t, 0, len(fake.calls))
}

func TestTextReaderNoPicturesWhilePausedIsNoError(t *testing.T) {
	// No pictures is an empty answer before the pause is looked at.
	fake := &fakeTextRecognizer{errs: []error{&valobj.ErrPlatform{Op: "text recognition", Code: 3}}}
	reader := NewTextReader(DefaultRules(), fake)

	_, err := reader.ReadLines(context.Background(), textTestPictures(1), testTime())
	require.Error(t, err)

	lines, err := reader.ReadLines(context.Background(), nil, testTime().Add(time.Second))

	require.NoError(t, err)
	assert.Empty(t, lines)
	assert.Len(t, fake.calls, 1)
}

func TestTextReaderNilRecognizerIsUnsupported(t *testing.T) {
	reader := NewTextReader(DefaultRules(), nil)

	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), testTime())

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, "text recognition", unsupported.Feature)
	assert.Nil(t, lines)
	assert.True(t, reader.PausedUntil().IsZero(), "nothing to leave alone")

	// Without pictures there is still nothing to ask.
	lines, err = reader.ReadLines(context.Background(), nil, testTime())

	require.NoError(t, err)
	assert.Empty(t, lines)
}

func TestTextReaderSlowRecognizerTimesOut(t *testing.T) {
	// A run that times out is an error that says so.
	fake := &fakeTextRecognizer{hang: true}
	reader := NewTextReader(textTestRules(), fake)
	now := testTime()

	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), now)

	var failed *valobj.ErrTextFailed

	require.ErrorAs(t, err, &failed)
	assert.True(t, failed.Timeout)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, "text recognition took too long", err.Error())
	assert.Nil(t, lines)
	assert.Len(t, fake.calls, 1)
	assert.Equal(t, now.Add(textTestPause()), reader.PausedUntil())
}

func TestTextReaderCallerGivingUpIsNoTimeout(t *testing.T) {
	// "The batch's own time ran out, not the caller's": a caller that
	// stops waiting did not find the recognizer slow.
	fake := &fakeTextRecognizer{hang: true}
	reader := NewTextReader(DefaultRules(), fake)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := reader.ReadLines(ctx, textTestPictures(1), testTime())

	var failed *valobj.ErrTextFailed

	require.ErrorAs(t, err, &failed)
	assert.False(t, failed.Timeout)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestTextReaderFailureKeepsItsCause(t *testing.T) {
	// A failing recognizer is an error that says why.
	cause := &valobj.ErrPlatform{Op: "text recognition", Code: 3}
	fake := &fakeTextRecognizer{errs: []error{cause}}
	reader := NewTextReader(DefaultRules(), fake)
	now := testTime()

	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), now)

	var failed *valobj.ErrTextFailed

	require.ErrorAs(t, err, &failed)
	assert.False(t, failed.Timeout)
	assert.Same(t, cause, failed.Err)

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, err, &platform)
	assert.Same(t, cause, platform)
	assert.Contains(t, err.Error(), cause.Error())
	assert.Nil(t, lines)
	// msct pauses after any failure, not only a timeout (TextReader's
	// doc comment).
	assert.Equal(t, now.Add(textTestPause()), reader.PausedUntil())
}

func TestTextReaderPausedAfterFailureWithoutAsking(t *testing.T) {
	fake := &fakeTextRecognizer{errs: []error{&valobj.ErrPlatform{Op: "text recognition", Code: 3}}}
	reader := NewTextReader(DefaultRules(), fake)
	now := testTime()
	until := now.Add(textTestPause())

	_, err := reader.ReadLines(context.Background(), textTestPictures(1), now)
	require.Error(t, err)
	require.Len(t, fake.calls, 1)

	waits := []time.Duration{0, time.Second, 30 * time.Second, textTestPause() - time.Nanosecond}

	for i := range waits {
		lines, err := reader.ReadLines(context.Background(), textTestPictures(2), now.Add(waits[i]))

		var paused *valobj.ErrTextPaused

		require.ErrorAs(t, err, &paused, "after %s", waits[i])
		assert.Equal(t, until, paused.Until, "after %s", waits[i])
		assert.Nil(t, lines)
	}

	assert.Len(t, fake.calls, 1, "the recognizer was left alone")
	assert.Equal(t, until, reader.PausedUntil(), "a refusal does not make the pause longer")

	// When the pause is over (the pause runs up to its end, so the moment
	// itself is past it) it is asked again.
	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), until)

	require.NoError(t, err)
	assert.Equal(t, []string{"", ""}, lines)
	assert.Len(t, fake.calls, 2)
}

func TestTextReaderHangThenRecover(t *testing.T) {
	// A hanging recognizer: one run at the timeout, none for the next
	// minute, then another try, and once a run works it is used as usual;
	// a fresh hang pauses it again.
	fake := &fakeTextRecognizer{hang: true}
	reader := NewTextReader(textTestRules(), fake)
	now := testTime()

	_, err := reader.ReadLines(context.Background(), textTestPictures(2), now)

	var failed *valobj.ErrTextFailed

	require.ErrorAs(t, err, &failed)
	require.True(t, failed.Timeout)
	require.Len(t, fake.calls, 1)

	for range 5 {
		now = now.Add(10 * time.Second)

		_, err = reader.ReadLines(context.Background(), textTestPictures(2), now)

		var paused *valobj.ErrTextPaused

		require.ErrorAs(t, err, &paused)
		assert.Equal(t, testTime().Add(textTestPause()), paused.Until)
	}

	assert.Len(t, fake.calls, 1, "1 run in 50 s")

	// 70 s after the hang: another try, which hangs again.
	now = now.Add(20 * time.Second)
	_, err = reader.ReadLines(context.Background(), textTestPictures(2), now)

	require.ErrorAs(t, err, &failed)
	assert.True(t, failed.Timeout)
	assert.Len(t, fake.calls, 2)
	assert.Equal(t, now.Add(textTestPause()), reader.PausedUntil(), "the pause counts from the new failure")

	// A run that works.
	fake.hang = false
	fake.answers = [][]string{nil, nil, {"12", "34"}}
	now = now.Add(61 * time.Second)

	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), now)

	require.NoError(t, err)
	assert.Equal(t, []string{"12", "34"}, lines)
	assert.Len(t, fake.calls, 3)

	// A fresh hang pauses it again.
	fake.hang = true
	now = now.Add(time.Second)

	_, err = reader.ReadLines(context.Background(), textTestPictures(2), now)

	require.ErrorAs(t, err, &failed)
	assert.Len(t, fake.calls, 4)

	_, err = reader.ReadLines(context.Background(), textTestPictures(2), now.Add(time.Second))

	var paused *valobj.ErrTextPaused

	require.ErrorAs(t, err, &paused)
	assert.Equal(t, now.Add(textTestPause()), paused.Until)
	assert.Len(t, fake.calls, 4)
}

func TestTextReaderWrongCountPauses(t *testing.T) {
	// Fewer texts than pictures is an error, not a guess.
	fake := &fakeTextRecognizer{answers: [][]string{{"only one"}, {"a", "b", "c"}, {"x", "y"}}}
	reader := NewTextReader(DefaultRules(), fake)
	now := testTime()

	lines, err := reader.ReadLines(context.Background(), textTestPictures(2), now)

	var count *valobj.ErrTextCount

	require.ErrorAs(t, err, &count)
	assert.Equal(t, 2, count.Want)
	assert.Equal(t, 1, count.Got)
	assert.Nil(t, lines)
	assert.Equal(t, now.Add(textTestPause()), reader.PausedUntil())

	_, err = reader.ReadLines(context.Background(), textTestPictures(2), now.Add(time.Second))

	var paused *valobj.ErrTextPaused

	require.ErrorAs(t, err, &paused)
	assert.Equal(t, now.Add(textTestPause()), paused.Until)
	assert.Len(t, fake.calls, 1)

	// More texts than pictures is as wrong.
	now = now.Add(textTestPause())
	lines, err = reader.ReadLines(context.Background(), textTestPictures(2), now)

	require.ErrorAs(t, err, &count)
	assert.Equal(t, 2, count.Want)
	assert.Equal(t, 3, count.Got)
	assert.Nil(t, lines)
	assert.Len(t, fake.calls, 2)

	// And the right number, after the pause, is an answer again.
	now = now.Add(textTestPause())
	lines, err = reader.ReadLines(context.Background(), textTestPictures(2), now)

	require.NoError(t, err)
	assert.Equal(t, []string{"x", "y"}, lines)
	assert.Len(t, fake.calls, 3)
}

func TestTextReaderPauseLengthComesFromTheRules(t *testing.T) {
	rules := DefaultRules()
	rules.Text.PauseSeconds = 2.5

	fake := &fakeTextRecognizer{errs: []error{&valobj.ErrPlatform{Op: "text recognition", Code: 3}}}
	reader := NewTextReader(rules, fake)
	now := testTime()

	_, err := reader.ReadLines(context.Background(), textTestPictures(1), now)
	require.Error(t, err)

	assert.Equal(t, now.Add(2500*time.Millisecond), reader.PausedUntil())

	_, err = reader.ReadLines(context.Background(), textTestPictures(1), now.Add(2400*time.Millisecond))

	var paused *valobj.ErrTextPaused

	require.ErrorAs(t, err, &paused)

	_, err = reader.ReadLines(context.Background(), textTestPictures(1), now.Add(2500*time.Millisecond))

	require.NoError(t, err)
	assert.Len(t, fake.calls, 2)
}
