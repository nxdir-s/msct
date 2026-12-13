package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// byID picks the entry with the given ID out of what Entries returned.
func byID(t *testing.T, all []entity.Entry, id int64) entity.Entry {
	t.Helper()

	for i := range all {
		if all[i].ID == id {
			return all[i]
		}
	}

	require.Failf(t, "entry not found", "no entry %d among %d", id, len(all))

	return entity.Entry{}
}

// assertSameEntry compares two entries field by field, the times as
// instants.
func assertSameEntry(t *testing.T, want, got entity.Entry) {
	t.Helper()

	assert.True(t, want.Updated.Equal(got.Updated), "updated: want %v, got %v", want.Updated, got.Updated)

	got.Updated = want.Updated
	assert.Equal(t, want, got)
}

// The two migrations, in order, and the schema a new file ends at.
func TestSchemaIsAtVersionTwo(t *testing.T) {
	ctx := context.Background()

	all, err := steps()
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "0001_kv_entries.sql", all[0].name)
	assert.Equal(t, 1, all[0].number)
	assert.Equal(t, "0002_aliases.sql", all[1].name)
	assert.Equal(t, 2, all[1].number)

	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	version, err := db.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, version)

	var tables int
	require.NoError(t, db.read.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('kv', 'entries', 'aliases')").Scan(&tables))
	assert.Equal(t, 3, tables)

	var column int
	require.NoError(t, db.read.QueryRowContext(ctx,
		"SELECT count(*) FROM pragma_table_info('entries') WHERE name = 'estimated'").Scan(&column))
	assert.Equal(t, 1, column)

	// The throwing stars' columns are in 0001's entries table.
	require.NoError(t, db.read.QueryRowContext(ctx,
		"SELECT count(*) FROM pragma_table_info('entries') WHERE name IN ('stars', 'star_seconds') AND \"notnull\" = 1").Scan(&column))
	assert.Equal(t, 2, column)
}

// Every field of an entry comes back as it went in, after an insert and
// after an update.
func TestEntryRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	e := someEntry()
	e.Estimated = true

	require.NoError(t, db.SaveEntry(ctx, &e))
	require.NotZero(t, e.ID, "an insert sets the ID")

	// An entry with nothing but its key: the zero values come back too.
	bare := entity.Entry{Date: "2026-12-11", Map: "Ant Tunnel"}
	require.NoError(t, db.SaveEntry(ctx, &bare))
	require.NotZero(t, bare.ID)
	assert.NotEqual(t, e.ID, bare.ID)

	got, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)

	back := byID(t, got, e.ID)
	assertSameEntry(t, e, back)
	assert.True(t, back.Estimated)
	assert.Equal(t, map[string]int{"Red Potion": 30, "Blue Potion": 3}, back.Potions)
	assert.Equal(t, "quiet channel", back.Note)
	assert.Equal(t, "Rocky Road Il", back.MapRead)
	assert.Equal(t, int64(1_797_000_000_123), back.Updated.UnixMilli())
	assert.Equal(t, int64(1234), back.Stars)
	assert.InDelta(t, 1500.5, back.StarSeconds, 0)

	plain := byID(t, got, bare.ID)
	assert.False(t, plain.Estimated)
	assert.Equal(t, map[string]int{}, plain.Potions, "no potions is an empty map, not nil")
	assert.True(t, plain.Updated.IsZero())
	assert.Zero(t, plain.Stars)
	assert.Zero(t, plain.StarSeconds, "stars not counted")
	assert.Equal(t, "", plain.MapRead)
	assert.Equal(t, "", plain.Note)

	// An update by ID writes every field and leaves the other row alone.
	changed := entity.Entry{
		ID:   e.ID,
		Date: "2026-12-12", Map: "Ant Tunnel II", MapRead: "Ant Tunne1 II", Level: 28, Job: "Cleric", Party: 3,
		Exp: 7000, Seconds: 1800.25, Estimated: false, Mesos: 2000, MesosSeconds: 1700.5, PotionCost: 90,
		Potions: map[string]int{"Orange Potion": 2}, PotionSeconds: 1750.75, Note: "busy channel",
		Stars: 4321, StarSeconds: 1699.25,
		Updated: time.UnixMilli(1_797_000_360_456),
	}
	require.NoError(t, db.SaveEntry(ctx, &changed))
	assert.Equal(t, e.ID, changed.ID, "an update keeps the ID")

	got, err = db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assertSameEntry(t, changed, byID(t, got, e.ID))
	assertSameEntry(t, plain, byID(t, got, bare.ID))

	// Estimated goes both ways.
	changed.Estimated = true
	require.NoError(t, db.SaveEntry(ctx, &changed))

	got, err = db.Entries(ctx)
	require.NoError(t, err)
	assert.True(t, byID(t, got, e.ID).Estimated)

	// Delete takes the one row.
	require.NoError(t, db.DeleteEntry(ctx, e.ID))

	got, err = db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, bare.ID, got[0].ID)
}

// Updating or deleting an entry that is not there is *valobj.ErrNoEntry,
// with the ID asked for, on the adapter and inside a transaction.
func TestUnknownEntry(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	kept := someEntry()
	require.NoError(t, db.SaveEntry(ctx, &kept))

	var missing *valobj.ErrNoEntry

	ghost := entity.Entry{ID: 41, Date: "2026-12-12", Map: "Nowhere"}
	require.ErrorAs(t, db.SaveEntry(ctx, &ghost), &missing)
	assert.Equal(t, int64(41), missing.ID)

	require.ErrorAs(t, db.DeleteEntry(ctx, 42), &missing)
	assert.Equal(t, int64(42), missing.ID)

	tx, err := db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	ghost.ID = 43
	require.ErrorAs(t, tx.SaveEntry(ctx, &ghost), &missing)
	assert.Equal(t, int64(43), missing.ID)

	require.ErrorAs(t, tx.DeleteEntry(ctx, 44), &missing)
	assert.Equal(t, int64(44), missing.ID)

	require.NoError(t, tx.Rollback(ctx))

	// Nothing was written by any of it.
	got, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assertSameEntry(t, kept, got[0])
}

// Entries come back the newest day first and, within a day, the entry made
// last first, whatever their updated times are.
func TestEntriesOrder(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	saved := []entity.Entry{
		{Date: "2026-12-11", Map: "A", Updated: time.UnixMilli(4000)},
		{Date: "2026-12-12", Map: "B", Updated: time.UnixMilli(1000)},
		{Date: "2026-12-11", Map: "C", Updated: time.UnixMilli(3000)},
		{Date: "2026-12-12", Map: "D", Updated: time.UnixMilli(2000)},
	}

	for i := range saved {
		require.NoError(t, db.SaveEntry(ctx, &saved[i]))
	}

	got, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 4)

	maps := make([]string, 0, len(got))
	for i := range got {
		maps = append(maps, got[i].Map)
	}

	assert.Equal(t, []string{"D", "B", "C", "A"}, maps)
}

// mergePair is the two entries a rename brings together: the same day,
// level, class and party on two map names that were read differently.
type mergePair struct {
	first  entity.Entry
	second entity.Entry
}

func saveMergePair(t *testing.T, db *Adapter) mergePair {
	t.Helper()

	ctx := context.Background()

	pair := mergePair{
		first: entity.Entry{
			Date: "2026-12-11", Map: "Rocky Road Il", MapRead: "Rocky Road Il", Level: 27, Job: "Bandit", Party: 1,
			Exp: 6000, Seconds: 1500, Estimated: false, Mesos: 1300, MesosSeconds: 1400, PotionCost: 2000,
			Potions: map[string]int{"Red Potion": 30, "Blue Potion": 3}, PotionSeconds: 1500, Note: "quiet channel",
			Updated: time.UnixMilli(1_797_000_000_000),
		},
		second: entity.Entry{
			Date: "2026-12-11", Map: "Rocky Road ll", MapRead: "Rocky Road ll", Level: 27, Job: "Bandit", Party: 1,
			Exp: 400, Seconds: 120.5, Estimated: true, Mesos: 90, MesosSeconds: 100.25, PotionCost: 150,
			Potions: map[string]int{"Red Potion": 2, "Orange Potion": 1}, PotionSeconds: 120.5,
			Updated: time.UnixMilli(1_797_000_600_000),
		},
	}

	require.NoError(t, db.SaveEntry(ctx, &pair.first))
	require.NoError(t, db.SaveEntry(ctx, &pair.second))

	return pair
}

// renameAndMerge does, inside tx, what renaming both maps of pair to one
// name comes to: both entries get the new name and so share a key, the
// first becomes their sum, the second is deleted, and the two old names
// become aliases of the new one. It returns the merged entry as written.
func renameAndMerge(t *testing.T, tx ports.DatabaseTx, pair mergePair) entity.Entry {
	t.Helper()

	const shown = "Rocky Road II"

	ctx := context.Background()

	first, second := pair.first, pair.second

	first.Map = shown
	require.NoError(t, tx.SaveEntry(ctx, &first))

	second.Map = shown
	require.NoError(t, tx.SaveEntry(ctx, &second))

	// Now the two share a key, as the transaction sees them.
	inside, err := tx.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, inside, 2)
	assert.Equal(t, shown, inside[0].Map)
	assert.Equal(t, shown, inside[1].Map)

	merged := first
	merged.Exp += second.Exp
	merged.Seconds += second.Seconds
	merged.Estimated = first.Estimated || second.Estimated
	merged.Mesos += second.Mesos
	merged.MesosSeconds += second.MesosSeconds
	merged.PotionCost += second.PotionCost
	merged.PotionSeconds += second.PotionSeconds
	merged.Potions = map[string]int{}

	for name, count := range first.Potions {
		merged.Potions[name] += count
	}

	for name, count := range second.Potions {
		merged.Potions[name] += count
	}

	merged.Updated = second.Updated

	require.NoError(t, tx.SaveEntry(ctx, &merged))
	require.NoError(t, tx.DeleteEntry(ctx, second.ID))
	require.NoError(t, tx.SetAlias(ctx, pair.first.Map, shown))
	require.NoError(t, tx.SetAlias(ctx, pair.second.Map, shown))

	return merged
}

func mergedAliases() map[string]string {
	return map[string]string{"Rocky Road Il": "Rocky Road II", "Rocky Road ll": "Rocky Road II"}
}

// A rename that merges two entries, committed: one row with the summed
// numbers and the aliases, all at once. Until the commit the transaction
// sees its own writes and nobody else does.
func TestRenameAndMergeCommitted(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))
	pair := saveMergePair(t, db)

	tx, err := db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	merged := renameAndMerge(t, tx, pair)

	// The transaction's own reads see what it wrote.
	inside, err := tx.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, inside, 1)
	assertSameEntry(t, merged, inside[0])

	names, err := tx.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, mergedAliases(), names)

	// A reader outside sees none of it yet.
	outside, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, outside, 2)
	assertSameEntry(t, pair.first, byID(t, outside, pair.first.ID))
	assertSameEntry(t, pair.second, byID(t, outside, pair.second.ID))

	names, err = db.Aliases(ctx)
	require.NoError(t, err)
	assert.Empty(t, names)

	require.NoError(t, tx.Commit(ctx))

	after, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, after, 1)
	assertSameEntry(t, merged, after[0])

	assert.Equal(t, pair.first.ID, after[0].ID)
	assert.Equal(t, "Rocky Road II", after[0].Map)
	assert.Equal(t, "Rocky Road Il", after[0].MapRead)
	assert.Equal(t, int64(6400), after[0].Exp)
	assert.InDelta(t, 1620.5, after[0].Seconds, 1e-9)
	assert.True(t, after[0].Estimated)
	assert.Equal(t, int64(1390), after[0].Mesos)
	assert.InDelta(t, 1500.25, after[0].MesosSeconds, 1e-9)
	assert.Equal(t, int64(2150), after[0].PotionCost)
	assert.InDelta(t, 1620.5, after[0].PotionSeconds, 1e-9)
	assert.Equal(t, map[string]int{"Red Potion": 32, "Blue Potion": 3, "Orange Potion": 1}, after[0].Potions)
	assert.Equal(t, "quiet channel", after[0].Note)

	names, err = db.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, mergedAliases(), names)

	// The transaction is over for the aliases too.
	var over *ErrTxDone

	_, err = tx.Aliases(ctx)
	require.ErrorAs(t, err, &over)
	require.ErrorAs(t, tx.SetAlias(ctx, "a", "b"), &over)
}

// The same rename and merge, rolled back: both rows as they were and no
// alias.
func TestRenameAndMergeRolledBack(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))
	pair := saveMergePair(t, db)

	tx, err := db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	merged := renameAndMerge(t, tx, pair)

	inside, err := tx.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, inside, 1)
	assertSameEntry(t, merged, inside[0])

	names, err := tx.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, mergedAliases(), names)

	require.NoError(t, tx.Rollback(ctx))

	after, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, after, 2)
	assertSameEntry(t, pair.first, byID(t, after, pair.first.ID))
	assertSameEntry(t, pair.second, byID(t, after, pair.second.ID))

	names, err = db.Aliases(ctx)
	require.NoError(t, err)
	assert.NotNil(t, names)
	assert.Empty(t, names)

	// The write connection is free again: the next write goes through.
	require.NoError(t, db.SetAlias(ctx, "Rocky Road Il", "Rocky Road II"))
}

// No alias is an empty map; a second alias for a name replaces the first;
// aliases are there after the file is closed and opened again.
func TestAliases(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "overlay.db")
	db := open(t, path)

	names, err := db.Aliases(ctx)
	require.NoError(t, err)
	require.NotNil(t, names, "no alias is an empty map, not nil")
	assert.Empty(t, names)

	tx, err := db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	names, err = tx.Aliases(ctx)
	require.NoError(t, err)
	require.NotNil(t, names)
	assert.Empty(t, names)
	require.NoError(t, tx.Rollback(ctx))

	require.NoError(t, db.SetAlias(ctx, "Rocky Road Il", "Rocky Road 2"))
	require.NoError(t, db.SetAlias(ctx, "Ant Tunne1", "Ant Tunnel"))
	require.NoError(t, db.SetAlias(ctx, "Rocky Road Il", "Rocky Road II"))

	want := map[string]string{"Rocky Road Il": "Rocky Road II", "Ant Tunne1": "Ant Tunnel"}

	names, err = db.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, names)

	var rows int
	require.NoError(t, db.read.QueryRowContext(ctx, "SELECT count(*) FROM aliases").Scan(&rows))
	assert.Equal(t, 2, rows, "one row per name")

	require.NoError(t, db.Close())

	again := open(t, path)

	names, err = again.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, names)

	// And an alias can still be replaced after the reopen.
	require.NoError(t, again.SetAlias(ctx, "Ant Tunne1", "Ant Tunnel I"))

	names, err = again.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Ant Tunnel I", names["Ant Tunne1"])
	assert.Len(t, names, 2)
}

// A database an earlier build left at schema 1, with a row in it, opens at
// schema 2 and keeps the row; the entry was counted exactly.
func TestMigrationFromVersionOne(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "overlay.db")

	all, err := steps()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(all), 2)
	require.Equal(t, "0001_kv_entries.sql", all[0].name)

	// The file as the first migration alone leaves it.
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	require.NoError(t, err)

	_, err = raw.ExecContext(ctx, all[0].sql)
	require.NoError(t, err)

	_, err = raw.ExecContext(ctx, "INSERT INTO entries (date, map, map_read, level, job, party, exp, seconds, mesos, "+
		"mesos_seconds, potion_cost, potions, potion_seconds, note, updated_at) "+
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"2026-12-10", "Rocky Road II", "Rocky Road Il", 27, "Bandit", 2, 6429, 1500.5, 1338, 1480.5, 2200,
		`{"Red Potion":30}`, 1500.5, "from the old build", int64(1_797_000_000_123))
	require.NoError(t, err)

	_, err = raw.ExecContext(ctx, "INSERT INTO kv (key, value) VALUES ('shape', 'bar')")
	require.NoError(t, err)

	_, err = raw.ExecContext(ctx, "PRAGMA user_version = 1")
	require.NoError(t, err)

	var version, column, table int

	require.NoError(t, raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version))
	require.Equal(t, 1, version)
	require.NoError(t, raw.QueryRowContext(ctx,
		"SELECT count(*) FROM pragma_table_info('entries') WHERE name = 'estimated'").Scan(&column))
	require.Equal(t, 0, column, "schema 1 has no estimated column")
	require.NoError(t, raw.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'aliases'").Scan(&table))
	require.Equal(t, 0, table, "schema 1 has no aliases table")
	require.NoError(t, raw.Close())

	db := open(t, path)

	version, err = db.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, version)

	got, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)

	assertSameEntry(t, entity.Entry{
		ID: 1, Date: "2026-12-10", Map: "Rocky Road II", MapRead: "Rocky Road Il", Level: 27, Job: "Bandit", Party: 2,
		Exp: 6429, Seconds: 1500.5, Estimated: false, Mesos: 1338, MesosSeconds: 1480.5, PotionCost: 2200,
		Potions: map[string]int{"Red Potion": 30}, PotionSeconds: 1500.5, Note: "from the old build",
		Updated: time.UnixMilli(1_797_000_000_123),
	}, got[0])
	assert.False(t, got[0].Estimated)

	shape, err := db.GetSetting(ctx, "shape")
	require.NoError(t, err)
	assert.Equal(t, "bar", shape)

	// What the second migration added works on the upgraded file.
	names, err := db.Aliases(ctx)
	require.NoError(t, err)
	assert.Empty(t, names)
	require.NoError(t, db.SetAlias(ctx, "Rocky Road Il", "Rocky Road II"))

	got[0].Estimated = true
	require.NoError(t, db.SaveEntry(ctx, &got[0]))

	next := entity.Entry{Date: "2026-12-11", Map: "Ant Tunnel"}
	require.NoError(t, db.SaveEntry(ctx, &next))
	assert.Equal(t, int64(2), next.ID)

	// Opened again, nothing is migrated twice and nothing is lost.
	require.NoError(t, db.Close())

	again := open(t, path)

	version, err = again.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, version)

	got, err = again.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.True(t, byID(t, got, 1).Estimated)
	assert.False(t, byID(t, got, 2).Estimated)

	names, err = again.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Rocky Road Il": "Rocky Road II"}, names)
}

// A backup holds the entries and the aliases, at the schema of the day.
func TestBackupHoldsEntriesAndAliases(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	backups := filepath.Join(dir, "backups")
	day := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	db := open(t, filepath.Join(dir, "overlay.db"), WithBackups(backups, 7), WithNow(func() time.Time { return day }))

	first := someEntry()
	first.Estimated = true
	require.NoError(t, db.SaveEntry(ctx, &first))

	second := entity.Entry{Date: "2026-12-12", Map: "Ant Tunnel", Party: 4, Exp: 12, Potions: map[string]int{}}
	require.NoError(t, db.SaveEntry(ctx, &second))

	require.NoError(t, db.SetAlias(ctx, "Rocky Road Il", "Rocky Road II"))
	require.NoError(t, db.SetAlias(ctx, "Ant Tunne1", "Ant Tunnel"))
	require.NoError(t, db.SetAlias(ctx, "Ant Tunnei", "Ant Tunnel"))

	require.NoError(t, db.Backup(ctx))

	// Written after the backup: not in it.
	late := entity.Entry{Date: "2026-12-12", Map: "Too Late"}
	require.NoError(t, db.SaveEntry(ctx, &late))
	require.NoError(t, db.SetAlias(ctx, "Too Lale", "Too Late"))

	copied := filepath.Join(backups, "overlay-20261212.db")

	// The copy, read only: the counts and the schema version.
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(copied)+"?mode=ro")
	require.NoError(t, err)

	var entries, names, estimated, version int

	require.NoError(t, raw.QueryRowContext(ctx, "SELECT count(*) FROM entries").Scan(&entries))
	assert.Equal(t, 2, entries)
	require.NoError(t, raw.QueryRowContext(ctx, "SELECT count(*) FROM aliases").Scan(&names))
	assert.Equal(t, 3, names)
	require.NoError(t, raw.QueryRowContext(ctx, "SELECT count(*) FROM entries WHERE estimated = 1").Scan(&estimated))
	assert.Equal(t, 1, estimated)
	require.NoError(t, raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version))
	assert.Equal(t, 2, version)

	_, err = raw.ExecContext(ctx, "DELETE FROM aliases")
	require.Error(t, err, "the copy was opened read only")
	require.NoError(t, raw.Close())

	// And through the adapter: the same rows as were saved.
	old := open(t, copied)

	got, err := old.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assertSameEntry(t, first, byID(t, got, first.ID))
	assertSameEntry(t, second, byID(t, got, second.ID))

	aliased, err := old.Aliases(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"Rocky Road Il": "Rocky Road II", "Ant Tunne1": "Ant Tunnel", "Ant Tunnei": "Ant Tunnel",
	}, aliased)
}
