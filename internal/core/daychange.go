package core

import "time"

// DayChanged reports whether cur falls on a different local calendar day than
// prev. A zero prev (the first line of a buffer) is never a change.
func DayChanged(prev, cur time.Time) bool {
	if prev.IsZero() || cur.IsZero() {
		return false
	}
	py, pm, pd := prev.Local().Date()
	cy, cm, cd := cur.Local().Date()
	return py != cy || pm != cm || pd != cd
}

// DayLabel is the shared text of a date-change line, used by every frontend
// and every connection type: "Day changed to Wednesday, 11 November 2026".
func DayLabel(t time.Time) string {
	return "Day changed to " + t.Local().Format("Monday, 2 January 2006")
}
