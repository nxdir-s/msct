package domain

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// journalBackupKey is the setting that remembers the day of the last
// backup, so the log is copied once a day whatever is restarted.
const journalBackupKey string = "journal.backup_day"

// Journal keeps the farming log: EXP per hour, by map and level. A line is
// added every Rules.Journal.BlockSeconds of non-stop EXP gain. The clock
// starts at a gain and starts over when no EXP comes in for the session's
// gap, when the map changes or when the party size does, so only solid
// stretches of farming are logged. With No Reset on a map change does not
// stop the clock: the stretch is then logged under every map it covered
// ("Map A/Map B"). Stretches with the same day, map, level, class and party
// add up in one line. Nothing is shared: msct sends nothing anywhere.
//
// The lines live in a database (ports.Database), a rename and the joining of
// lines it leads to happen in one transaction, the stretch going on is
// written when msct stops (Flush) if it is long enough to say something, and
// a write that fails loses nothing: the stretch is kept and tried again.
//
// Before the first write of a day the database is copied (Database.Backup,
// which keeps the last few).
//
// Time is never asked for: it arrives as now. Journal holds state and
// belongs to the engine goroutine. It implements ports.Journal.
type Journal struct {
	rules    JournalRules
	database ports.Database

	// started is true while a stretch is being timed: from start, with
	// lastGain the last EXP gain in it and blockExp the EXP since start
	// (the gain that started the clock is not counted).
	started  bool
	start    time.Time
	lastGain time.Time
	blockExp int64
	// blockMap is the map the stretch is on, blockMaps every map it
	// covered and blockReads their names as read.
	blockMap   string
	blockMaps  []string
	blockReads []string
	// blockParty is the party size the stretch began with.
	blockParty int
	partySet   bool
	// meso0 is the look at the mesos box the stretch's mesos start at: the
	// one that ended the previous stretch of the same run, however old, or
	// else the first look no more than MesoStartSeconds before the stretch
	// began.
	meso0    valobj.LogMesos
	hasMeso0 bool
	// pot0 is the potions used as the stretch began, while they are
	// counted.
	pot0    valobj.LogPotions
	hasPot0 bool
	// star0 is the throwing stars look the stretch's stars start at, while
	// they are counted: as the mesos, the one that ended the previous
	// stretch of the same run, however old, or else the first look no more
	// than MesoStartSeconds before the stretch began.
	star0    valobj.LogStars
	hasStar0 bool
	// estimated: some of the stretch's EXP was estimated from a % alone.
	estimated bool
	// chainStart is when the unbroken run of stretches the open one belongs
	// to began: the start of its first stretch, kept when a line is written
	// and the next stretch starts. chainLogged is true once a line of the
	// run was written.
	chainStart  time.Time
	chainLogged bool

	// last is the last feed taken in, which Flush files the open stretch
	// under.
	last valobj.LogFeed

	loggedAt time.Time
	logged   bool
	version  uint64
	// problem is the sentence about the last write that failed, empty
	// while writing works, and retryAt when it may be tried again.
	problem string
	retryAt time.Time
	// note is what came of the last Save, said until noteAt plus
	// Rules.Journal.SaveNoteSeconds. ResetClock leaves it.
	note   string
	noteAt time.Time

	// names is the maps the log has lines for and aliases the renames,
	// read from the database once and kept up to date; loaded says they
	// were.
	names   map[string]bool
	aliases map[string]string
	loaded  bool
	// backupDay is the day the database was last copied, as far as this
	// run knows.
	backupDay string
}

// NewJournal builds the journal from rules.Journal over the database.
func NewJournal(rules Rules, database ports.Database) *Journal {
	return &Journal{rules: rules.Journal, database: database}
}

// ResetClock drops the open stretch: nothing from before is logged. What
// the last Save said is still said.
func (j *Journal) ResetClock() {
	j.started, j.start, j.lastGain = false, time.Time{}, time.Time{}
	j.chainStart, j.chainLogged = time.Time{}, false
	j.blockExp, j.blockMap, j.blockMaps, j.blockReads = 0, "", nil, nil
	j.blockParty, j.partySet = 0, false
	j.meso0, j.hasMeso0 = valobj.LogMesos{}, false
	j.pot0, j.hasPot0 = valobj.LogPotions{}, false
	j.star0, j.hasStar0 = valobj.LogStars{}, false
	j.estimated = false
	// A stretch that could not be written is gone with the rest: there is
	// nothing left to say about it.
	j.retryAt, j.problem = time.Time{}, ""
}

// gain counts EXP that just came in. The first gain starts the clock and is
// not counted itself; a negative amount is a misread taken back.
func (j *Journal) gain(now time.Time, amount int64) {
	switch {
	case amount > 0 && !j.started:
		j.started, j.start, j.blockExp = true, now, 0
		j.lastGain, j.chainStart, j.chainLogged = now, now, false
	case amount > 0:
		j.blockExp += amount
		j.lastGain = now
	case j.started:
		j.blockExp += amount
	}
}

// Tick takes in the Snapshot the session made after one look: the EXP the
// look counted, then, while the session counts, is logged and is not in a
// town, the stretch's clock. It writes a line when a stretch is complete.
// The error is a write that failed: the stretch is kept and written at a
// later tick.
func (j *Journal) Tick(ctx context.Context, s valobj.Snapshot, now time.Time) error {
	feed := s.Log
	j.last = feed

	if feed.Gain != 0 {
		j.gain(now, feed.Gain)
	}

	if !feed.Running || feed.Skip || feed.Town {
		return nil
	}

	return j.tick(ctx, &feed, now)
}

// tick is the stretch's clock.
func (j *Journal) tick(ctx context.Context, feed *valobj.LogFeed, now time.Time) error {
	if !j.started {
		return nil
	}

	if feed.Estimated {
		j.estimated = true
	}

	if now.Sub(j.lastGain).Seconds() > feed.GapSeconds {
		// No EXP for too long: start over.
		j.ResetClock()

		return nil
	}

	if len(feed.Map) != 0 {
		if len(j.blockMap) != 0 && feed.Map != j.blockMap && !feed.NoReset {
			// Changed maps: start over.
			j.ResetClock()

			return nil
		}

		j.blockMap = feed.Map

		if !containsString(j.blockMaps, feed.Map) {
			read := feed.MapRead
			if len(read) == 0 {
				read = feed.Map
			}

			j.blockMaps, j.blockReads = append(j.blockMaps, feed.Map), append(j.blockReads, read)
		}
	}

	if j.partySet && soloParty(feed.Party) != soloParty(j.blockParty) {
		// The party size changed: start over.
		j.ResetClock()

		return nil
	}

	j.blockParty, j.partySet = feed.Party, true

	if j.hasMeso0 && j.meso0.Epoch != feed.Mesos.Epoch {
		// The mesos were reset since: that look says nothing any more.
		j.hasMeso0 = false
	}

	if !j.hasMeso0 && feed.Mesos.Known && feed.Mesos.SeenAt.Sub(j.start).Seconds() >= -j.rules.MesoStartSeconds {
		// The mesos as the stretch began.
		j.meso0, j.hasMeso0 = feed.Mesos, true
	}

	if !j.hasPot0 && feed.Potions.Counted {
		// The potions used as the stretch began.
		j.pot0, j.hasPot0 = feed.Potions, true
	}

	if j.hasStar0 && (!feed.Stars.Counted || j.star0.Epoch != feed.Stars.Epoch) {
		// Reset or switched since: that look says nothing any more.
		j.hasStar0 = false
	}

	if !j.hasStar0 && feed.Stars.Counted && feed.Stars.Known && feed.Stars.SeenAt.Sub(j.start).Seconds() >= -j.rules.MesoStartSeconds {
		// The stars as the stretch began.
		j.star0, j.hasStar0 = feed.Stars, true
	}

	// Hidden: the map may have changed, so nothing is saved yet.
	if feed.Hidden || now.Sub(j.start).Seconds() < j.rules.BlockSeconds {
		return nil
	}

	if j.blockExp <= 0 {
		// Nothing gained after all.
		j.start, j.blockExp = now, 0

		return nil
	}

	return j.write(ctx, feed, now)
}

// write files the stretch as it stands and starts the next one at now. A
// write that fails keeps the stretch as it is and is tried again after
// Rules.Journal.RetrySeconds.
func (j *Journal) write(ctx context.Context, feed *valobj.LogFeed, now time.Time) error {
	if now.Before(j.retryAt) {
		return nil
	}

	backupErr := j.backUp(ctx, now)

	var mesos int64

	mesoSeconds := 0.0

	if j.hasMeso0 && feed.Mesos.Known && feed.Mesos.Epoch == j.meso0.Epoch && feed.Mesos.SeenAt.After(j.meso0.SeenAt) {
		mesos, mesoSeconds = feed.Mesos.Gained-j.meso0.Gained, feed.Mesos.SeenAt.Sub(j.meso0.SeenAt).Seconds()
	}

	name, read := j.blockMap, feed.MapRead

	switch {
	case len(j.blockMaps) > 1:
		name, read = j.mapsLabel(j.blockMaps), j.mapsLabel(j.blockReads)
	case len(j.blockMaps) == 1 && feed.Map != j.blockMap:
		// Written at the stop, after the character left: what the last
		// look read is another map's name. The stretch's own is the one
		// read when it came to its map.
		read = j.blockReads[0]
	case len(name) == 0:
		name = UnknownMap
	}

	if len(read) == 0 {
		read = name
	}

	stretch := entity.Entry{
		Date:         now.Format(time.DateOnly),
		Map:          name,
		MapRead:      read,
		Level:        feed.Level,
		Job:          feed.Job,
		Party:        feed.Party,
		Exp:          j.blockExp,
		Seconds:      now.Sub(j.start).Seconds(),
		Estimated:    j.estimated,
		Mesos:        mesos,
		MesosSeconds: mesoSeconds,
		Updated:      now,
	}

	if j.hasPot0 && feed.Potions.Counted {
		// What the stretch's potions cost, over all of its time.
		stretch.PotionCost = max(0, feed.Potions.Cost-j.pot0.Cost)
		stretch.Potions = usedSince(j.pot0.Used, feed.Potions.Used)
		stretch.PotionSeconds = stretch.Seconds
	}

	if s := &feed.Stars; j.hasStar0 && s.Counted && s.Known && s.Epoch == j.star0.Epoch && s.SeenAt.After(j.star0.SeenAt) {
		// The stars thrown between the first look and the last, over the
		// time between them.
		stretch.Stars = max(0, s.Used-j.star0.Used)
		stretch.StarSeconds = s.SeenAt.Sub(j.star0.SeenAt).Seconds()
	}

	if err := j.add(ctx, &stretch); err != nil {
		j.problem = "The log can't be saved right now. Your last stretch is kept and saved when it can be."
		j.retryAt = now.Add(time.Duration(j.rules.RetrySeconds * float64(time.Second)))

		return err
	}

	j.problem, j.retryAt = "", time.Time{}
	j.loggedAt, j.logged = now, true
	j.chainLogged = true
	j.version++

	if j.loaded && !strings.Contains(name, MapsJoin) {
		j.names[name] = true
	}

	// The next stretch starts now.
	j.start, j.blockExp, j.estimated = now, 0, false
	j.blockMaps, j.blockReads = nil, nil

	if len(j.blockMap) != 0 {
		last := feed.MapRead
		if len(last) == 0 {
			last = j.blockMap
		}

		j.blockMaps, j.blockReads = []string{j.blockMap}, []string{last}
	}

	// The last looks start the next stretch, however old: what is earned
	// or thrown while the inventory is closed lands in the stretch where
	// it is next read. Only within the run: a look tick turned down, from
	// before the run, is never carried in.
	j.meso0 = feed.Mesos
	j.hasMeso0 = j.hasMeso0 && feed.Mesos.Known
	j.pot0, j.hasPot0 = feed.Potions, feed.Potions.Counted
	j.star0 = feed.Stars
	j.hasStar0 = j.hasStar0 && feed.Stars.Counted && feed.Stars.Known

	return backupErr
}

// add puts one stretch into the log: onto the line with its day, map, level,
// party and class when there is one, as a new line otherwise.
func (j *Journal) add(ctx context.Context, stretch *entity.Entry) error {
	entries, err := j.database.Entries(ctx)
	if err != nil {
		return err
	}

	for i := range entries {
		e := &entries[i]

		if entryKey(e) != entryKey(stretch) {
			continue
		}

		e.Exp += stretch.Exp
		e.Seconds += stretch.Seconds
		e.Mesos += stretch.Mesos
		e.MesosSeconds += stretch.MesosSeconds
		// The time potions were counted over is only the counted
		// stretches'.
		e.PotionCost += stretch.PotionCost
		e.PotionSeconds += stretch.PotionSeconds
		e.Stars += stretch.Stars
		e.StarSeconds += stretch.StarSeconds

		for item, count := range stretch.Potions {
			if e.Potions == nil {
				e.Potions = make(map[string]int, len(stretch.Potions))
			}

			e.Potions[item] += count
		}

		e.Estimated = e.Estimated || stretch.Estimated
		e.Updated = stretch.Updated

		return j.database.SaveEntry(ctx, e)
	}

	return j.database.SaveEntry(ctx, stretch)
}

// usedSince is the counts of now that are above those of before, by item:
// what was used in between.
func usedSince(before, now []valobj.PotionUse) map[string]int {
	out := map[string]int{}

	for i := range now {
		was := 0

		for j := range before {
			if before[j].Item == now[i].Item {
				was = before[j].Count
			}
		}

		if now[i].Count > was {
			out[now[i].Item] = now[i].Count - was
		}
	}

	return out
}

// logKey is what makes two stretches one line of the log.
type logKey struct {
	date  string
	name  string
	level int
	party int
	job   string
}

// entryKey is an entry's key.
func entryKey(e *entity.Entry) logKey {
	return logKey{date: e.Date, name: e.Map, level: e.Level, party: soloParty(e.Party), job: e.Job}
}

// soloParty is a party size as the log compares it: a size not read yet (0)
// is playing alone.
func soloParty(n int) int {
	return max(n, 1)
}

// mapsLabel names a line over several maps: their names in order of the
// alphabet, so the same maps always make the same line, joined by MapsJoin
// and cut to Rules.Journal.MaxMapLength.
func (j *Journal) mapsLabel(maps []string) string {
	sorted := append([]string(nil), maps...)
	sort.Strings(sorted)

	label := strings.Join(sorted, MapsJoin)
	if limit := j.rules.MaxMapLength; len(label) > limit && limit > 4 {
		label = label[:limit-4] + MapsJoin + "..."
	}

	return label
}

// backUp copies the database before the first write of a day, when the log
// has anything worth a copy. The day is remembered in the settings table. A
// copy that fails is reported and tried again at the next write; it never
// keeps a line from being written.
func (j *Journal) backUp(ctx context.Context, now time.Time) error {
	day := now.Format(time.DateOnly)
	if j.backupDay == day {
		return nil
	}

	stored, err := j.database.GetSetting(ctx, journalBackupKey)
	if err == nil && stored == day {
		j.backupDay = day

		return nil
	}

	entries, err := j.database.Entries(ctx)
	if err != nil {
		return &valobj.ErrLogBackup{Err: err}
	}

	if len(entries) == 0 {
		// Nothing in it worth a copy yet. The day is not done with: the next
		// write looks again, for as long as the day's copy is not there.
		return nil
	}

	if err := j.database.Backup(ctx); err != nil {
		return &valobj.ErrLogBackup{Err: err}
	}

	if err := j.database.SetSetting(ctx, journalBackupKey, day); err != nil {
		return &valobj.ErrLogBackup{Err: err}
	}

	j.backupDay = day

	return nil
}

// Flush writes the stretch going on, when msct stops: under what the last
// look said about map, level and class, when it has EXP and is at least
// Rules.Journal.FlushMinSeconds long. A stretch whose map is not certain
// (the minimap's name was out of sight) or that is not logged is dropped.
func (j *Journal) Flush(ctx context.Context, now time.Time) error {
	if !j.started || j.blockExp <= 0 || j.last.Skip || j.last.Town || j.last.Hidden {
		return nil
	}

	// The stretch ends at its last gain: what came after it was waiting.
	end := j.lastGain
	if end.Sub(j.start).Seconds() < j.rules.FlushMinSeconds {
		return nil
	}

	feed := j.last
	j.retryAt = time.Time{}

	err := j.write(ctx, &feed, end)
	j.ResetClock()

	return err
}

// Save writes the open stretch now, for "Save to log": even one shorter than
// Rules.Journal.BlockSeconds, ending at its last gain. It refuses, in this
// order, while the run is not logged, in a town with no farming map timed,
// with no stretch, while the map name is out of sight, and when the run has
// had less than Rules.Journal.FlushMinSeconds of EXP gain; a run whose lines
// are all written already counts as saved. A remainder after a line written
// on its own is saved however short: it joins that line. The stretch is
// kept: the caller clears it (ResetClock) when it was saved. A write that
// fails is the error, with Saved false, and is tried again after
// Rules.Journal.RetrySeconds from now. A *valobj.ErrLogBackup comes with
// Saved true: the line is written, only the day's copy failed. What came of
// it is the log's note (State) for Rules.Journal.SaveNoteSeconds.
func (j *Journal) Save(ctx context.Context, now time.Time) (valobj.LogSave, error) {
	res, err := j.save(ctx, now)
	j.note, j.noteAt = saveNote(res, err), now

	return res, err
}

// save is Save without the note.
func (j *Journal) save(ctx context.Context, now time.Time) (valobj.LogSave, error) {
	// Tick counts a gain before it looks at Skip and the town, so a
	// stretch may be open in either.
	switch {
	case j.last.Skip:
		return valobj.LogSave{Why: valobj.LogSaveSkip}, nil
	case j.last.Town && len(j.blockMaps) == 0:
		return valobj.LogSave{Why: valobj.LogSaveTown}, nil
	case !j.started:
		return valobj.LogSave{Why: valobj.LogSaveNoStretch}, nil
	case j.last.Hidden:
		return valobj.LogSave{Why: valobj.LogSaveHidden}, nil
	case j.blockExp <= 0 && j.chainLogged:
		return valobj.LogSave{Saved: true, Why: valobj.LogSaveAlreadySaved}, nil
	case j.lastGain.Sub(j.chainStart).Seconds() < j.rules.FlushMinSeconds:
		return valobj.LogSave{Why: valobj.LogSaveTooShort}, nil
	case j.blockExp <= 0:
		// Gains taken back as misreads: nothing was gained after all.
		return valobj.LogSave{Why: valobj.LogSaveNoStretch}, nil
	}

	feed := j.last
	// A save is asked for: a write that failed a moment ago is tried now.
	j.retryAt = time.Time{}

	// The stretch ends at its last gain: what came after it was waiting.
	err := j.write(ctx, &feed, j.lastGain)

	var backup *valobj.ErrLogBackup

	if err != nil && !errors.As(err, &backup) {
		// Not written: the stretch is kept and tried again a while from
		// now, not from its end.
		j.retryAt = now.Add(time.Duration(j.rules.RetrySeconds * float64(time.Second)))

		return valobj.LogSave{}, err
	}

	return valobj.LogSave{Saved: true}, err
}

// saveNote is the sentence the log says after a Save.
func saveNote(res valobj.LogSave, err error) string {
	switch {
	case res.Why == valobj.LogSaveAlreadySaved:
		return "Everything is already in the log."
	case res.Saved:
		return "Saved to the log. Press Start to track again."
	case err != nil:
		return "Couldn't save to the log right now. The stretch is kept."
	}

	switch res.Why {
	case valobj.LogSaveSkip:
		return "This run isn't being logged, so nothing was saved."
	case valobj.LogSaveTown:
		return "In a town: nothing is logged here."
	case valobj.LogSaveHidden:
		return "The map name is out of sight, so this stretch can't be saved yet."
	case valobj.LogSaveTooShort:
		return "Less than a minute of EXP gain: too short to save."
	default:
		return "Nothing to save yet: the log starts timing at your first EXP gain."
	}
}

// load reads the log's map names and the renames once.
func (j *Journal) load(ctx context.Context) error {
	if j.loaded {
		return nil
	}

	entries, err := j.database.Entries(ctx)
	if err != nil {
		return err
	}

	aliases, err := j.database.Aliases(ctx)
	if err != nil {
		return err
	}

	j.names = make(map[string]bool, len(entries))

	for i := range entries {
		// Not the "Map A/Map B" lines.
		if !strings.Contains(entries[i].Map, MapsJoin) {
			j.names[entries[i].Map] = true
		}
	}

	j.aliases = aliases
	if j.aliases == nil {
		j.aliases = map[string]string{}
	}

	j.loaded = true

	return nil
}

// Canonical is the name to log a map under: a rename applied, and a small
// misread set right by the maps the log already has and the names in also
// (the map the character was just on). A name only stands for another with
// the same numbers in it that is at least Rules.Journal.Alike like it. When
// the log cannot be read the name comes back as it is.
func (j *Journal) Canonical(ctx context.Context, name string, also []string) string {
	if err := j.load(ctx); err != nil {
		return name
	}

	if shown, ok := j.aliases[name]; ok {
		name = shown
	}

	// In a fixed order, so the same names always give the same answer.
	known := make([]string, 0, len(j.names)+len(j.aliases)+len(also))

	for n := range j.names {
		known = append(known, n)
	}

	for _, shown := range j.aliases {
		known = append(known, shown)
	}

	for i := range also {
		if len(also[i]) != 0 {
			known = append(known, also[i])
		}
	}

	sort.Strings(known)

	best, score := name, 0.0
	numbers := mapNumbers(name)
	lower := strings.ToLower(name)

	for i := range known {
		if !sameStrings(mapNumbers(known[i]), numbers) {
			continue
		}

		if s := matchRatio(strings.ToLower(known[i]), lower); s > score {
			best, score = known[i], s
		}
	}

	if score >= j.rules.Alike {
		return best
	}

	return name
}

// Rename renames the map of log entry id. A line of UnknownMap is renamed
// alone. Any other name is renamed on every line that has it and remembered
// for future reads of it, and renames that led to it now lead to the new
// name. Lines that then share a key become one: their numbers add up and a
// note on either is kept. All of it is one transaction. It returns
// *valobj.ErrNoEntry for an id the log does not have and
// *valobj.ErrBadMapName for a name that is empty or holds MapsJoin.
func (j *Journal) Rename(ctx context.Context, id int64, name string, now time.Time) error {
	name = strings.Join(strings.Fields(name), " ")
	if len(name) == 0 || strings.Contains(name, MapsJoin) || len(name) > j.rules.MaxMapLength {
		return &valobj.ErrBadMapName{Name: name}
	}

	// The log is copied before the first change of a day, as before a line
	// is written. A copy that fails does not keep the rename from being
	// made; it is the error in the end.
	backupErr := j.backUp(ctx, now)

	tx, err := j.database.NewTransactionAdapter(ctx)
	if err != nil {
		return err
	}

	old, err := j.rename(ctx, tx, id, name)
	if err != nil {
		// The cause comes first; a rollback that fails too goes with it,
		// for the caller to log.
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return &valobj.ErrCleanup{Err: err, Cleanup: rbErr}
		}

		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	j.loaded = false
	j.version++

	if old != UnknownMap {
		// The stretch going on is on the renamed map too.
		if j.blockMap == old {
			j.blockMap = name
		}

		for i := range j.blockMaps {
			if j.blockMaps[i] == old {
				j.blockMaps[i] = name
			}
		}
	}

	return backupErr
}

// rename does Rename's writes inside tx and returns the old name.
func (j *Journal) rename(ctx context.Context, tx ports.DatabaseTx, id int64, name string) (string, error) {
	entries, err := tx.Entries(ctx)
	if err != nil {
		return "", err
	}

	// In the order the lines were added, whatever order the database hands
	// them out in: of lines that become one, the one added first stays and
	// its note comes first.
	sort.SliceStable(entries, func(a, b int) bool {
		return entries[a].ID < entries[b].ID
	})

	at := -1

	for i := range entries {
		if entries[i].ID == id {
			at = i
		}
	}

	if at < 0 {
		return "", &valobj.ErrNoEntry{ID: id}
	}

	old, key := entries[at].Map, entryKey(&entries[at])
	if old == name {
		return old, nil
	}

	changed := make([]bool, len(entries))

	if old != UnknownMap {
		// Future reads of the old name, and of the names that led to it.
		aliases, err := tx.Aliases(ctx)
		if err != nil {
			return "", err
		}

		if err := tx.SetAlias(ctx, old, name); err != nil {
			return "", err
		}

		for read, shown := range aliases {
			if shown != old {
				continue
			}

			if err := tx.SetAlias(ctx, read, name); err != nil {
				return "", err
			}
		}
	}

	for i := range entries {
		e := &entries[i]

		// An unknown map is renamed on this line alone.
		if (old == UnknownMap && entryKey(e) != key) || (old != UnknownMap && e.Map != old) || e.Map == name {
			continue
		}

		if len(e.MapRead) == 0 {
			e.MapRead = old
		}

		e.Map, changed[i] = name, true
	}

	// Lines that now have the same key become one, the first of them.
	first := make(map[logKey]int, len(entries))
	gone := make([]bool, len(entries))

	for i := range entries {
		e := &entries[i]

		to, ok := first[entryKey(e)]
		if !ok {
			first[entryKey(e)] = i

			continue
		}

		m := &entries[to]
		m.Exp += e.Exp
		m.Seconds += e.Seconds
		m.Mesos += e.Mesos
		m.MesosSeconds += e.MesosSeconds
		m.PotionCost += e.PotionCost
		m.PotionSeconds += e.PotionSeconds
		m.Stars += e.Stars
		m.StarSeconds += e.StarSeconds
		m.Estimated = m.Estimated || e.Estimated

		for item, count := range e.Potions {
			if m.Potions == nil {
				m.Potions = make(map[string]int, len(e.Potions))
			}

			m.Potions[item] += count
		}

		if e.Updated.After(m.Updated) {
			m.Updated = e.Updated
		}

		// A note on either line is kept.
		m.Note = joinNotes(m.Note, e.Note)
		changed[to], gone[i] = true, true
	}

	for i := range entries {
		switch {
		case gone[i]:
			if err := tx.DeleteEntry(ctx, entries[i].ID); err != nil {
				return "", err
			}
		case changed[i]:
			if err := tx.SaveEntry(ctx, &entries[i]); err != nil {
				return "", err
			}
		}
	}

	return old, nil
}

// SetNote writes the personal note of log entry id; an empty note takes it
// off. The note is kept as plain text, at most Rules.Journal.MaxNoteLength
// characters. It returns *valobj.ErrNoEntry for an id the log does not have.
func (j *Journal) SetNote(ctx context.Context, id int64, text string, now time.Time) error {
	entries, err := j.database.Entries(ctx)
	if err != nil {
		return err
	}

	note := []rune(CleanNote(text))
	if len(note) > j.rules.MaxNoteLength {
		note = note[:j.rules.MaxNoteLength]
	}

	for i := range entries {
		if entries[i].ID != id {
			continue
		}

		if entries[i].Note == string(note) {
			return nil
		}

		backupErr := j.backUp(ctx, now)

		// The note is not what the line measured: its time stays.
		entries[i].Note = string(note)

		if err := j.database.SaveEntry(ctx, &entries[i]); err != nil {
			return err
		}

		j.version++

		return backupErr
	}

	return &valobj.ErrNoEntry{ID: id}
}

// Delete takes log entry id out of the log.
func (j *Journal) Delete(ctx context.Context, id int64, now time.Time) error {
	backupErr := j.backUp(ctx, now)

	if err := j.database.DeleteEntry(ctx, id); err != nil {
		return err
	}

	j.loaded = false
	j.version++

	return backupErr
}

// State is the log as the overlay shows it under its title: whether a
// stretch is being timed and how much of it is left, whether a line was just
// written, the last write's problem, and for a few seconds what came of the
// last Save.
func (j *Journal) State(now time.Time) valobj.LogState {
	state := valobj.LogState{Open: j.started, Version: j.version, Problem: j.problem}

	if j.started {
		left := j.rules.BlockSeconds - now.Sub(j.start).Seconds()
		state.Left = time.Duration(max(left, 0) * float64(time.Second))
	}

	state.JustLogged = j.logged && now.Sub(j.loggedAt).Seconds() < j.rules.JustLoggedSeconds

	if len(j.note) != 0 && now.Sub(j.noteAt).Seconds() < j.rules.SaveNoteSeconds {
		state.Note = j.note
	}

	return state
}

// CleanNote is a note as it is kept: plain text with "\n" line breaks, no
// control characters, without blanks at either end.
func CleanNote(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	kept := make([]rune, 0, len(text))

	for _, r := range text {
		if r == '\n' || r == '\t' || (r >= ' ' && r != 0x7f && r != 0xfffd) {
			kept = append(kept, r)
		}
	}

	return strings.TrimSpace(string(kept))
}

// joinNotes is one note for two lines that became one: each different note
// once, a blank line between them.
func joinNotes(a, b string) string {
	a, b = CleanNote(a), CleanNote(b)

	switch {
	case len(b) == 0 || a == b:
		return a
	case len(a) == 0:
		return b
	default:
		return a + "\n\n" + b
	}
}

// containsString is true when list holds s.
func containsString(list []string, s string) bool {
	for i := range list {
		if list[i] == s {
			return true
		}
	}

	return false
}
