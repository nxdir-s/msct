package windowmatch

import (
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Candidate is one window with what the matching rule made of it.
type Candidate struct {
	Window entity.Window
	// Named is true when the owner or the title contains one of the
	// rule's Contains, whatever else the rule then made of the window, and
	// TitleOnly when only the title does and the rule takes no window by
	// its title (seen, and not taken).
	Named     bool
	TitleOnly bool
	// Accepted is true when the window could be the game.
	Accepted bool
	// Picked is true for the one window Pick picks (the one a
	// ports.Windows Find returns).
	Picked bool
	// Reason says why the window was accepted or turned down.
	Reason string
}

// verdict is the rule's answer for one window.
type verdict struct {
	ok     bool
	reason string
	// titleOnly is true for a window named like the game in its title
	// alone, which the rule does not take.
	titleOnly bool
}

// judge applies the rule to one window, the size test included, with the
// constants taken from m. With TitleOff, a window whose title alone names
// the game is turned down.
func judge(w *entity.Window, m *valobj.WindowMatch, ownPID int32) verdict {
	if m.ID != 0 {
		if w.ID == m.ID {
			return verdict{ok: true, reason: "picked by window id"}
		}

		return verdict{ok: false, reason: "not the picked window id"}
	}

	if w.Layer < 0 {
		return verdict{ok: false, reason: "layer below 0"}
	}

	if w.PID == ownPID {
		return verdict{ok: false, reason: "msct's own window"}
	}

	owner := strings.ToLower(w.Owner)

	for i := range m.Deny {
		if owner == strings.ToLower(m.Deny[i]) {
			return verdict{ok: false, reason: "owner '" + w.Owner + "' is on the deny-list"}
		}
	}

	needle, ok := contains(owner, m.Contains)
	if ok {
		if w.Layer > m.OwnerMaxLayer {
			return verdict{ok: false, reason: "owner contains '" + needle + "' but layer is above " + strconv.Itoa(m.OwnerMaxLayer)}
		}

		if small(w, m) {
			return verdict{ok: false, reason: "owner contains '" + needle + "' but the window is smaller than " + minSize(m)}
		}

		return verdict{ok: true, reason: "owner contains '" + needle + "'"}
	}

	needle, ok = contains(strings.ToLower(w.Title), m.Contains)
	if ok {
		if m.TitleMaxLayer == valobj.TitleOff {
			return verdict{ok: false, reason: titleOnly(needle), titleOnly: true}
		}

		if w.Layer > m.TitleMaxLayer {
			return verdict{ok: false, reason: "title contains '" + needle + "' but layer is above " + strconv.Itoa(m.TitleMaxLayer)}
		}

		if small(w, m) {
			return verdict{ok: false, reason: "title contains '" + needle + "' but the window is smaller than " + minSize(m)}
		}

		return verdict{ok: true, reason: "title contains '" + needle + "'"}
	}

	return verdict{ok: false, reason: "neither owner nor title matches"}
}

// titleOnly is the reason a window named like the game only in its title is
// not taken: msct's own rule (valobj.DefaultWindowMatch).
func titleOnly(needle string) string {
	return "title contains '" + needle + "' but the owner does not: a title alone never picks the game (Pick window can)"
}

// contains reports the first of needles found in text, both compared in
// lower case with spaces removed. text must already be lower case.
func contains(text string, needles []string) (string, bool) {
	text = strings.ReplaceAll(text, " ", "")

	for i := range needles {
		needle := strings.ReplaceAll(strings.ToLower(needles[i]), " ", "")
		if len(needle) != 0 && strings.Contains(text, needle) {
			return needles[i], true
		}
	}

	return "", false
}

func small(w *entity.Window, m *valobj.WindowMatch) bool {
	return w.Width < m.MinWidth || w.Height < m.MinHeight
}

func minSize(m *valobj.WindowMatch) string {
	return strconv.FormatFloat(m.MinWidth, 'f', -1, 64) + "x" + strconv.FormatFloat(m.MinHeight, 'f', -1, 64)
}

// Pick returns the index of the game window among windows: of the accepted
// ones the largest on screen, or the largest of all when none is on screen.
// Of two equally large windows the earlier one, which is the one in front,
// wins.
func Pick(windows []entity.Window, m *valobj.WindowMatch, ownPID int32) (int, bool) {
	best, found := 0, false

	for i := range windows {
		w := &windows[i]

		if !judge(w, m, ownPID).ok {
			continue
		}

		if !found || better(w, &windows[best]) {
			best, found = i, true
		}
	}

	return best, found
}

// better reports whether w beats the best window so far.
func better(w, best *entity.Window) bool {
	if w.OnScreen != best.OnScreen {
		return w.OnScreen
	}

	return w.Width*w.Height > best.Width*best.Height
}

// Explain is Pick with every window's verdict kept.
func Explain(windows []entity.Window, m *valobj.WindowMatch, ownPID int32) []Candidate {
	out := make([]Candidate, len(windows))

	for i := range windows {
		v := judge(&windows[i], m, ownPID)
		_, owner := contains(strings.ToLower(windows[i].Owner), m.Contains)
		_, title := contains(strings.ToLower(windows[i].Title), m.Contains)

		out[i] = Candidate{Window: windows[i], Named: owner || title, Accepted: v.ok, Reason: v.reason,
			TitleOnly: v.titleOnly}
	}

	i, ok := Pick(windows, m, ownPID)
	if ok {
		out[i].Picked = true
	}

	return out
}
