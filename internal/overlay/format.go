package overlay

import (
	"math"
	"strconv"
	"strings"
)

const (
	// dash stands for a number that is not known, and approx goes in
	// front of one worked out from a percentage alone.
	dash   string = "—"
	approx string = "≈"
)

// groupDigits writes n with a comma between every three digits.
func groupDigits(n int64) string {
	digits := strconv.FormatInt(n, 10)

	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}

	var out strings.Builder

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte(',')
		}

		out.WriteByte(digits[i])
	}

	return sign + out.String()
}

// fmtNum is a whole number with thousands separators: 15429.4 is "15,429".
// An unknown number is the caller's to show as a dash.
func fmtNum(n float64) string {
	return groupDigits(int64(math.RoundToEven(n)))
}

// fmtShort shortens a big number to two decimals and a letter: 1234567 is
// "1.23M".
func fmtShort(n float64) string {
	steps := [4]float64{1e12, 1e9, 1e6, 1e3}
	letters := [4]string{"T", "B", "M", "K"}

	for i := range steps {
		if math.Abs(n) >= steps[i] {
			return strconv.FormatFloat(n/steps[i], 'f', 2, 64) + letters[i]
		}
	}

	return fmtNum(n)
}

// fmtCompact is a number shortened to three figures, as the docked card
// and its drawer show it: "412K", "24.6K", "1.24M", "950". It is
// msct's own, for the card's narrow columns.
func fmtCompact(n float64) string {
	steps := [4]float64{1e12, 1e9, 1e6, 1e3}
	letters := [4]string{"T", "B", "M", "K"}

	for i := range steps {
		v := n / steps[i]
		if math.Abs(v) < 1 {
			continue
		}

		decimals := 0

		switch {
		case math.Abs(v) < 9.995:
			decimals = 2
		case math.Abs(v) < 99.95:
			decimals = 1
		}

		if math.Abs(v) >= 999.5 && i > 0 {
			// Rounds up to a thousand: one letter up.
			return strconv.FormatFloat(n/steps[i-1], 'f', 2, 64) + letters[i-1]
		}

		return strconv.FormatFloat(v, 'f', decimals, 64) + letters[i]
	}

	return strconv.FormatFloat(n, 'f', 0, 64)
}

// approxNum is a number as shown: with the approx sign in front when it was
// worked out from a percentage alone. A very big one is shortened, so the
// sign never makes it run out of its box.
func approxNum(n float64, estimated bool) string {
	if !estimated {
		return fmtNum(n)
	}

	if math.Abs(n) < 10_000_000 {
		return approx + fmtNum(n)
	}

	return approx + fmtShort(n)
}

// fmtEta is a time to wait, the way people say it: "36 min", "2 h 05 min".
// It is false when the time is unknown or too far off to say.
func fmtEta(seconds float64) (string, bool) {
	if math.IsNaN(seconds) || seconds < 0 || seconds >= 100*3600 {
		return "", false
	}

	minutes := int(seconds / 60)

	switch {
	case minutes < 1:
		return "under 1 min", true
	case minutes < 60:
		return strconv.Itoa(minutes) + " min", true
	default:
		return strconv.Itoa(minutes/60) + " h " + twoDigits(minutes%60) + " min", true
	}
}

// fmtDur is a length of time as a clock: "0:25:07".
func fmtDur(seconds float64) string {
	if math.IsNaN(seconds) || seconds < 0 || seconds > 99*3600 {
		return dash
	}

	s := int(seconds)

	return strconv.Itoa(s/3600) + ":" + twoDigits(s%3600/60) + ":" + twoDigits(s%60)
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}

	return strconv.Itoa(n)
}

// fmtPercent is a percentage with the given number of decimals: "61.0%".
func fmtPercent(p float64, decimals int) string {
	return strconv.FormatFloat(p, 'f', decimals, 64) + "%"
}

// signed is a count with its sign in front, shortened when it is big:
// "+2.40K", "-600", "+0".
func signed(n int64) string {
	if n < 0 {
		return fmtShort(float64(n))
	}

	return "+" + fmtShort(float64(n))
}
