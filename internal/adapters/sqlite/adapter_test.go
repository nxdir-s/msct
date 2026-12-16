package sqlite

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// open opens the database at path as production does, without backups, and
// closes it with the test unless the test does.
func open(t *testing.T, path string, opts ...Option) *Adapter {
	t.Helper()

	db, err := NewAdapter(context.Background(), quietLogger(), append([]Option{WithPath(path)}, opts...)...)
	require.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

func someEntry() entity.Entry {
	return entity.Entry{
		Date: "2026-12-11", Map: "Rocky Road II", MapRead: "Rocky Road Il", Level: 27, Job: "Bandit", Party: 1,
		Exp: 6429, Seconds: 1500, Mesos: 1338, MesosSeconds: 1480.5, PotionCost: 2200,
		Potions: map[string]int{"Red Potion": 30, "Blue Potion": 3}, PotionSeconds: 1500, Note: "quiet channel",
		Stars: 1234, StarSeconds: 1500.5,
		Updated: time.UnixMilli(1_797_000_000_123),
	}
}

func TestAdapterIsThePort(t *testing.T) {
	var db ports.Database = open(t, filepath.Join(t.TempDir(), "overlay.db"))

	assert.NotNil(t, db)
}

func TestNewAdapterNeedsAPath(t *testing.T) {
	var missing *ErrNoPath

	_, err := NewAdapter(context.Background(), quietLogger())
	require.ErrorAs(t, err, &missing)

	// A folder that is not there: the open fails with the typed error.
	var failed *ErrDatabase

	_, err = NewAdapter(context.Background(), quietLogger(), WithPath(filepath.Join(t.TempDir(), "no", "such", "overlay.db")))
	require.ErrorAs(t, err, &failed)
}

// A file that does not exist and a file that is empty both become a
// database at the newest schema, in WAL mode.
func TestMigrationFromNothingAndFromAnEmptyFile(t *testing.T) {
	ctx := context.Background()

	all, err := steps()
	require.NoError(t, err)
	require.NotEmpty(t, all)
	assert.Equal(t, "0001_kv_entries.sql", all[0].name)

	fresh := filepath.Join(t.TempDir(), "fresh.db")
	empty := filepath.Join(t.TempDir(), "empty.db")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))

	paths := []string{fresh, empty}

	for i := range paths {
		db := open(t, paths[i])

		version, err := db.SchemaVersion(ctx)
		require.NoError(t, err)
		assert.Equal(t, len(all), version)

		var mode string
		require.NoError(t, db.read.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode))
		assert.Equal(t, "wal", mode)

		var busy int
		require.NoError(t, db.write.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy))
		assert.Equal(t, int(DefaultBusyTimeout.Milliseconds()), busy)

		var tables int
		require.NoError(t, db.read.QueryRowContext(ctx,
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name IN ('kv', 'entries', 'aliases')").Scan(&tables))
		assert.Equal(t, 3, tables)

		assert.Equal(t, 1, db.write.Stats().MaxOpenConnections, "one write connection")

		got, err := db.Entries(ctx)
		require.NoError(t, err)
		assert.Empty(t, got)
	}
}

// A database from a newer msct is refused instead of being written to.
func TestMigrationRefusesANewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.db")

	raw, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)

	_, err = raw.Exec("PRAGMA user_version = 999")
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	var newer *ErrMigration

	_, err = NewAdapter(context.Background(), quietLogger(), WithPath(path))
	require.ErrorAs(t, err, &newer)
	assert.Contains(t, newer.Error(), "999")
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	var unset *valobj.ErrNoSetting

	_, err := db.GetSetting(ctx, "shape")
	require.ErrorAs(t, err, &unset)
	assert.Equal(t, "shape", unset.Key)

	require.NoError(t, db.SetSetting(ctx, "shape", "wide"))
	require.NoError(t, db.SetSetting(ctx, "position", ""))
	require.NoError(t, db.SetSetting(ctx, "shape", "bar"))

	got, err := db.GetSetting(ctx, "shape")
	require.NoError(t, err)
	assert.Equal(t, "bar", got)

	// An empty value is a value, not a missing one.
	got, err = db.GetSetting(ctx, "position")
	require.NoError(t, err)
	assert.Equal(t, "", got)
}

func TestEntries(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	first := someEntry()
	require.NoError(t, db.SaveEntry(ctx, &first))
	assert.Equal(t, int64(1), first.ID)

	second := entity.Entry{Date: "2026-12-12", Map: "Ant Tunnel", Party: 4}
	require.NoError(t, db.SaveEntry(ctx, &second))
	assert.Equal(t, int64(2), second.ID)

	got, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)

	// The newest day first; everything comes back as it went in.
	assert.Equal(t, "Ant Tunnel", got[0].Map)
	assert.Equal(t, map[string]int{}, got[0].Potions)
	assert.True(t, got[0].Updated.IsZero())
	assert.True(t, first.Updated.Equal(got[1].Updated))

	got[1].Updated = first.Updated
	assert.Equal(t, first, got[1])

	// An update changes the row and keeps its ID.
	first.Exp, first.Seconds, first.Note = 9000, 1800, ""
	require.NoError(t, db.SaveEntry(ctx, &first))

	got, err = db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, int64(9000), got[1].Exp)
	assert.Equal(t, "", got[1].Note)

	var missing *valobj.ErrNoEntry

	ghost := entity.Entry{ID: 77, Date: "2026-12-12", Map: "Nowhere"}
	require.ErrorAs(t, db.SaveEntry(ctx, &ghost), &missing)
	assert.Equal(t, int64(77), missing.ID)

	require.NoError(t, db.DeleteEntry(ctx, second.ID))
	require.ErrorAs(t, db.DeleteEntry(ctx, second.ID), &missing)

	got, err = db.Entries(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 1)

	// An ID is not given out twice.
	third := entity.Entry{Date: "2026-12-13", Map: "Ant Tunnel II"}
	require.NoError(t, db.SaveEntry(ctx, &third))
	assert.Equal(t, int64(3), third.ID)
}

func TestTransactions(t *testing.T) {
	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	kept := someEntry()
	require.NoError(t, db.SaveEntry(ctx, &kept))

	// Rolled back: nothing of it stays.
	tx, err := db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	added := entity.Entry{Date: "2026-12-12", Map: "Ant Tunnel"}
	require.NoError(t, tx.SaveEntry(ctx, &added))
	require.NoError(t, tx.DeleteEntry(ctx, kept.ID))

	inside, err := tx.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, inside, 1)
	assert.Equal(t, "Ant Tunnel", inside[0].Map, "the transaction sees its own writes")

	// A reader outside still sees the old state, and does not wait.
	outside, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, outside, 1)
	assert.Equal(t, kept.Map, outside[0].Map)

	require.NoError(t, tx.Rollback(ctx))

	after, err := db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, after, 1)
	assert.Equal(t, kept.Map, after[0].Map)

	// Committed: a rename and a merge land together.
	tx, err = db.NewTransactionAdapter(ctx)
	require.NoError(t, err)

	kept.Map = "Rocky Road III"
	require.NoError(t, tx.SaveEntry(ctx, &kept))
	require.NoError(t, tx.SaveEntry(ctx, &entity.Entry{Date: "2026-12-12", Map: "Ant Tunnel"}))
	require.NoError(t, tx.Commit(ctx))

	after, err = db.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, after, 2)
	assert.Equal(t, "Rocky Road III", after[1].Map)

	// A transaction ends once.
	var over *ErrTxDone

	require.ErrorAs(t, tx.Commit(ctx), &over)
	require.ErrorAs(t, tx.Rollback(ctx), &over)
	require.ErrorAs(t, tx.SaveEntry(ctx, &kept), &over)
	require.ErrorAs(t, tx.DeleteEntry(ctx, 1), &over)
	_, err = tx.Entries(ctx)
	require.ErrorAs(t, err, &over)
}

// The engine writes the log while the overlay writes settings: two
// goroutines writing at once, with a third reading, and a transaction in
// the middle. Nothing is lost and nothing fails with "database is locked".
func TestTwoGoroutinesWritingAtOnce(t *testing.T) {
	const rounds = 150

	ctx := context.Background()
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"))

	var wg sync.WaitGroup

	errs := make(chan error, 4*rounds)

	wg.Go(func() {
		for i := range rounds {
			if err := db.SetSetting(ctx, "key-"+strconv.Itoa(i%10), strconv.Itoa(i)); err != nil {
				errs <- err
			}
		}
	})

	wg.Go(func() {
		for i := range rounds {
			e := entity.Entry{Date: "2026-12-11", Map: "Map " + strconv.Itoa(i), Exp: int64(i)}
			if err := db.SaveEntry(ctx, &e); err != nil {
				errs <- err
			}
		}
	})

	wg.Go(func() {
		for i := range rounds / 10 {
			tx, err := db.NewTransactionAdapter(ctx)
			if err != nil {
				errs <- err

				continue
			}

			e := entity.Entry{Date: "2026-12-10", Map: "Tx " + strconv.Itoa(i)}
			if err := tx.SaveEntry(ctx, &e); err != nil {
				errs <- err
			}

			if err := tx.Commit(ctx); err != nil {
				errs <- err
			}
		}
	})

	wg.Go(func() {
		for range rounds {
			if _, err := db.Entries(ctx); err != nil {
				errs <- err
			}

			if _, err := db.GetSetting(ctx, "key-0"); err != nil {
				var unset *valobj.ErrNoSetting
				if !assert.ErrorAs(t, err, &unset) {
					errs <- err
				}
			}
		}
	})

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("a call failed: %v", err)
	}

	got, err := db.Entries(ctx)
	require.NoError(t, err)
	assert.Len(t, got, rounds+rounds/10)

	last, err := db.GetSetting(ctx, "key-9")
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(rounds-1), last)
}

// What was written is there after the file is closed and opened again, and
// the migration is not run a second time.
func TestReopenKeepsEverything(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "overlay.db")

	db := open(t, path)
	e := someEntry()
	require.NoError(t, db.SaveEntry(ctx, &e))
	require.NoError(t, db.SetSetting(ctx, "shape", "bar"))
	require.NoError(t, db.Close())

	// Closed cleanly: the WAL is folded back into the one file.
	_, err := os.Stat(path + "-wal")
	assert.True(t, os.IsNotExist(err), "no WAL left behind")

	again := open(t, path)

	shape, err := again.GetSetting(ctx, "shape")
	require.NoError(t, err)
	assert.Equal(t, "bar", shape)

	got, err := again.Entries(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, e.Map, got[0].Map)
	assert.Equal(t, e.Potions, got[0].Potions)

	version, err := again.SchemaVersion(ctx)
	require.NoError(t, err)

	all, err := steps()
	require.NoError(t, err)
	assert.Equal(t, len(all), version)

	next := entity.Entry{Date: "2026-12-12", Map: "Ant Tunnel"}
	require.NoError(t, again.SaveEntry(ctx, &next))
	assert.Equal(t, int64(2), next.ID)
}

// One backup per day, the newest seven kept, each a whole database.
func TestBackupKeepsSeven(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	backups := filepath.Join(dir, "backups")
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	db := open(t, filepath.Join(dir, "overlay.db"), WithBackups(backups, 7), WithNow(func() time.Time { return day }))

	// Something that is not a backup of msct's stays where it is.
	require.NoError(t, os.MkdirAll(backups, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(backups, "overlay-notes.db"), []byte("mine"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(backups, "readme.txt"), []byte("mine"), 0o600))

	for i := range 10 {
		require.NoError(t, db.SetSetting(ctx, "day", strconv.Itoa(i+1)))
		require.NoError(t, db.Backup(ctx))

		if i == 4 {
			// A second backup on the same day replaces the first.
			require.NoError(t, db.SetSetting(ctx, "day", "5 again"))
			require.NoError(t, db.Backup(ctx))
		}

		day = day.AddDate(0, 0, 1)
	}

	names, err := filepath.Glob(filepath.Join(backups, "overlay-2026*.db"))
	require.NoError(t, err)
	require.Len(t, names, 7)
	assert.Equal(t, "overlay-20261204.db", filepath.Base(names[0]))
	assert.Equal(t, "overlay-20261210.db", filepath.Base(names[6]))

	left, err := os.ReadDir(backups)
	require.NoError(t, err)
	assert.Len(t, left, 9, "seven backups and the two files that are not msct's")

	// A backup opens as a database and holds that day's data.
	old := open(t, filepath.Join(backups, "overlay-20261205.db"))

	value, err := old.GetSetting(ctx, "day")
	require.NoError(t, err)
	assert.Equal(t, "5 again", value)

	newest := open(t, names[6])

	value, err = newest.GetSetting(ctx, "day")
	require.NoError(t, err)
	assert.Equal(t, "10", value)

	// Without a backup directory there is nothing to do it with.
	var none *ErrNoBackups

	plain := open(t, filepath.Join(dir, "plain.db"))
	require.ErrorAs(t, plain.Backup(ctx), &none)
}

func TestOptions(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "overlay.db"),
		WithBackups("/somewhere", 0), WithBusyTimeout(250*time.Millisecond), WithBusyTimeout(0), WithNow(nil))

	assert.Equal(t, DefaultKeep, db.keep, "a keep of nothing keeps the default")
	assert.Equal(t, 250*time.Millisecond, db.busy)
	assert.NotNil(t, db.now)

	var busy int
	require.NoError(t, db.write.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&busy))
	assert.Equal(t, 250, busy)
}
