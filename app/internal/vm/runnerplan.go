// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What a run that is kept, scheduled or copied to a terminal needs besides the list: a name, a time, a command. Plain
// rules, so the window repeats none of them.

var addressInText = regexp.MustCompile(`https?://[^\s"'<>]+`)

// UnreachedHost is the server a step could not reach, read from the problem the run reported ("request failed: Get
// "https://pay.example/charge": dial tcp …"). "" when the problem names none, or the step reached its server and was
// answered badly: only a server that did not answer can be answered from saved responses instead.
func UnreachedHost(code, problem string) string {
	if code != "FLW-HTTP-001" {
		return ""
	}
	raw := addressInText.FindString(problem)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(strings.TrimRight(raw, ").,:;"))
	if err != nil {
		return ""
	}
	return u.Host
}

// FlowPathOf turns the name a person typed for a flow into the path it is saved at: lowercase words joined by dashes.
func FlowPathOf(name string) string {
	var b strings.Builder
	dash := true
	for _, c := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			b.WriteRune(c)
			dash = false
		case c == '/' && !dash:
			b.WriteByte('/')
			dash = true
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-/")
}

// The ways a schedule repeats.
const (
	EveryHour = "hourly"
	EveryDay  = "daily"
	Weekdays  = "weekdays"
	OnDays    = "weekly"
)

// ErrNoDays is why a weekly schedule with no day chosen is refused.
var ErrNoDays = errors.New("choose at least one day")

// RunnerCron is the five-field cron expression for "every hour", "every day at 09:00", "weekdays" or "on the chosen days"
// (0 is Sunday). at is a time of day as 24-hour "HH:MM".
func RunnerCron(every, at string, days []int) (string, error) {
	if every == EveryHour {
		return "0 * * * *", nil
	}
	h, m, ok := strings.Cut(at, ":")
	hour, errH := strconv.Atoi(h)
	minute, errM := strconv.Atoi(m)
	if !ok || errH != nil || errM != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return "", fmt.Errorf("the time %q is not a time of day such as 09:00", at)
	}
	day := "*"
	switch every {
	case EveryDay:
	case Weekdays:
		day = "1-5"
	case OnDays:
		var list []string
		for _, d := range slices.Sorted(slices.Values(days)) {
			if d < 0 || d > 6 {
				return "", fmt.Errorf("day %d is not a day of the week", d)
			}
			if s := strconv.Itoa(d); !slices.Contains(list, s) {
				list = append(list, s)
			}
		}
		if len(list) == 0 {
			return "", ErrNoDays
		}
		day = strings.Join(list, ",")
	default:
		return "", fmt.Errorf("a schedule repeats every hour, every day, on weekdays or on chosen days, not %q", every)
	}
	return fmt.Sprintf("%d %d * * %s", minute, hour, day), nil
}
