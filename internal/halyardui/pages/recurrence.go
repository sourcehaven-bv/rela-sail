package pages

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Summarize the rules produced by the editor. Leave any extra constraints
// visible verbatim instead of presenting an incomplete schedule.
var simpleRule = regexp.MustCompile(`^(?:DTSTART:([0-9]{8})T000000Z\r?\n)?(?:RRULE:)?FREQ=(DAILY|WEEKLY|MONTHLY|YEARLY)(?:;INTERVAL=([1-9][0-9]{0,8}))?(?:;BYDAY=([A-Z,]+))?(?:;BYMONTH=([1-9]|1[012]))?(?:;BYMONTHDAY=([1-9]|[12][0-9]|3[01]))?$`)

func shownRecurrence(l Lang, raw string) string {
	m := simpleRule.FindStringSubmatch(raw)
	if m == nil {
		return raw
	}
	freq := m[2]
	if m[4] != "" && freq != "WEEKLY" || m[5] != "" && freq != "YEARLY" || m[6] != "" && freq != "YEARLY" && freq != "MONTHLY" {
		return raw
	}
	names := map[string]string{"DAILY": "Daily", "WEEKLY": "Weekly", "MONTHLY": "Monthly", "YEARLY": "Yearly"}
	units := map[string]string{"DAILY": "days", "WEEKLY": "weeks", "MONTHLY": "months", "YEARLY": "years"}
	every, from, day, months := "Every ", "from ", "day ", monthsEN
	if l == LangNL {
		names = map[string]string{"DAILY": "Dagelijks", "WEEKLY": "Wekelijks", "MONTHLY": "Maandelijks", "YEARLY": "Jaarlijks"}
		units = map[string]string{"DAILY": "dagen", "WEEKLY": "weken", "MONTHLY": "maanden", "YEARLY": "jaar"}
		every, from, day, months = "Elke ", "vanaf ", "dag ", monthsNL
	}
	label := names[freq]
	if m[3] != "" && m[3] != "1" {
		label = every + m[3] + " " + units[freq]
	}
	parts := []string{label}
	if m[4] != "" {
		var days []string
		for _, d := range strings.Split(m[4], ",") {
			i, ok := map[string]time.Weekday{"MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday, "SU": time.Sunday}[d]
			if !ok {
				return raw
			}
			name := i.String()[:3]
			if l == LangNL {
				name = weekdaysNL[i]
			}
			days = append(days, name)
		}
		parts = append(parts, strings.Join(days, ", "))
	}
	if m[5] != "" {
		n, _ := strconv.Atoi(m[5])
		month := months[n-1]
		if m[6] != "" {
			month = m[6] + " " + month
		}
		parts = append(parts, month)
	} else if m[6] != "" {
		parts = append(parts, day+m[6])
	}
	if m[1] != "" {
		d, err := time.Parse("20060102", m[1])
		if err != nil {
			return raw
		}
		parts = append(parts, from+fmtDate(l, d))
	}
	return strings.Join(parts, " · ")
}
