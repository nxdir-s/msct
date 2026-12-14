package valobj

// CommandKind names what a Command asks the engine to do.
type CommandKind uint8

const (
	CommandNone CommandKind = iota
	// CommandStart starts or resumes counting.
	CommandStart
	// CommandPause stops counting until the next Start.
	CommandPause
	// CommandReset clears the session's numbers.
	CommandReset
	// CommandSetNoReset switches "No Reset" (numbers carry on across
	// maps) to Command.On.
	CommandSetNoReset
	// CommandSetLogRun switches "Log this run" to Command.On.
	CommandSetLogRun
	// CommandSetLevel sets the character's level to Command.Level, for a
	// bar that shows only the percentage.
	CommandSetLevel
	// CommandSelectArea tells the screen to read the EXP bar inside
	// Command.Area. An empty area goes back to searching.
	CommandSelectArea
	// CommandPickWindow makes Command.Match the game window rule.
	CommandPickWindow
	// CommandRenameMap renames the map of log entry Command.EntryID to
	// Command.Text.
	CommandRenameMap
	// CommandSetNote sets the note of log entry Command.EntryID to
	// Command.Text.
	CommandSetNote
	// CommandDeleteEntry deletes log entry Command.EntryID.
	CommandDeleteEntry
	// CommandApplySettings tells the engine that the stored settings
	// changed; it reads them again through the Settings domain.
	CommandApplySettings
	// CommandSaveLog writes the log's stretch going on now, even a short
	// one, then clears the session as CommandReset does.
	CommandSaveLog
)

// String names the kind, for logs and errors.
func (k CommandKind) String() string {
	switch k {
	case CommandStart:
		return "start"
	case CommandPause:
		return "pause"
	case CommandReset:
		return "reset"
	case CommandSetNoReset:
		return "set-no-reset"
	case CommandSetLogRun:
		return "set-log-run"
	case CommandSetLevel:
		return "set-level"
	case CommandSelectArea:
		return "select-area"
	case CommandPickWindow:
		return "pick-window"
	case CommandRenameMap:
		return "rename-map"
	case CommandSetNote:
		return "set-note"
	case CommandDeleteEntry:
		return "delete-entry"
	case CommandApplySettings:
		return "apply-settings"
	case CommandSaveLog:
		return "save-log"
	default:
		return "none"
	}
}

// Command is one write from the overlay or a hotkey. The API adapter submits
// it to the engine's mailbox, and the engine runs it between two looks,
// stamped with its own clock. Kind says which of the other fields are used.
type Command struct {
	Kind    CommandKind
	On      bool
	Level   int
	Area    Rect
	Match   WindowMatch
	EntryID int64
	Text    string
}
