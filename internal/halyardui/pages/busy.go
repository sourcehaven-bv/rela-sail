package pages

import (
	"strconv"
	"time"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// busyText uses only the sessions rela disclosed on this row. The time
// shown is the age at the last page read.
func busyText(runs []v1.BusyChannel) string {
	if len(runs) == 0 {
		return ""
	}
	run := runs[0]
	text := orStr(run.Label, run.State)
	if start, err := time.Parse(time.RFC3339, run.Since); err == nil {
		age := max(0, time.Since(start))
		unit, suffix := time.Minute, "m"
		if age >= 24*time.Hour {
			unit, suffix = 24*time.Hour, "d"
		} else if age >= time.Hour {
			unit, suffix = time.Hour, "h"
		}
		text += " · " + strconv.Itoa(int(age/unit)) + suffix
	}
	if len(runs) > 1 {
		text += " +" + strconv.Itoa(len(runs)-1)
	}
	return text
}
