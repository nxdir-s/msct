// Package sqlite is the outbound adapter behind ports.Database, over
// modernc.org/sqlite (pure Go, no cgo): the log entries, the renamed map
// names and the key/value settings in one file.
//
// The schema is versioned: migrations/NNNN_name.sql are embedded and applied
// in order, each in one transaction that also sets PRAGMA user_version to
// its number, so a database is always at a whole version. The file is in WAL
// mode with a busy timeout, and there is one write connection: writes from
// the engine goroutine (the log) and from the UI goroutine (the settings)
// queue up behind each other instead of failing, while reads go through
// connections of their own and never wait for a write.
//
// Backup writes a copy with VACUUM INTO, named after the day, to the backup
// directory and keeps the newest few.
//
// Phase 4 of docs/plan.md builds it; Phase 7 adds the queries the log panel
// and the journal need.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	// DefaultBusyTimeout is how long a statement waits for the database
	// when another connection holds it.
	DefaultBusyTimeout time.Duration = 5 * time.Second

	// DefaultKeep is how many backups are kept.
	DefaultKeep int = 7

	// readers is how many connections serve reads.
	readers int = 4

	// backupPrefix and backupSuffix frame a backup's name around its day:
	// overlay-20261211.db.
	backupPrefix string = "overlay-"
	backupSuffix string = ".db"
	backupDay    string = "20060102"

	migrationsDir string = "migrations"
)

// ErrDatabase is a database call that failed.
type ErrDatabase struct {
	// Op names what was being done, such as "save entry".
	Op  string
	Err error
}

func (e *ErrDatabase) Error() string {
	return "database: " + e.Op + ": " + e.Err.Error()
}

func (e *ErrDatabase) Unwrap() error {
	return e.Err
}

// ErrNoPath is NewAdapter called without WithPath.
type ErrNoPath struct{}

func (e *ErrNoPath) Error() string {
	return "database: no file path given"
}

// ErrNoBackups is Backup called on an adapter built without WithBackups.
type ErrNoBackups struct{}

func (e *ErrNoBackups) Error() string {
	return "database: no backup directory given"
}

// ErrMigration is a migration file that cannot be used, or a database that
// is newer than this build knows.
type ErrMigration struct {
	// Name is the migration's file name, empty when the database itself is
	// the problem.
	Name   string
	Reason string
}

func (e *ErrMigration) Error() string {
	if len(e.Name) == 0 {
		return "database migration: " + e.Reason
	}

	return "database migration " + e.Name + ": " + e.Reason
}

// ErrTxDone is a call on a transaction that was already committed or rolled
// back.
type ErrTxDone struct{}

func (e *ErrTxDone) Error() string {
	return "database: the transaction is over"
}

// Adapter implements ports.Database over one SQLite file.
type Adapter struct {
	logger *slog.Logger

	path      string
	busy      time.Duration
	backupDir string
	keep      int
	now       func() time.Time

	// write has one connection, read a few.
	write *sql.DB
	read  *sql.DB

	// backing serialises Backup, which writes and prunes files.
	backing sync.Mutex
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithPath sets the database file. Its folder must exist.
func WithPath(path string) Option {
	return func(a *Adapter) {
		a.path = path
	}
}

// WithBackups sets the folder Backup writes to and how many backups it
// keeps. A keep of zero or less keeps DefaultKeep.
func WithBackups(dir string, keep int) Option {
	return func(a *Adapter) {
		a.backupDir = dir

		if keep > 0 {
			a.keep = keep
		}
	}
}

// WithBusyTimeout sets how long a statement waits for a locked database.
func WithBusyTimeout(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.busy = d
		}
	}
}

// WithNow sets the clock a backup takes its day from. The default is the
// machine's.
func WithNow(now func() time.Time) Option {
	return func(a *Adapter) {
		if now != nil {
			a.now = now
		}
	}
}

// NewAdapter opens the database file, creating it when it is not there, and
// brings its schema up to date. The caller closes it with Close.
func NewAdapter(ctx context.Context, logger *slog.Logger, opts ...Option) (*Adapter, error) {
	a := &Adapter{logger: logger, busy: DefaultBusyTimeout, keep: DefaultKeep, now: time.Now}

	for i := range opts {
		opts[i](a)
	}

	if len(a.path) == 0 {
		return nil, &ErrNoPath{}
	}

	write, err := sql.Open("sqlite", a.dsn(true))
	if err != nil {
		return nil, &ErrDatabase{Op: "open", Err: err}
	}

	// One write connection: writers queue in Go instead of meeting
	// SQLITE_BUSY in the file.
	write.SetMaxOpenConns(1)
	a.write = write

	version, err := a.migrate(ctx)
	if err != nil {
		if closeErr := write.Close(); closeErr != nil {
			a.logger.WarnContext(ctx, "closing the database failed", slog.String("error", closeErr.Error()))
		}

		return nil, err
	}

	read, err := sql.Open("sqlite", a.dsn(false))
	if err != nil {
		if closeErr := write.Close(); closeErr != nil {
			a.logger.WarnContext(ctx, "closing the database failed", slog.String("error", closeErr.Error()))
		}

		return nil, &ErrDatabase{Op: "open", Err: err}
	}

	read.SetMaxOpenConns(readers)
	a.read = read

	if err := read.PingContext(ctx); err != nil {
		if closeErr := a.Close(); closeErr != nil {
			a.logger.WarnContext(ctx, "closing the database failed", slog.String("error", closeErr.Error()))
		}

		return nil, &ErrDatabase{Op: "open", Err: err}
	}

	a.logger.DebugContext(ctx, "database open", slog.String("path", a.path), slog.Int("schema", version))

	return a, nil
}

// dsn is the connection string: the file, and the pragmas every connection
// starts with. The write connection begins its transactions with BEGIN
// IMMEDIATE, so two of them cannot deadlock upgrading a read lock.
func (a *Adapter) dsn(writer bool) string {
	query := url.Values{}
	query.Add("_pragma", "busy_timeout("+strconv.FormatInt(a.busy.Milliseconds(), 10)+")")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "synchronous(NORMAL)")
	query.Add("_pragma", "foreign_keys(1)")

	if writer {
		query.Set("_txlock", "immediate")
	}

	return "file:" + filepath.ToSlash(a.path) + "?" + query.Encode()
}

// migration is one embedded schema step.
type migration struct {
	number int
	name   string
	sql    string
}

// steps reads the embedded migrations, in order. Their numbers must be 1,
// 2, 3 and so on.
func steps() ([]migration, error) {
	files, err := fs.ReadDir(migrations, migrationsDir)
	if err != nil {
		return nil, &ErrMigration{Reason: err.Error()}
	}

	out := make([]migration, 0, len(files))

	for i := range files {
		name := files[i].Name()

		head, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, &ErrMigration{Name: name, Reason: "the name must be NNNN_what.sql"}
		}

		number, err := strconv.Atoi(head)
		if err != nil || number <= 0 {
			return nil, &ErrMigration{Name: name, Reason: "the name must start with its number"}
		}

		data, err := fs.ReadFile(migrations, migrationsDir+"/"+name)
		if err != nil {
			return nil, &ErrMigration{Name: name, Reason: err.Error()}
		}

		out = append(out, migration{number: number, name: name, sql: string(data)})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].number < out[j].number })

	for i := range out {
		if out[i].number != i+1 {
			return nil, &ErrMigration{Name: out[i].name, Reason: "expected number " + strconv.Itoa(i+1)}
		}
	}

	return out, nil
}

// migrate applies every migration the file has not seen and returns the
// schema version it then has.
func (a *Adapter) migrate(ctx context.Context) (int, error) {
	all, err := steps()
	if err != nil {
		return 0, err
	}

	var version int

	if err := a.write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, &ErrDatabase{Op: "read schema version", Err: err}
	}

	if version > len(all) {
		return 0, &ErrMigration{Reason: "the database is at schema " + strconv.Itoa(version) +
			", newer than this msct knows (" + strconv.Itoa(len(all)) + ")"}
	}

	for i := version; i < len(all); i++ {
		if err := a.apply(ctx, &all[i]); err != nil {
			return 0, err
		}

		a.logger.InfoContext(ctx, "database migrated", slog.String("migration", all[i].name))
	}

	return len(all), nil
}

// apply runs one migration and sets the schema version to its number, in
// one transaction.
func (a *Adapter) apply(ctx context.Context, m *migration) error {
	tx, err := a.write.BeginTx(ctx, nil)
	if err != nil {
		return &ErrDatabase{Op: "migrate " + m.name, Err: err}
	}

	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			a.logger.WarnContext(ctx, "rolling back a migration failed", slog.String("migration", m.name), slog.String("error", rbErr.Error()))
		}

		return &ErrDatabase{Op: "migrate " + m.name, Err: err}
	}

	// A pragma takes no bound value; the number is msct's own.
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.number)); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			a.logger.WarnContext(ctx, "rolling back a migration failed", slog.String("migration", m.name), slog.String("error", rbErr.Error()))
		}

		return &ErrDatabase{Op: "migrate " + m.name, Err: err}
	}

	if err := tx.Commit(); err != nil {
		return &ErrDatabase{Op: "migrate " + m.name, Err: err}
	}

	return nil
}

// SchemaVersion is the database's PRAGMA user_version.
func (a *Adapter) SchemaVersion(ctx context.Context) (int, error) {
	var version int

	if err := a.read.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, &ErrDatabase{Op: "read schema version", Err: err}
	}

	return version, nil
}

// GetSetting returns the value stored under key, or *valobj.ErrNoSetting.
func (a *Adapter) GetSetting(ctx context.Context, key string) (string, error) {
	var value string

	err := a.read.QueryRowContext(ctx, "SELECT value FROM kv WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", &valobj.ErrNoSetting{Key: key}
	}

	if err != nil {
		return "", &ErrDatabase{Op: "get setting", Err: err}
	}

	return value, nil
}

// SetSetting stores value under key, replacing what was there.
func (a *Adapter) SetSetting(ctx context.Context, key, value string) error {
	_, err := a.write.ExecContext(ctx,
		"INSERT INTO kv (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	if err != nil {
		return &ErrDatabase{Op: "set setting", Err: err}
	}

	return nil
}

// Entries returns every log entry, the newest day first and, within a day,
// the entry made last first (date descending, then id descending).
func (a *Adapter) Entries(ctx context.Context) ([]entity.Entry, error) {
	return entries(ctx, a.logger, a.read)
}

// SaveEntry inserts e when its ID is zero, setting the ID, and updates it
// otherwise. Updating an entry that is not there is *valobj.ErrNoEntry.
func (a *Adapter) SaveEntry(ctx context.Context, e *entity.Entry) error {
	return saveEntry(ctx, a.write, e)
}

// DeleteEntry deletes entry id, or returns *valobj.ErrNoEntry.
func (a *Adapter) DeleteEntry(ctx context.Context, id int64) error {
	return deleteEntry(ctx, a.write, id)
}

// Aliases returns the map names the user renamed: the name as it was before
// to the name the log shows instead. With none it is an empty map, never
// nil.
func (a *Adapter) Aliases(ctx context.Context) (map[string]string, error) {
	return aliases(ctx, a.logger, a.read)
}

// SetAlias stores shown as the name the log shows for name, in place of any
// earlier alias of the same name.
func (a *Adapter) SetAlias(ctx context.Context, name, shown string) error {
	return setAlias(ctx, a.write, name, shown)
}

// NewTransactionAdapter begins a write transaction. It holds the one write
// connection until Commit or Rollback, so every other write waits for it.
func (a *Adapter) NewTransactionAdapter(ctx context.Context) (ports.DatabaseTx, error) {
	tx, err := a.write.BeginTx(ctx, nil)
	if err != nil {
		return nil, &ErrDatabase{Op: "begin", Err: err}
	}

	return &TxAdapter{tx: tx, logger: a.logger}, nil
}

// Backup writes a copy of the database to the backup directory as
// overlay-YYYYMMDD.db, replacing the copy of the same day, and deletes all
// but the newest ones kept. It returns *ErrNoBackups when the adapter was
// built without WithBackups.
func (a *Adapter) Backup(ctx context.Context) error {
	if len(a.backupDir) == 0 {
		return &ErrNoBackups{}
	}

	a.backing.Lock()
	defer a.backing.Unlock()

	if err := os.MkdirAll(a.backupDir, 0o700); err != nil {
		return &ErrDatabase{Op: "backup", Err: err}
	}

	name := backupPrefix + a.now().Format(backupDay) + backupSuffix
	target := filepath.Join(a.backupDir, name)
	fresh := target + ".new"

	// VACUUM INTO refuses a file that exists.
	if err := os.Remove(fresh); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return &ErrDatabase{Op: "backup", Err: err}
	}

	if _, err := a.read.ExecContext(ctx, "VACUUM INTO ?", fresh); err != nil {
		// VACUUM INTO may have failed before it made the file.
		if rmErr := os.Remove(fresh); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			a.logger.WarnContext(ctx, "deleting a failed backup failed", slog.String("path", fresh), slog.String("error", rmErr.Error()))
		}

		return &ErrDatabase{Op: "backup", Err: err}
	}

	if err := os.Rename(fresh, target); err != nil {
		if rmErr := os.Remove(fresh); rmErr != nil {
			a.logger.WarnContext(ctx, "deleting a failed backup failed", slog.String("path", fresh), slog.String("error", rmErr.Error()))
		}

		return &ErrDatabase{Op: "backup", Err: err}
	}

	return a.prune(ctx)
}

// prune deletes every backup but the newest keep. The names sort by day.
func (a *Adapter) prune(ctx context.Context) error {
	files, err := os.ReadDir(a.backupDir)
	if err != nil {
		return &ErrDatabase{Op: "prune backups", Err: err}
	}

	names := make([]string, 0, len(files))

	for i := range files {
		name := files[i].Name()

		if files[i].IsDir() || !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, backupSuffix) {
			continue
		}

		day := strings.TrimSuffix(strings.TrimPrefix(name, backupPrefix), backupSuffix)
		if _, err := time.Parse(backupDay, day); err != nil {
			// Not one of msct's backups: left alone.
			continue
		}

		names = append(names, name)
	}

	sort.Strings(names)

	for i := range max(0, len(names)-a.keep) {
		if err := os.Remove(filepath.Join(a.backupDir, names[i])); err != nil {
			return &ErrDatabase{Op: "prune backups", Err: err}
		}

		a.logger.DebugContext(ctx, "old backup deleted", slog.String("name", names[i]))
	}

	return nil
}

// Close closes the database. The write connection is closed last, so the
// WAL is folded back into the file.
func (a *Adapter) Close() error {
	var first error

	if a.read != nil {
		if err := a.read.Close(); err != nil {
			first = &ErrDatabase{Op: "close", Err: err}
		}
	}

	if a.write != nil {
		if err := a.write.Close(); err != nil && first == nil {
			first = &ErrDatabase{Op: "close", Err: err}
		}
	}

	return first
}

// TxAdapter is the ports.DatabaseTx over one SQLite transaction.
type TxAdapter struct {
	tx     *sql.Tx
	logger *slog.Logger
	done   bool
}

// Entries returns every log entry as the transaction sees them.
func (t *TxAdapter) Entries(ctx context.Context) ([]entity.Entry, error) {
	if t.done {
		return nil, &ErrTxDone{}
	}

	return entries(ctx, t.logger, t.tx)
}

// SaveEntry inserts or updates e inside the transaction.
func (t *TxAdapter) SaveEntry(ctx context.Context, e *entity.Entry) error {
	if t.done {
		return &ErrTxDone{}
	}

	return saveEntry(ctx, t.tx, e)
}

// DeleteEntry deletes entry id inside the transaction.
func (t *TxAdapter) DeleteEntry(ctx context.Context, id int64) error {
	if t.done {
		return &ErrTxDone{}
	}

	return deleteEntry(ctx, t.tx, id)
}

// Aliases returns the renamed map names as the transaction sees them.
func (t *TxAdapter) Aliases(ctx context.Context) (map[string]string, error) {
	if t.done {
		return nil, &ErrTxDone{}
	}

	return aliases(ctx, t.logger, t.tx)
}

// SetAlias stores one alias inside the transaction.
func (t *TxAdapter) SetAlias(ctx context.Context, name, shown string) error {
	if t.done {
		return &ErrTxDone{}
	}

	return setAlias(ctx, t.tx, name, shown)
}

// Commit makes the transaction's writes final.
func (t *TxAdapter) Commit(context.Context) error {
	if t.done {
		return &ErrTxDone{}
	}

	t.done = true

	if err := t.tx.Commit(); err != nil {
		return &ErrDatabase{Op: "commit", Err: err}
	}

	return nil
}

// Rollback drops the transaction's writes.
func (t *TxAdapter) Rollback(context.Context) error {
	if t.done {
		return &ErrTxDone{}
	}

	t.done = true

	if err := t.tx.Rollback(); err != nil {
		return &ErrDatabase{Op: "rollback", Err: err}
	}

	return nil
}

// querier is what a connection pool and a transaction have in common.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

const entryColumns string = "date, map, map_read, level, job, party, exp, seconds, mesos, mesos_seconds, " +
	"potion_cost, potions, potion_seconds, note, updated_at, estimated, stars, star_seconds"

// entries reads the whole log, ordered by date and then id, both descending.
// A close of the rows that fails after another error is logged.
func entries(ctx context.Context, logger *slog.Logger, q querier) (out []entity.Entry, err error) {
	rows, err := q.QueryContext(ctx, "SELECT id, "+entryColumns+" FROM entries ORDER BY date DESC, id DESC")
	if err != nil {
		return nil, &ErrDatabase{Op: "read entries", Err: err}
	}

	defer func() {
		closeErr := rows.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			out, err = nil, &ErrDatabase{Op: "read entries", Err: closeErr}

			return
		}

		logger.WarnContext(ctx, "closing the rows failed", slog.String("op", "read entries"), slog.String("error", closeErr.Error()))
	}()

	out = []entity.Entry{}

	for rows.Next() {
		var (
			e       entity.Entry
			potions string
			updated int64
		)

		err := rows.Scan(&e.ID, &e.Date, &e.Map, &e.MapRead, &e.Level, &e.Job, &e.Party, &e.Exp, &e.Seconds, &e.Mesos,
			&e.MesosSeconds, &e.PotionCost, &potions, &e.PotionSeconds, &e.Note, &updated, &e.Estimated,
			&e.Stars, &e.StarSeconds)
		if err != nil {
			return nil, &ErrDatabase{Op: "read entries", Err: err}
		}

		// A potions value that does not parse costs the counts, not the
		// entry.
		if err := json.Unmarshal([]byte(potions), &e.Potions); err != nil || e.Potions == nil {
			e.Potions = map[string]int{}
		}

		if updated != 0 {
			e.Updated = time.UnixMilli(updated)
		}

		out = append(out, e)
	}

	if err := rows.Err(); err != nil {
		return nil, &ErrDatabase{Op: "read entries", Err: err}
	}

	return out, nil
}

func saveEntry(ctx context.Context, q querier, e *entity.Entry) error {
	potions := e.Potions
	if potions == nil {
		potions = map[string]int{}
	}

	counts, err := json.Marshal(potions)
	if err != nil {
		return &ErrDatabase{Op: "save entry", Err: err}
	}

	var updated int64
	if !e.Updated.IsZero() {
		updated = e.Updated.UnixMilli()
	}

	args := []any{e.Date, e.Map, e.MapRead, e.Level, e.Job, e.Party, e.Exp, e.Seconds, e.Mesos, e.MesosSeconds,
		e.PotionCost, string(counts), e.PotionSeconds, e.Note, updated, e.Estimated, e.Stars, e.StarSeconds}

	if e.ID == 0 {
		res, err := q.ExecContext(ctx, "INSERT INTO entries ("+entryColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", args...)
		if err != nil {
			return &ErrDatabase{Op: "save entry", Err: err}
		}

		id, err := res.LastInsertId()
		if err != nil {
			return &ErrDatabase{Op: "save entry", Err: err}
		}

		e.ID = id

		return nil
	}

	res, err := q.ExecContext(ctx, "UPDATE entries SET date = ?, map = ?, map_read = ?, level = ?, job = ?, party = ?, exp = ?, "+
		"seconds = ?, mesos = ?, mesos_seconds = ?, potion_cost = ?, potions = ?, potion_seconds = ?, note = ?, updated_at = ?, "+
		"estimated = ?, stars = ?, star_seconds = ? WHERE id = ?",
		append(args, e.ID)...)
	if err != nil {
		return &ErrDatabase{Op: "save entry", Err: err}
	}

	return touched(res, e.ID, "save entry")
}

func deleteEntry(ctx context.Context, q querier, id int64) error {
	res, err := q.ExecContext(ctx, "DELETE FROM entries WHERE id = ?", id)
	if err != nil {
		return &ErrDatabase{Op: "delete entry", Err: err}
	}

	return touched(res, id, "delete entry")
}

// aliases reads the whole aliases table. An empty table gives an empty map.
// A close of the rows that fails after another error is logged.
func aliases(ctx context.Context, logger *slog.Logger, q querier) (out map[string]string, err error) {
	rows, err := q.QueryContext(ctx, "SELECT name, shown FROM aliases")
	if err != nil {
		return nil, &ErrDatabase{Op: "read aliases", Err: err}
	}

	defer func() {
		closeErr := rows.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			out, err = nil, &ErrDatabase{Op: "read aliases", Err: closeErr}

			return
		}

		logger.WarnContext(ctx, "closing the rows failed", slog.String("op", "read aliases"), slog.String("error", closeErr.Error()))
	}()

	out = map[string]string{}

	for rows.Next() {
		var name, shown string

		if err := rows.Scan(&name, &shown); err != nil {
			return nil, &ErrDatabase{Op: "read aliases", Err: err}
		}

		out[name] = shown
	}

	if err := rows.Err(); err != nil {
		return nil, &ErrDatabase{Op: "read aliases", Err: err}
	}

	return out, nil
}

func setAlias(ctx context.Context, q querier, name, shown string) error {
	_, err := q.ExecContext(ctx,
		"INSERT INTO aliases (name, shown) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET shown = excluded.shown", name, shown)
	if err != nil {
		return &ErrDatabase{Op: "set alias", Err: err}
	}

	return nil
}

// touched turns a write that changed no row into *valobj.ErrNoEntry.
func touched(res sql.Result, id int64, op string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return &ErrDatabase{Op: op, Err: err}
	}

	if n == 0 {
		return &valobj.ErrNoEntry{ID: id}
	}

	return nil
}
