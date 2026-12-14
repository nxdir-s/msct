package domain

import (
	"context"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// NoJournal is a ports.Journal that keeps no log: nothing is written, a
// map name is logged as it is read, and no entry can be renamed, noted or
// deleted. The tools that only read frames wire it where production wires
// Journal.
type NoJournal struct{}

// NewNoJournal builds the journal that keeps no log.
func NewNoJournal() *NoJournal {
	return &NoJournal{}
}

// Tick does nothing.
func (j *NoJournal) Tick(context.Context, valobj.Snapshot, time.Time) error {
	return nil
}

// Flush does nothing.
func (j *NoJournal) Flush(context.Context, time.Time) error {
	return nil
}

// Save has no stretch to save.
func (j *NoJournal) Save(context.Context, time.Time) (valobj.LogSave, error) {
	return valobj.LogSave{Why: valobj.LogSaveNoStretch}, nil
}

// ResetClock does nothing.
func (j *NoJournal) ResetClock() {}

// Canonical is the name as it is.
func (j *NoJournal) Canonical(_ context.Context, name string, _ []string) string {
	return name
}

// Rename finds no entry.
func (j *NoJournal) Rename(_ context.Context, id int64, _ string, _ time.Time) error {
	return &valobj.ErrNoEntry{ID: id}
}

// SetNote finds no entry.
func (j *NoJournal) SetNote(_ context.Context, id int64, _ string, _ time.Time) error {
	return &valobj.ErrNoEntry{ID: id}
}

// Delete finds no entry.
func (j *NoJournal) Delete(_ context.Context, id int64, _ time.Time) error {
	return &valobj.ErrNoEntry{ID: id}
}

// State is a log with nothing going on.
func (j *NoJournal) State(time.Time) valobj.LogState {
	return valobj.LogState{}
}
