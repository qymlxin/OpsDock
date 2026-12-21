package opsgov

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// parsedCron represents a standard 5-field UTC/local cron schedule:
// minute (0-59), hour (0-23), day-of-month (1-31), month (1-12), day-of-week (0-6, 0=Sun).
type parsedCron struct {
	minutes map[int]bool
	hours   map[int]bool
	doms    map[int]bool
	months  map[int]bool
	dows    map[int]bool
}

// ValidateCronExpr validates a 5-field cron expression or standard @-macro.
func ValidateCronExpr(expr string) error {
	_, err := parseCronExpr(expr)
	return err
}

// MatchesCron reports whether time t (truncated to minute granularity) matches expr.
func MatchesCron(expr string, t time.Time) (bool, error) {
	p, err := parseCronExpr(expr)
	if err != nil {
		return false, err
	}
	return p.matches(t), nil
}

// MissedSince scans minute-by-minute between since (exclusive) and now (exclusive),
// bounded to 24 hours, to determine whether a scheduled window was missed while offline.
func MissedSince(expr string, since, now time.Time) (bool, error) {
	p, err := parseCronExpr(expr)
	if err != nil {
		return false, err
	}
	start := since.Truncate(time.Minute).Add(time.Minute)
	end := now.Truncate(time.Minute)
	if !start.Before(end) {
		return false, nil
	}
	if end.Sub(start) > 24*time.Hour {
		start = end.Add(-24 * time.Hour)
	}
	for cur := start; cur.Before(end); cur = cur.Add(time.Minute) {
		if p.matches(cur) {
			return true, nil
		}
	}
	return false, nil
}

func (p *parsedCron) matches(t time.Time) bool {
	return p.minutes[t.Minute()] &&
		p.hours[t.Hour()] &&
		p.doms[t.Day()] &&
		p.months[int(t.Month())] &&
		p.dows[int(t.Weekday())]
}

func parseCronExpr(expr string) (*parsedCron, error) {
	raw := strings.TrimSpace(expr)
	switch strings.ToLower(raw) {
	case "@yearly", "@annually":
		raw = "0 0 1 1 *"
	case "@monthly":
		raw = "0 0 1 * *"
	case "@weekly":
		raw = "0 0 * * 0"
	case "@daily", "@midnight":
		raw = "0 0 * * *"
	case "@hourly":
		raw = "0 * * * *"
	}
	fields := strings.Fields(raw)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields (min hour dom month dow), got %d", len(fields))
	}
	mins, err := parseCronField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("invalid cron minute %q: %w", fields[0], err)
	}
	hrs, err := parseCronField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("invalid cron hour %q: %w", fields[1], err)
	}
	doms, err := parseCronField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("invalid cron day-of-month %q: %w", fields[2], err)
	}
	months, err := parseCronField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("invalid cron month %q: %w", fields[3], err)
	}
	dows, err := parseCronField(fields[4], 0, 7, true)
	if err != nil {
		return nil, fmt.Errorf("invalid cron day-of-week %q: %w", fields[4], err)
	}
	return &parsedCron{
		minutes: mins,
		hours:   hrs,
		doms:    doms,
		months:  months,
		dows:    dows,
	}, nil
}

func parseCronField(field string, minVal, maxVal int, wrapSunday bool) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty segment")
		}
		step := 1
		rangePart := part
		if strings.Contains(part, "/") {
			segs := strings.Split(part, "/")
			if len(segs) != 2 {
				return nil, fmt.Errorf("invalid step syntax %q", part)
			}
			rangePart = segs[0]
			s, err := strconv.Atoi(segs[1])
			if err != nil || s <= 0 {
				return nil, fmt.Errorf("invalid step %q", segs[1])
			}
			step = s
		}
		var lo, hi int
		switch {
		case rangePart == "*" || rangePart == "?":
			lo, hi = minVal, maxVal
			if wrapSunday && hi == 7 {
				hi = 6
			}
		case strings.Contains(rangePart, "-"):
			bounds := strings.Split(rangePart, "-")
			if len(bounds) != 2 {
				return nil, fmt.Errorf("invalid range %q", rangePart)
			}
			a, err := strconv.Atoi(bounds[0])
			if err != nil {
				return nil, fmt.Errorf("invalid range start %q", bounds[0])
			}
			b, err := strconv.Atoi(bounds[1])
			if err != nil {
				return nil, fmt.Errorf("invalid range end %q", bounds[1])
			}
			if a < minVal || b > maxVal || a > b {
				return nil, fmt.Errorf("range %d-%d out of [%d,%d]", a, b, minVal, maxVal)
			}
			lo, hi = a, b
		default:
			v, err := strconv.Atoi(rangePart)
			if err != nil {
				return nil, fmt.Errorf("invalid number %q", rangePart)
			}
			if v < minVal || v > maxVal {
				return nil, fmt.Errorf("value %d out of [%d,%d]", v, minVal, maxVal)
			}
			lo = v
			if strings.Contains(part, "/") {
				hi = maxVal
				if wrapSunday && hi == 7 {
					hi = 6
				}
			} else {
				hi = v
			}
		}
		for v := lo; v <= hi; v += step {
			norm := v
			if wrapSunday && norm == 7 {
				norm = 0
			}
			out[norm] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty field match set")
	}
	return out, nil
}
