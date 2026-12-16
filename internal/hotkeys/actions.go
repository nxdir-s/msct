package hotkeys

import (
	"context"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// ErrUnknownAction is a hotkey press for an action msct does not have.
type ErrUnknownAction struct {
	Action entity.HotkeyAction
}

func (e *ErrUnknownAction) Error() string {
	return "no hotkey action '" + string(e.Action) + "'"
}

// do is what a press of action's key does, through the API: Start or Pause
// as the session stands, "Save to log", Reset, and "Log this run" and "No
// Reset" switched.
// The log hotkey and click-through switch a stored setting, which the
// overlay follows: the log's drawer (LogOpen; where the card has no room for
// the drawer, the overlay opens its full log instead) and click-through.
// What the session stands at is the last Snapshot; before the first one the
// session is taken as not started, logging and without No Reset, as it
// starts.
func do(ctx context.Context, api ports.API, action entity.HotkeyAction) error {
	switch action {
	case entity.HotkeyStart:
		snap, err := snapshot(ctx, api)
		if err != nil {
			return err
		}

		if snap.Started {
			return api.Pause(ctx)
		}

		return api.Start(ctx)
	case entity.HotkeySave:
		return api.SaveLog(ctx)
	case entity.HotkeyReset:
		return api.Reset(ctx)
	case entity.HotkeySkip:
		snap, err := snapshot(ctx, api)
		if err != nil {
			return err
		}

		return api.SetLogRun(ctx, !snap.LogRun)
	case entity.HotkeyNoReset:
		snap, err := snapshot(ctx, api)
		if err != nil {
			return err
		}

		return api.SetNoReset(ctx, !snap.NoReset)
	case entity.HotkeyLog:
		return change(ctx, api, func(s *entity.Settings) { s.LogOpen = !s.LogOpen })
	case entity.HotkeyClickThrough:
		return change(ctx, api, func(s *entity.Settings) { s.ClickThrough = !s.ClickThrough })
	default:
		return &ErrUnknownAction{Action: action}
	}
}

// snapshot is the last Snapshot, or the session as it starts when there is
// none yet.
func snapshot(ctx context.Context, api ports.API) (*valobj.Snapshot, error) {
	snap, err := api.Snapshot(ctx)
	if err != nil {
		return nil, err
	}

	if snap == nil {
		return &valobj.Snapshot{LogRun: true}, nil
	}

	return snap, nil
}

// change stores the settings with one change: read, changed and written,
// so that nothing else stored in the meantime is lost.
func change(ctx context.Context, api ports.API, edit func(s *entity.Settings)) error {
	stored, err := api.Settings(ctx)
	if err != nil {
		return err
	}

	edit(stored)

	return api.SaveSettings(ctx, stored)
}
