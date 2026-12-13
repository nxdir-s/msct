package overlay

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// version is the Journal's count of changes to the log's lines in snap,
// zero before the first Snapshot.
func version(snap *valobj.Snapshot) uint64 {
	if snap == nil {
		return 0
	}

	return snap.Journal.Version
}

// loadEntries reads the log for the log panel. It is a read of the
// database, so it runs when the panel opens and when the Journal says the
// lines changed, never for a frame. When it fails the rows on screen stay
// and the panel says why.
func (u *ui) loadEntries(ctx context.Context) {
	u.logRead, u.logVersion = true, version(u.snap)
	u.stale = true

	entries, err := u.api.Entries(ctx)
	if err != nil {
		u.st.log.problem = "Could not read the log: " + err.Error() + ". Close the log and open it again to try once more."
		u.logger.WarnContext(ctx, "could not read the log", slog.String("err", err.Error()))

		return
	}

	u.st.log.problem = ""
	u.entries = entries
	u.fillLog()
}

// fillLog makes the table's rows from the log as last read. The row that
// was selected stays selected, with whatever is being typed into its note;
// when it is gone (renamed, merged, deleted) nothing is selected.
func (u *ui) fillLog() {
	log := &u.st.log
	u.stale = true

	key, had := logKey{}, false
	if line := log.line(); line != nil {
		key, had = line.key, true
	}

	log.year = u.now().Year()
	log.lines = logLines(u.entries, u.open, log.year)
	u.st.drawer = drawerRows(u.entries, u.now().Format("2006-01-02"))
	log.picked = false

	for i := range log.lines {
		if had && log.lines[i].key == key {
			log.sel, log.picked = i, true
		}
	}

	if had && !log.picked {
		u.unpick()
	}
}

// unpick leaves the log with no row selected.
func (u *ui) unpick() {
	log := &u.st.log

	log.picked, log.mode = false, logBrowse
	log.noteField.Blur()
	log.noteField.SetText("")
	log.noteWas = ""
	log.nameField.Blur()
	u.stale = true
}

// pickLine is a click on row i of the table: the row is selected and its
// note shown, and a party row opens or closes.
func (u *ui) pickLine(ctx context.Context, i int) {
	log := &u.st.log
	if i < 0 || i >= len(log.lines) {
		return
	}

	// The note of the row that is left is saved first.
	u.flushNote(ctx)

	if i >= len(log.lines) {
		return
	}

	key := log.lines[i].key
	same := log.picked && log.sel == i

	log.sel, log.picked, log.mode, log.said = i, true, logBrowse, ""
	log.nameField.Blur()
	u.stale = true

	if log.lines[i].merged {
		if u.open[key] {
			delete(u.open, key)
		} else {
			u.open[key] = true
		}

		u.fillLog()
	}

	if line := log.line(); line != nil && !same {
		log.noteField.Blur()
		log.noteField.SetText(oneLine(notesOf(line.entries)))
		log.noteWas = log.noteField.Text()
	}
}

// flushNote saves the note in the field when it is not what the row has:
// on every line the row stands for, and an empty one takes the note off.
// The note is saved at Enter, with its button, and when the field, the row
// or the panel is left.
func (u *ui) flushNote(ctx context.Context) {
	log := &u.st.log

	line := log.line()
	if line == nil {
		return
	}

	note := clipNote(cleanNote(log.noteField.Text()))
	if note == log.noteWas {
		return
	}

	ids := map[int64]bool{}

	for i := range line.entries {
		if err := u.api.SetNote(ctx, line.entries[i].ID, note); err != nil {
			u.complain(ctx, "Could not save the note.", err)

			return
		}

		ids[line.entries[i].ID] = true
	}

	// The rows on screen show it at once; the log is read again when the
	// Journal has written it.
	for i := range u.entries {
		if ids[u.entries[i].ID] {
			u.entries[i].Note = note
		}
	}

	log.noteWas = note
	u.fillLog()
	u.did()

	log.said = "Note saved."
	if len(note) == 0 {
		log.said = "Note removed."
	}
}

// commitNote is Enter in the note field or a click on its button.
func (u *ui) commitNote(ctx context.Context) {
	u.st.log.noteField.Blur()
	u.stale = true

	u.flushNote(ctx)
}

// copyLine puts the selected row on the clipboard as a line of text.
// CopyEntry puts one line there and takes the last one's place, so a party row gives
// its first line (the smallest party) and the panel says so.
func (u *ui) copyLine(ctx context.Context) {
	log := &u.st.log

	line := log.line()
	if line == nil || len(line.entries) == 0 {
		return
	}

	first := &line.entries[0]

	var err error

	u.onMain(func() { err = u.api.CopyEntry(ctx, first.ID) })

	if err != nil {
		u.complain(ctx, "Could not copy the line.", err)

		return
	}

	u.did()

	log.said = "Copied the line."
	if line.merged {
		log.said = "Copied the " + strconv.Itoa(first.Party) + "ppl line. Open the row and pick a party size to copy another."
	}
}

// startRename opens the field the selected row's map is renamed in, with
// the name of now in it.
func (u *ui) startRename() {
	log := &u.st.log

	line := log.line()
	if line == nil || len(line.entries) == 0 {
		return
	}

	log.mode, log.said = logRename, ""
	log.nameField.Blur()
	log.nameField.SetText(line.entries[0].Map)
	log.nameField.Focus()
	u.stale = true
}

// commitRename renames the selected row's map to what is in the field. A
// row's lines share their map, and the Journal renames every line of a
// map, so the first line's ID is enough. An empty name, or the name it
// has, changes nothing.
func (u *ui) commitRename(ctx context.Context) {
	log := &u.st.log
	log.nameField.Blur()
	log.mode = logBrowse
	u.stale = true

	line := log.line()
	if line == nil || len(line.entries) == 0 {
		return
	}

	name := strings.TrimSpace(log.nameField.Text())
	if len(name) == 0 || name == line.entries[0].Map {
		return
	}

	if err := u.api.RenameMap(ctx, line.entries[0].ID, name); err != nil {
		u.complain(ctx, "Could not rename the map.", err)

		return
	}

	u.did()
	log.said = "Renamed to " + name + "."
}

// deleteLines deletes every line the selected row stands for, after the
// question was answered.
func (u *ui) deleteLines(ctx context.Context) {
	log := &u.st.log
	log.mode = logBrowse
	u.stale = true

	line := log.line()
	if line == nil {
		return
	}

	ids := map[int64]bool{}

	for i := range line.entries {
		if err := u.api.DeleteEntry(ctx, line.entries[i].ID); err != nil {
			u.complain(ctx, "Could not delete the entry.", err)

			break
		}

		ids[line.entries[i].ID] = true
	}

	if len(ids) == 0 {
		return
	}

	// The rows go at once; the log is read again when the Journal has
	// deleted them.
	kept := u.entries[:0:0]

	for i := range u.entries {
		if !ids[u.entries[i].ID] {
			kept = append(kept, u.entries[i])
		}
	}

	failed := len(ids) != len(line.entries)

	u.entries = kept
	u.unpick()
	u.fillLog()

	if failed {
		return
	}

	u.did()

	log.said = "Deleted."
}

// leaveLog takes the keyboard from the log panel's fields: the note is
// saved, and a name being typed stays what it is until Rename is pressed.
func (u *ui) leaveLog(ctx context.Context) {
	log := &u.st.log

	if log.noteField.Focused() {
		log.noteField.Blur()
		u.stale = true
	}

	if log.nameField.Focused() {
		log.nameField.Blur()
		u.stale = true
	}

	if u.st.view == ViewLog {
		u.flushNote(ctx)
	}
}
