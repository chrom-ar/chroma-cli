package collector

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"
)

var relative = regexp.MustCompile(`^(\d+)([smhd])$`)

// isoLayouts are the absolute times --since and --until take.
var isoLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"}

// parseWhen reads --since/--until: 15m, 2h, 1d (that long before now),
// or an ISO 8601 time or date (local time when it has no zone). Anything
// else, an impossible date (2026-02-30) or an absurd span, is a usage
// error naming the flag. It returns the time as ISO 8601 UTC.
func parseWhen(s string, now time.Time, loc *time.Location, flag string) (string, error) {
	bad := func(why string) error {
		return usageError{fmt.Errorf("%s %q: %s; use 15m, 2h, 1d or an ISO time like 2026-11-13T09:00:00Z", flag, s, why)}
	}
	span, ok, err := parseSpan(s)
	switch {
	case errors.Is(err, errTooLong):
		return "", bad("too long ago")
	case err != nil:
		return "", bad(err.Error())
	case ok:
		return iso(now.Add(-span)), nil
	}
	t, ok := parseTime(s, loc)
	if !ok {
		return "", bad("not a time")
	}
	return iso(t), nil
}

var errTooLong = errors.New("too long")

// parseSpan reads 30s, 15m, 2h or 1d; ok says s has that shape, and err
// what's wrong with one that does.
func parseSpan(s string) (span time.Duration, ok bool, err error) {
	m := relative.FindStringSubmatch(s)
	if m == nil {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n < 1 {
		return 0, true, errors.New("not a span")
	}
	unit := map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	if n > math.MaxInt64/int64(unit) || n*int64(unit) > int64(100*365*24*time.Hour) {
		return 0, true, errTooLong
	}
	return time.Duration(n) * unit, true, nil
}

// parseTime reads an ISO 8601 time or date, in loc when it has no zone.
func parseTime(s string, loc *time.Location) (time.Time, bool) {
	for _, layout := range isoLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z07:00") }
