package overlay

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// newLogUnderTest is a ui over a fake API whose log holds entries, on a
// day of the tests' year, with the log panel open.
func newLogUnderTest(t *testing.T, entries []entity.Entry) *uiUnderTest {
	t.Helper()

	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.snap = hunting()
		api.entries = entries
	})
	x.u.now = func() time.Time { return time.Date(testYear, time.October, 1, 12, 0, 0, 0, time.UTC) }

	x.click(idSettings)
	x.click(idLog)
	require.Equal(t, ViewLog, x.u.st.view)

	return x
}

// changed tells the ui that the Journal changed the log's lines.
func (x *uiUnderTest) changed() {
	snap := *x.api.snap
	snap.Journal.Version++
	x.api.snap = &snap

	x.idle()
}

// retype empties the field called id and types text into it.
func (x *uiUnderTest) retype(id, text string) {
	x.t.Helper()

	x.click(id)
	x.d.Key(kit.KeyEnd)

	field := x.u.field(id)
	require.NotNil(x.t, field)

	for range len([]rune(field.Text())) {
		x.d.Key(kit.KeyBackspace)
	}

	x.d.Type(text)
}

// rows is the table's rows as the scene shows them.
func (x *uiUnderTest) rows() []kit.Row {
	x.t.Helper()

	require.Len(x.t, x.u.scene.Lists, 1)

	return x.u.scene.Lists[0].Rows
}

func (x *uiUnderTest) words() string {
	return strings.Join(labelTexts(x.u.scene), " | ")
}

// The log is read when its panel opens and when the Journal says its lines
// changed, never for a frame; a read that fails keeps the rows and says so.
// The card reads it too, for its tab and its drawer.
func TestUILogIsReadWhenItChanged(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.snap = hunting()
		api.entries = partyEntries()
	})

	x.idle()
	assert.Equal(t, 1, x.api.reads, "the card's tab counts today's maps")
	x.idle()
	assert.Equal(t, 1, x.api.reads, "a tick reads nothing")

	x.changed()
	assert.Equal(t, 2, x.api.reads, "the Journal wrote a line")

	x.click(idDrawer)
	x.click(idLog)
	assert.Equal(t, ViewLog, x.u.st.view)
	assert.Equal(t, 3, x.api.reads)
	assert.Len(t, x.rows(), 2)
	x.api.calls = nil

	x.idle()
	x.idle()
	assert.Equal(t, 3, x.api.reads, "a tick reads nothing")

	// Another Snapshot of the same log reads nothing either.
	later := *x.api.snap
	later.Elapsed += time.Second
	later.LogStatus = "Next log in 4:11 of non-stop EXP gain"
	x.api.snap = &later
	x.idle()
	assert.Equal(t, 3, x.api.reads)
	assert.Contains(t, x.words(), "Next log in 4:11")

	// The Journal wrote a line: read again.
	x.api.entries = append([]entity.Entry{{ID: 9, Date: "2026-10-01", Map: "Lantern Marsh", Level: 58, Job: "Bandit", Party: 1, Exp: 5000, Seconds: 300}},
		partyEntries()...)
	x.changed()
	assert.Equal(t, 4, x.api.reads)
	require.Len(t, x.rows(), 3)
	assert.Equal(t, "Lantern Marsh", x.rows()[0].Cells[1])

	// A read that fails: the rows stay, the panel says why, and it is not
	// tried again every tick.
	x.api.entriesErr = &valobj.ErrPlatform{Op: "read the log"}
	x.changed()
	assert.Equal(t, 5, x.api.reads)
	assert.Len(t, x.rows(), 3)
	assert.Contains(t, x.words(), "Could not read the log: ")
	assert.Contains(t, x.u.st.log.problem, x.api.entriesErr.Error())

	x.idle()
	assert.Equal(t, 5, x.api.reads)

	// Opened again, from the settings this time, it is read again.
	x.api.entriesErr = nil
	x.click(idDone)
	x.click(idSettings)
	x.click(idLog)
	assert.Equal(t, 6, x.api.reads)
	assert.Equal(t, "", x.u.st.log.problem)
	assert.NotContains(t, x.words(), "Could not read the log")
	assert.Empty(t, x.api.calls, "reading writes nothing")
}

// An empty log says how to fill it.
func TestUILogEmpty(t *testing.T) {
	x := newLogUnderTest(t, nil)

	assert.Empty(t, x.u.scene.Lists)
	assert.Contains(t, x.words(), textNoLogs)
	assert.ElementsMatch(t, []string{idDone, idSaveLog}, x.d.IDs())

	x.d.Key(kit.KeyEscape)
	assert.Equal(t, ViewCard, x.u.st.view)
}

// A click on a line selects it and shows its note; the note is saved at
// Enter, with its button, and when the line or the panel is left.
func TestUILogNotes(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	assert.NotContains(t, x.d.IDs(), idNote, "nothing is selected yet")

	x.click("row:1")
	assert.True(t, x.rows()[1].Selected)
	assert.Equal(t, "Quiet in the morning.", x.u.st.log.noteField.Text())
	assert.Contains(t, x.words(), "Note for Sep 29 · Mushroom Meadow II (kept on this computer only)")
	assert.Contains(t, x.words(), "measured over 25 min")
	assert.Equal(t, noteMax, x.u.st.log.noteField.Max)

	// Typed and Enter.
	x.click(idNote)
	x.d.Key(kit.KeyEnd)
	x.d.Type(" Busy at night.")
	assert.Empty(t, x.api.notes, "typing saves nothing")

	x.d.Key(kit.KeyEnter)
	assert.Equal(t, []noted{{4, "Quiet in the morning. Busy at night."}}, x.api.notes)
	assert.Contains(t, x.words(), "Note saved.")
	assert.False(t, x.u.st.log.noteField.Focused())

	// Enter again, or the button, with nothing changed saves nothing.
	x.click(idNoteSave)
	assert.Len(t, x.api.notes, 1)

	// Escape takes the typing back.
	x.click(idNote)
	x.d.Type("zzz")
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, "Quiet in the morning. Busy at night.", x.u.st.log.noteField.Text())
	assert.Equal(t, ViewLog, x.u.st.view)
	x.click(idNoteSave)
	assert.Len(t, x.api.notes, 1)

	// An empty note takes it off, and the mark goes at once.
	assert.Equal(t, "✎", x.rows()[1].Cells[9])
	x.retype(idNote, "   ")
	x.click(idNoteSave)
	assert.Equal(t, noted{4, ""}, x.api.notes[1])
	assert.Equal(t, "", x.rows()[1].Cells[9])
	assert.Contains(t, x.words(), "Note removed.")

	// A party row's note goes on every one of its lines.
	x.click("row:0")
	assert.Equal(t, "Two of us, both on the lower floor.", x.u.st.log.noteField.Text())
	x.retype(idNote, "The whole party on the top floor")
	x.click(idNoteSave)
	assert.Equal(t, []noted{{2, "The whole party on the top floor"}, {3, "The whole party on the top floor"}, {1, "The whole party on the top floor"}},
		x.api.notes[2:])

	// Left unsaved for another line: saved first, on the line it was
	// typed for.
	x.retype(idNote, "left in a hurry")
	x.click("row:4")
	require.Len(t, x.api.notes, 8)
	assert.Equal(t, noted{2, "left in a hurry"}, x.api.notes[5])
	assert.True(t, x.rows()[4].Selected)
	assert.Equal(t, "", x.u.st.log.noteField.Text(), "the solo line's note was taken off above")

	// Left unsaved for the card: saved too.
	x.retype(idNote, "see you tomorrow")
	x.click(idDone)
	assert.Equal(t, ViewCard, x.u.st.view)
	assert.Equal(t, noted{4, "see you tomorrow"}, x.api.notes[8])

	// A note is cut at the most it may hold.
	x.click(idSettings)
	x.click(idLog)
	x.click("row:4")
	x.retype(idNote, strings.Repeat("n", noteMax+200))
	x.d.Key(kit.KeyEnter)
	assert.Len(t, x.api.notes[len(x.api.notes)-1].text, noteMax)

	// A save the engine refuses is said, and the note counts as unsaved.
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.retype(idNote, "not this time")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, "Could not save the note.", x.u.st.notice)
	assert.Contains(t, x.words(), "Could not save the note.")

	x.api.err = nil
	x.click(idNoteSave)
	assert.Equal(t, noted{4, "not this time"}, x.api.notes[len(x.api.notes)-1])
	assert.Equal(t, "", x.u.st.notice)
}

// A click on a party row opens it, a row for each party size, and another
// closes it.
func TestUILogPartyRowOpensAndCloses(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	require.Len(t, x.rows(), 2)
	assert.Equal(t, "2–4ppl ▸", x.rows()[0].Cells[4])

	x.click("row:0")
	require.Len(t, x.rows(), 5)
	assert.Equal(t, "2–4ppl ▾", x.rows()[0].Cells[4])
	assert.True(t, x.rows()[0].Selected)
	assert.Equal(t, []string{"2ppl", "3ppl", "4ppl"}, []string{x.rows()[1].Cells[4], x.rows()[2].Cells[4], x.rows()[3].Cells[4]})
	assert.Contains(t, x.words(), "Click it to hide each party size.")

	// What is being typed into its note stays through the click.
	x.click(idNote)
	x.d.Key(kit.KeyEnd)
	x.d.Type(" More.")

	x.click("row:0")
	require.Len(t, x.rows(), 2)
	assert.True(t, x.rows()[0].Selected)
	assert.Equal(t, "Two of us, both on the lower floor. More.", x.u.st.log.noteField.Text())
	assert.Contains(t, x.words(), "Click it to see each party size.")

	// It stays open over a read of the log, and over closing the panel.
	x.click("row:0")
	x.changed()
	assert.Len(t, x.rows(), 5)

	x.click(idDone)
	x.click(idSettings)
	x.click(idLog)
	assert.Len(t, x.rows(), 5)
	assert.False(t, x.rows()[0].Selected, "the panel opens with nothing selected")

	// One party size can be selected by itself.
	x.click("row:2")
	assert.True(t, x.rows()[2].Selected)
	assert.Contains(t, x.words(), "Note for Sep 30 · Windy Ridge · 3ppl")
}

// Rename: a field with the map's name; Enter or the button renames through
// the first line of the row.
func TestUILogRename(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	x.click("row:1")
	x.click(idRename)

	assert.Equal(t, logRename, x.u.st.log.mode)
	assert.True(t, x.u.st.log.nameField.Focused())
	assert.Equal(t, "Mushroom Meadow II", x.u.st.log.nameField.Text())
	assert.NotContains(t, x.d.IDs(), idNote)

	x.d.Type(" East")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, []noted{{4, "Mushroom Meadow II East"}}, x.api.renames)
	assert.Equal(t, logBrowse, x.u.st.log.mode)
	assert.Contains(t, x.words(), "Renamed to Mushroom Meadow II East.")

	// The Journal renamed it: the line, read again, is still the selected
	// one.
	x.api.entries[3].Map = "Mushroom Meadow II East"
	x.changed()
	assert.True(t, x.rows()[1].Selected)
	assert.Equal(t, "Mushroom Meadow II East", x.rows()[1].Cells[1])

	// The same name, or none, renames nothing.
	x.click(idRename)
	x.click(idRenameOK)
	assert.Len(t, x.api.renames, 1)

	x.retypeName("   ")
	x.click(idRenameOK)
	assert.Len(t, x.api.renames, 1)

	// Cancel, and Escape twice (out of the field, then out of the
	// rename), leave the log open and the name alone.
	x.click(idRename)
	x.d.Type("zzz")
	x.click(idCancel)
	assert.Equal(t, logBrowse, x.u.st.log.mode)

	x.click(idRename)
	x.d.Type("zzz")
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, logBrowse, x.u.st.log.mode)
	assert.Equal(t, ViewLog, x.u.st.view)
	assert.Len(t, x.api.renames, 1)

	// With the field left by a click on Rename, its text is what counts.
	x.click(idRename)
	x.d.Type(" Lower")
	x.click(idRenameOK)
	assert.Equal(t, noted{4, "Mushroom Meadow II East Lower"}, x.api.renames[1])

	// A party row: one call, with its first line.
	x.click("row:0")
	x.click(idRename)
	x.d.Type(" Summit")
	x.d.Key(kit.KeyEnter)
	require.Len(t, x.api.renames, 3)
	assert.Equal(t, noted{2, "Windy Ridge Summit"}, x.api.renames[2])

	// A rename the engine refuses is said.
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.click(idRename)
	x.d.Type("!")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, "Could not rename the map.", x.u.st.notice)
}

// retypeName empties the map's name and types text, with the rename open.
func (x *uiUnderTest) retypeName(text string) {
	x.t.Helper()

	x.click(idRename)
	x.retype(idMapName, text)
}

// Copy goes to the main thread, as the clipboard needs, with the row's
// first line.
func TestUILogCopy(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	x.click("row:1")
	x.click(idCopy)
	assert.Equal(t, []int64{4}, x.api.copied)
	assert.Equal(t, 1, x.mains)
	assert.Contains(t, x.words(), "Copied the line.")

	// A party row: its first line, the smallest party, and the panel
	// says which.
	x.click("row:0")
	x.click(idCopy)
	assert.Equal(t, []int64{4, 2}, x.api.copied)
	assert.Equal(t, 2, x.mains)
	assert.Contains(t, x.words(), "Copied the 2ppl line.")

	// One party size by itself.
	x.click("row:3")
	x.click(idCopy)
	assert.Equal(t, []int64{4, 2, 1}, x.api.copied)

	x.api.err = &valobj.ErrNoEntry{}
	x.click(idCopy)
	assert.Equal(t, "Could not copy the line.", x.u.st.notice)
}

// Delete asks first; only the answer deletes, and a party row's lines all
// go after the one answer.
func TestUILogDeleteAsksFirst(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	x.click("row:1")
	x.click(idDelete)
	assert.Empty(t, x.api.deleted, "the first click only asks")
	assert.Equal(t, logDelete, x.u.st.log.mode)
	assert.Contains(t, x.words(), "Delete this log entry? The note on it will be deleted too.")
	assert.NotContains(t, x.d.IDs(), idDelete)

	x.click(idCancel)
	assert.Empty(t, x.api.deleted)
	assert.Equal(t, logBrowse, x.u.st.log.mode)

	// Escape is a no as well, and stays in the log.
	x.click(idDelete)
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, logBrowse, x.u.st.log.mode)
	assert.Equal(t, ViewLog, x.u.st.view)
	assert.Empty(t, x.api.deleted)

	// Another line clicked while the question stands: no answer either.
	x.click(idDelete)
	x.click("row:1")
	assert.Equal(t, logBrowse, x.u.st.log.mode)
	assert.Empty(t, x.api.deleted)

	x.click(idDelete)
	x.click(idDeleteOK)
	assert.Equal(t, []int64{4}, x.api.deleted)
	require.Len(t, x.rows(), 1, "the row goes at once")
	assert.False(t, x.rows()[0].Selected)
	assert.Contains(t, x.words(), "Deleted.")

	// The party row: every party size, after one answer.
	x.click("row:0")
	x.click(idDelete)
	assert.Contains(t, x.words(), "Delete these 3 log entries?")
	x.click(idDeleteOK)
	assert.Equal(t, []int64{4, 2, 3, 1}, x.api.deleted)
	assert.Empty(t, x.u.scene.Lists)
	assert.Contains(t, x.words(), textNoLogs)

	// A delete the engine refuses is said and the line stays.
	y := newLogUnderTest(t, partyEntries())
	y.api.err = &valobj.ErrPlatform{Op: "stopped"}
	y.click("row:1")
	y.click(idDelete)
	y.click(idDeleteOK)
	assert.Equal(t, "Could not delete the entry.", y.u.st.notice)
	assert.Len(t, y.rows(), 2)
}

// The selected line stays selected when the log is read again, with what
// is being typed; when it is gone nothing is selected.
func TestUILogSelectionOverAReload(t *testing.T) {
	x := newLogUnderTest(t, partyEntries())

	x.click("row:1")
	x.click(idNote)
	x.d.Key(kit.KeyEnd)
	x.d.Type(" Typing")

	// A new line lands on top: the selected one moves down with its text.
	x.api.entries = append([]entity.Entry{{ID: 9, Date: "2026-10-01", Map: "Lantern Marsh", Level: 58, Party: 1, Exp: 5000, Seconds: 300}},
		partyEntries()...)
	x.changed()

	require.Len(t, x.rows(), 3)
	assert.True(t, x.rows()[2].Selected)
	assert.False(t, x.rows()[1].Selected)
	assert.Equal(t, "Quiet in the morning. Typing", x.u.st.log.noteField.Text())
	assert.True(t, x.u.st.log.noteField.Focused())
	assert.Empty(t, x.api.notes)

	// The line is gone (deleted, or merged into another by a rename).
	x.api.entries = partyEntries()[:3]
	x.changed()

	require.Len(t, x.rows(), 1)
	assert.False(t, x.rows()[0].Selected)
	assert.False(t, x.u.st.log.picked)
	assert.NotContains(t, x.d.IDs(), idNote)
	assert.Empty(t, x.api.notes, "a note for a line that is gone is not saved")
}

// The wheel scrolls a log longer than its table.
func TestUILogScrolls(t *testing.T) {
	x := newLogUnderTest(t, someEntries(40))

	require.Len(t, x.rows(), 40)
	assert.Equal(t, 0.0, x.u.scene.Lists[0].Offset)

	x.d.Scroll(-3)
	assert.Equal(t, 3*wheelStep, x.u.scene.Lists[0].Offset)

	x.d.Scroll(-1000)
	assert.Equal(t, 32*logRowH, x.u.scene.Lists[0].Offset)

	// A row at the end can be clicked now, one at the start no longer.
	x.click("row:39")
	assert.True(t, x.rows()[39].Selected)
	assert.False(t, x.d.Click("row:0"))

	x.d.Scroll(1000)
	assert.Equal(t, 0.0, x.u.scene.Lists[0].Offset)

	// At another Size the offset is still in points at 100%.
	x.u.st.settings.UIScale = 200
	x.u.layout()
	x.d.Scroll(-1000)
	assert.InDelta(t, 2*32*logRowH, x.u.scene.Lists[0].Offset, 0.01)
}

// The two switches send the opposite of what the Snapshot says, from the
// settings, and show what the next Snapshot says.
func TestUISwitches(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.snap = hunting() })
	x.click(idSettings)

	x.click(idNoReset)
	assert.Equal(t, []string{"no-reset"}, x.api.calls)
	assert.Equal(t, []bool{true}, x.api.switches)
	assert.False(t, toggleByID(t, x.u.scene, idNoReset).On, "the switch shows what the session says, not what was asked")

	on := hunting()
	on.NoReset = true
	x.api.snap = on
	x.idle()
	assert.True(t, toggleByID(t, x.u.scene, idNoReset).On)

	x.click(idNoReset)
	assert.Equal(t, []bool{true, false}, x.api.switches)

	x.click(idLogRun)
	assert.Equal(t, []string{"no-reset", "no-reset", "log-run"}, x.api.calls)
	assert.Equal(t, []bool{true, false, false}, x.api.switches)

	off := hunting()
	off.LogRun, off.NoReset = false, true
	x.api.snap = off
	x.idle()
	assert.False(t, toggleByID(t, x.u.scene, idLogRun).On)

	x.click(idLogRun)
	assert.Equal(t, []bool{true, false, false, true}, x.api.switches)

	// Again from the next Snapshot.
	assert.True(t, toggleByID(t, x.u.scene, idNoReset).On)
	x.click(idNoReset)
	assert.Equal(t, []bool{true, false, false, true, false}, x.api.switches)
	assert.Empty(t, x.api.saved, "No Reset is the session's, not a stored setting")

	// A switch the engine refuses is said.
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.click(idNoReset)
	assert.Equal(t, "Could not switch No Reset.", x.u.st.notice)
}

// A click into a field that shows the start of a long text puts the caret
// where the click was, not where the text's end would be.
func TestUIClickIntoALongNote(t *testing.T) {
	entries := partyEntries()
	entries[3].Note = strings.Repeat("A long note that does not fit the field. ", 20)

	x := newLogUnderTest(t, entries)
	x.click("row:1")

	target, ok := x.u.scene.Find(idNote)
	require.True(t, ok)

	at := kit.Point{X: target.Rect.X + 12, Y: target.Rect.Y + target.Rect.H/2}
	x.u.Step(context.Background(), Input{Cursor: at, Pressed: true})
	x.u.Step(context.Background(), Input{Cursor: at})

	field := &x.u.st.log.noteField
	assert.True(t, field.Focused())
	assert.LessOrEqual(t, field.Caret(), 2, "the caret is at the start, where the click was")

	// The caret stays inside the field however far the typing goes.
	x.d.Key(kit.KeyEnd)
	x.d.Type(" and more")

	shown := x.u.scene.Fields[0]
	assert.LessOrEqual(t, shown.CaretX(x.u.fonts), shown.Rect.Right())
	assert.GreaterOrEqual(t, shown.CaretX(x.u.fonts), shown.Rect.X)
}

// "Save to log" in the full log: at the right of the head's first row,
// whether or not where the log would file is known, never over the status
// under it; a save's note said under the status.
func TestLogPanelSaveButton(t *testing.T) {
	fonts := testFonts(t)

	unknown := hunting()
	unknown.LogWhere = ""

	long := hunting()
	long.LogWhere = strings.Repeat("A very long map name · ", 12)

	snaps := []*valobj.Snapshot{hunting(), unknown, long}

	for i := range snaps {
		scene := logScene(t, snaps[i], logOf(someEntries(3), nil))
		checkScene(t, fonts, scene)

		save := buttonByID(t, scene, idSaveLog)
		assert.Equal(t, textSaveLog, save.Text)
		assert.Equal(t, kit.ButtonSecondary, save.Kind)
		assert.InDelta(t, logW-side, save.Rect.Right(), 0.01, "at the right")
		assert.InDelta(t, headH, save.Rect.Y, 0.01, "on the first row")

		status := labelWith(t, scene, "Next log in")
		assert.GreaterOrEqual(t, status.Rect.Y, save.Rect.Bottom(), "the status under the button")

		if len(snaps[i].LogWhere) != 0 {
			where := labelWith(t, scene, snaps[i].LogWhere[:10])
			assert.Less(t, where.Rect.Right(), save.Rect.X, "the place cut short of the button")
		}
	}

	noted := hunting()
	noted.Journal.Note = "Less than a minute of EXP gain: too short to save."
	scene := logScene(t, noted, logOf(nil, nil))
	checkScene(t, fonts, scene)

	note := labelWith(t, scene, "too short to save")
	assert.Greater(t, note.Rect.Y, labelWith(t, scene, "Next log in").Rect.Y, "under the status")
}

// A click on "Save to log", in the drawer and in the full log, asks the
// API; one it refuses is said.
func TestUISaveLog(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.settings.LogOpen = true })

	x.click(idSaveLog)
	assert.Equal(t, []string{"save-log"}, x.api.calls)

	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.click(idSaveLog)
	assert.Equal(t, "Could not save to the log.", x.u.st.notice)

	log := newLogUnderTest(t, someEntries(2))
	log.click(idSaveLog)
	assert.Equal(t, []string{"save-log"}, log.api.calls)
}
