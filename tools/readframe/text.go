package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

const (
	// What "map" and "job" say when no text was asked for at all.
	whyTextOff string = "text recognition is off (-vision asks macOS)"
	whyNoLine  string = "no EXP line to measure the interface by"

	// The pictures -text-debug writes of one file.
	mapPicture string = ".map.png"
	jobPicture string = ".job.png"
)

// textOut is what a look at the map name or at the class gave: the text,
// or why there is none; where it was looked for (the minimap's info box,
// for the map) and the line that was shown to the recognizer; how many of
// the tries gave the text.
type textOut struct {
	Text         *string  `json:"text"`
	Why          string   `json:"why,omitempty"`
	Box          *rectOut `json:"box,omitempty"`
	Line         *rectOut `json:"line,omitempty"`
	Votes        int      `json:"votes"`
	Tries        int      `json:"tries"`
	Milliseconds float64  `json:"ms"`
	Debug        string   `json:"debug,omitempty"`
}

// withText puts the map name and class readers into the reader, over the
// given text recognizer. A nil one reads no text: the boxes and lines are
// still found.
func (rd reader) withText(recognizer ports.TextRecognizer) reader {
	text := domain.NewTextReader(rd.rules, recognizer)

	rd.mapName = domain.NewMapName(rd.rules, text, domain.NewMaps(rd.rules, entity.DefaultMaps()))
	rd.jobName = domain.NewJobName(rd.rules, text, entity.DefaultJobs())

	return rd
}

// readMap finds the minimap's info box in the part of the picture the look
// loop searches, and reads the map name in it.
func (rd reader) readMap(frame *valobj.Frame, glyph float64, debug string) *textOut {
	started := time.Now()
	out := &textOut{}

	area := valobj.Rect{
		W: int(float64(frame.Width) * rd.rules.Screen.MapSearchAcross),
		H: int(float64(frame.Height) * rd.rules.Screen.MapSearchDown),
	}

	box, ok := rd.mapName.FindBox(frame, area, glyph)
	if !ok {
		out.Why = "the minimap's info box was not found"
		out.Milliseconds = since(started)

		return out
	}

	out.Box = &rectOut{box.X, box.Y, box.W, box.H}

	look, err := rd.mapName.Read(context.Background(), frame, box, glyph, started)
	out.fill(look, err)
	out.Milliseconds = since(started)

	// Only the info box is ever written: the minimap under it shows
	// other players as dots, and nothing else of the picture is text of
	// the map.
	out.save(frame, box, debug, mapPicture)

	return out
}

// readJob reads the class left of the EXP number, which starts at start.
func (rd reader) readJob(frame *valobj.Frame, start valobj.PointF, glyph float64, debug string) *textOut {
	started := time.Now()
	out := &textOut{}

	look, err := rd.jobName.Read(context.Background(), frame, start, glyph, started)
	out.fill(look, err)
	out.Milliseconds = since(started)

	// Only the class word: the row under it is the character's name.
	out.save(frame, look.Line, debug, jobPicture)

	return out
}

// fill puts a look into the output.
func (t *textOut) fill(look valobj.TextLook, err error) {
	t.Votes, t.Tries, t.Why = look.Votes, look.Tries, look.Why

	if !look.Line.Empty() {
		t.Line = &rectOut{look.Line.X, look.Line.Y, look.Line.W, look.Line.H}
	}

	var unsupported *valobj.ErrUnsupported

	switch {
	case errors.As(err, &unsupported):
		t.Why = whyTextOff
	case err != nil:
		t.Why = err.Error()
	case len(look.Text) != 0:
		t.Text = &look.Text
	}
}

// save writes the part of the frame that was looked at, when a folder for
// such pictures was given.
func (t *textOut) save(frame *valobj.Frame, part valobj.Rect, target, suffix string) {
	if len(target) == 0 || part.Empty() {
		return
	}

	view, ok := pixel.View(frame, pixel.Clip(part, frame.Width, frame.Height))
	if !ok {
		return
	}

	path := target + suffix

	if err := frames.SavePNG(path, view); err != nil {
		t.Why = strings.TrimSpace(t.Why + " (" + err.Error() + ")")

		return
	}

	t.Debug = path
}

// textDebugPath is where the pictures of one file's map box and class
// label go, without their endings: the file's name in the folder.
func textDebugPath(dir, file string) string {
	if len(dir) == 0 {
		return ""
	}

	base := filepath.Base(file)

	return filepath.Join(dir, strings.TrimSuffix(base, filepath.Ext(base)))
}
