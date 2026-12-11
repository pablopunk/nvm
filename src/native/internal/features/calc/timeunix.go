package calc

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	nowInPattern      = regexp.MustCompile(`(?i)^now\s+(?:in|at)\s+(.+)$`)
	unixToDatePattern = regexp.MustCompile(`(?i)^(?:unix|epoch)(?:\s+time)?\s+(-?\d{1,17})$`)
	nowToUnixPattern  = regexp.MustCompile(`(?i)^(?:(?:now|today|current\s+time)\s+(?:to|in|as)\s+(?:unix|epoch)(?:\s+time)?|(?:unix|epoch)\s+(?:now|time))$`)
	dateToUnixPattern = regexp.MustCompile(`(?i)^(\d{4}-\d{2}-\d{2})(?:[ t](\d{2}):(\d{2})(?::(\d{2}))?)?\s+(?:to|in|as)\s+(?:unix|epoch)(?:\s+time)?$`)
)

// millisecondUnixThreshold is the size from which a unix number counts as milliseconds: in seconds it would be a date
// past the year 5000.
const millisecondUnixThreshold = 1e11

// unixDisplayLayout writes an instant for people: weekday, date, clock with seconds and zone.
const unixDisplayLayout = "Mon, Jan 2 2006 15:04:05 MST"

// looksLikeUnixOrNow reports whether an expression is a "now in <zone>" or unix time question.
func looksLikeUnixOrNow(expression string) bool {
	trimmed := strings.TrimSpace(expression)
	return nowInPattern.MatchString(trimmed) || unixToDatePattern.MatchString(trimmed) ||
		nowToUnixPattern.MatchString(trimmed) || dateToUnixPattern.MatchString(trimmed)
}

// calculateNowOrUnix answers "now in tokyo", "unix 1700000000", "now to unix" and "2026-01-01 12:00 to unix".
func (c *Calculator) calculateNowOrUnix(expression, query string) (Result, bool) {
	trimmed := strings.TrimSpace(expression)
	now := c.clock.Now()
	if nowToUnixPattern.MatchString(trimmed) {
		return unixNumberResult(query, trimmed, now), true
	}
	if groups := nowInPattern.FindStringSubmatch(trimmed); groups != nil {
		name, loc, ok := c.zones.zoneForAlias(groups[1])
		if !ok {
			return Result{}, false
		}
		return nowResult(query, trimmed, now, loc, name), true
	}
	if groups := unixToDatePattern.FindStringSubmatch(trimmed); groups != nil {
		return c.unixDateResult(query, trimmed, groups[1])
	}
	if groups := dateToUnixPattern.FindStringSubmatch(trimmed); groups != nil {
		instant, ok := c.parseLocalDateTime(groups)
		if !ok {
			return Result{}, false
		}
		return unixNumberResult(query, trimmed, instant), true
	}
	return Result{}, false
}

// parseLocalDateTime reads the date and optional clock of a "to unix" question in the calculator's zone.
func (c *Calculator) parseLocalDateTime(groups []string) (time.Time, bool) {
	day, err := time.ParseInLocation(isoDateLayout, groups[1], c.zone)
	if err != nil {
		return time.Time{}, false
	}
	hour, minute, second := parseSmallInt(groups[2]), parseSmallInt(groups[3]), parseSmallInt(groups[4])
	if hour > 23 || minute > 59 || second > 59 {
		return time.Time{}, false
	}
	instant, ok := instantForZonedTime(c.zone, day.Year(), day.Month(), day.Day(), hour, minute)
	return instant.Add(time.Duration(second) * time.Second), ok
}

// nowResult is the current date and clock in a zone.
func nowResult(query, expression string, now time.Time, loc *time.Location, zone string) Result {
	local := now.In(loc)
	r := newResult(KindTimezone, strings.TrimSpace(query), expression, float64(now.UnixMilli()), local.Format("2006-01-02 15:04"), local.Format("Mon, Jan 2 15:04 MST"), "Now in "+zone)
	r.Timezone = zone
	r.Date = local.Format(isoDateLayout)
	return describe(r)
}

// unixDateResult is the date a unix timestamp names, in the calculator's zone, with the UTC form as a detail. A value
// of 1e11 or more is read as milliseconds.
func (c *Calculator) unixDateResult(query, expression, digits string) (Result, bool) {
	number, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return Result{}, false
	}
	instant := time.Unix(number, 0)
	unit := "seconds"
	if number >= millisecondUnixThreshold || number <= -millisecondUnixThreshold {
		instant = time.UnixMilli(number)
		unit = "milliseconds"
	}
	local := instant.In(c.zone)
	r := newResult(KindDate, strings.TrimSpace(query), expression, float64(instant.Unix()), local.Format(time.RFC3339), local.Format(unixDisplayLayout), "Unix time in "+unit)
	r.Date = local.Format(isoDateLayout)
	r.Extra = []DetailLine{{Label: "UTC", Value: instant.UTC().Format(unixDisplayLayout)}}
	return describe(r), true
}

// unixNumberResult is the unix timestamp of an instant, in seconds, with the milliseconds as a detail.
func unixNumberResult(query, expression string, instant time.Time) Result {
	seconds := strconv.FormatInt(instant.Unix(), 10)
	r := newResult(KindDate, strings.TrimSpace(query), expression, float64(instant.Unix()), seconds, seconds, "Unix time in seconds")
	r.Extra = []DetailLine{{Label: "Milliseconds", Value: strconv.FormatInt(instant.UnixMilli(), 10)}}
	return describe(r)
}
