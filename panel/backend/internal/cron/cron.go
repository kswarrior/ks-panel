// Package cron is a minimal 5-field cron expression scheduler used by the
// panel's automation runner. We avoid pulling in a third-party cron library
// (the project pins deps tightly) and implement exactly the subset
// automation jobs need: numbers, ranges (n-m), steps (n/m), lists (a,b,c),
// '*' and '*/k'.
//
// Fields: minute hour day-of-month month day-of-week.
// Next(now) returns the earliest time strictly after `now` matching the
// expression, checked minute-by-minute (worst-case ~3.1M iterations at the
// 6-year horizon — still trivial next to the 60s scheduler tick, and the
// horizon covers the 4-year Feb-29 leap cycle so leap-day schedules resolve
// instead of mis-arming as zero). Sub-minute precision is intentionally
// unsupported.
package cron

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// fieldLimit bounded by 5-field cron semantics.
type fieldLimit struct{ lo, hi int }

var (
	minuteFL = fieldLimit{0, 59}
	hourFL   = fieldLimit{0, 23}
	domFL    = fieldLimit{1, 31}
	monthFL  = fieldLimit{1, 12}
	dowFL    = fieldLimit{0, 6} // 0 = Sunday
)

// checkRange fails closed on any value outside the field's legal range.
func checkRange(v int, lim fieldLimit, what string) error {
	if v < lim.lo || v > lim.hi {
		return fmt.Errorf("value %d out of range [%d-%d] for %s", v, lim.lo, lim.hi, what)
	}
	return nil
}

// Schedule is a parsed 5-field cron expression.
type Schedule struct {
	minute, hour, dom, month, dow bitmap
}

type bitmap uint64

func (b bitmap) has(v int) bool { return b&(1<<uint(v)) != 0 }
func (b *bitmap) set(v int)     { *b |= 1 << uint(v) }

// parseField accepts one cron field with the rich syntax. Returns a bitmap
// over the field's range or an error.
func parseField(s string, lim fieldLimit) (bitmap, error) {
	if s == "" {
		return 0, errors.New("empty field")
	}
	if s == "*" {
		var b bitmap
		for i := lim.lo; i <= lim.hi; i++ {
			b.set(i)
		}
		return b, nil
	}
	var b bitmap
	// comma list — recurse per element.
	if strings.Contains(s, ",") {
		for _, part := range strings.Split(s, ",") {
			p, err := parseField(part, lim)
			if err != nil {
				return 0, err
			}
			b |= p
		}
		return b, nil
	}
	// step syntax: <range|*>/<step>
	if strings.Contains(s, "/") {
		parts := strings.SplitN(s, "/", 2)
		base := parts[0]
		step, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || step <= 0 {
			return 0, fmt.Errorf("invalid step %q", parts[1])
		}
		lo, hi := lim.lo, lim.hi
		if base != "*" {
			if strings.Contains(base, "-") {
				rp := strings.SplitN(base, "-", 2)
				lo, err = strconv.Atoi(strings.TrimSpace(rp[0]))
				if err != nil {
					return 0, err
				}
				hi, err = strconv.Atoi(strings.TrimSpace(rp[1]))
				if err != nil {
					return 0, err
				}
			} else {
				v, err := strconv.Atoi(strings.TrimSpace(base))
				if err != nil {
					return 0, err
				}
				lo = v
			}
		}
		if lo < lim.lo || hi > lim.hi || lo > hi {
			return 0, fmt.Errorf("range %d-%d out of bounds [%d-%d]", lo, hi, lim.lo, lim.hi)
		}
		for i := lo; i <= hi; i += step {
			b.set(i)
		}
		if b == 0 {
			return 0, fmt.Errorf("empty schedule field %q", s)
		}
		return b, nil
	}
	// range syntax: lo-hi
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		lo, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			return 0, err
		}
		hi, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			return 0, err
		}
		if lo < lim.lo || hi > lim.hi || lo > hi {
			return 0, fmt.Errorf("range %d-%d out of bounds [%d-%d]", lo, hi, lim.lo, lim.hi)
		}
		for i := lo; i <= hi; i++ {
			b.set(i)
		}
		return b, nil
	}
	// bare number
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, err
	}
	if err := checkRange(v, lim, s); err != nil {
		return 0, err
	}
	b.set(v)
	return b, nil
}

// Parse decodes a 5-field cron expression into a Schedule.
func Parse(expr string) (*Schedule, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron: expected 5 fields, got %d", len(fields))
	}
	var s Schedule
	var err error
	if s.minute, err = parseField(fields[0], minuteFL); err != nil {
		return nil, err
	}
	if s.hour, err = parseField(fields[1], hourFL); err != nil {
		return nil, err
	}
	if s.dom, err = parseField(fields[2], domFL); err != nil {
		return nil, err
	}
	if s.month, err = parseField(fields[3], monthFL); err != nil {
		return nil, err
	}
	if s.dow, err = parseField(fields[4], dowFL); err != nil {
		return nil, err
	}
	return &s, nil
}

// matches reports whether t satisfies all five field masks. We follow Vixie
// cron behaviour for the dom/dow OR rule: when both are restricted (!= full
// range), a match on EITHER is enough; when one is full-range, the other is
// the sole gate.
func (s *Schedule) matches(t time.Time) bool {
	mi, hh, dom, mon, dow := t.Minute(), t.Hour(), t.Day(), int(t.Month()), int(t.Weekday())
	if !s.minute.has(mi) {
		return false
	}
	if !s.hour.has(hh) {
		return false
	}
	if !s.month.has(mon) {
		return false
	}
	// dom/dow OR semantics (Vixie cron): if both are restricted, match on
	// either; if only one is restricted, that one is the gate.
	domR := s.domRestricted()
	dowR := s.dowRestricted()
	if domR && dowR {
		return s.dom.has(dom) || s.dow.has(dow)
	}
	if domR {
		return s.dom.has(dom)
	}
	if dowR {
		return s.dow.has(dow)
	}
	return true
}

// "restricted" = at least one bit outside the full range is unset, OR the
// mask doesn't cover the whole range. Using a helper set keeps it cheap.
func (s *Schedule) domRestricted() bool {
	for i := domFL.lo; i <= domFL.hi; i++ {
		if !s.dom.has(i) {
			return true
		}
	}
	return false
}

func (s *Schedule) dowRestricted() bool {
	for i := dowFL.lo; i <= dowFL.hi; i++ {
		if !s.dow.has(i) {
			return true
		}
	}
	return false
}

// Next returns the earliest time strictly after `from` (UTC-agnostic, the
// scheduler always ticks in UTC) that satisfies the schedule. We sweep
// minute-by-minute, which is fine-grained enough since the scheduler runs at
// a 1-minute cadence.
func (s *Schedule) Next(from time.Time) time.Time {
	// Round up to the next minute boundary.
	t := from.Truncate(time.Minute).Add(time.Minute)
	// Cap iterations at ~6 years so a bad expression can't loop forever
	// while still covering the 4-year Feb-29 leap cycle.
	limit := t.AddDate(6, 0, 0)
	for t.Before(limit) {
		if s.matches(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}

// ResolveLocation maps a job timezone to a *time.Location. Empty means the
// panel host's local zone (the historical behaviour before per-job zones);
// aliases like UTC/GMT are accepted by time.LoadLocation. The name length is
// capped so a hostile payload can't make the loader chew on garbage.
func ResolveLocation(tz string) (*time.Location, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return time.Local, nil
	}
	if len(tz) > 64 {
		return nil, fmt.Errorf("timezone name too long (max 64)")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", tz)
	}
	return loc, nil
}

// ParseLocation is the common "parse + resolve" pair used by write paths.
func ParseLocation(tz string) (*time.Location, error) { return ResolveLocation(tz) }

// NextIn parses expression, resolves the timezone and returns the earliest
// matching instant strictly after from, normalised to UTC. An empty
// expression is on-demand and returns the zero time with no error.
func NextIn(expr, tz string, from time.Time) (time.Time, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return time.Time{}, nil
	}
	s, err := Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	loc, err := ResolveLocation(tz)
	if err != nil {
		return time.Time{}, err
	}
	n := s.Next(from.In(loc))
	if n.IsZero() {
		return time.Time{}, fmt.Errorf("schedule %q never occurs", expr)
	}
	return n.UTC(), nil
}

// NextNIn returns up to n upcoming instants for the expression/timezone.
// Parse/timezone errors are returned; a schedule that cannot match yields a
// shorter (possibly empty) slice.
func NextNIn(expr, tz string, from time.Time, n int) ([]time.Time, error) {
	if n <= 0 {
		return []time.Time{}, nil
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return []time.Time{}, nil
	}
	s, err := Parse(expr)
	if err != nil {
		return nil, err
	}
	loc, err := ResolveLocation(tz)
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, n)
	cur := from.In(loc)
	for len(out) < n {
		next := s.Next(cur)
		if next.IsZero() {
			break
		}
		out = append(out, next.UTC())
		cur = next
	}
	return out, nil
}

var cronMonthNames = []string{"", "January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December"}

var cronDayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func bitsOf(b bitmap, lim fieldLimit) []int {
	out := make([]int, 0, lim.hi-lim.lo+1)
	for i := lim.lo; i <= lim.hi; i++ {
		if b.has(i) {
			out = append(out, i)
		}
	}
	return out
}

func fullMask(lim fieldLimit) bitmap {
	var b bitmap
	for i := lim.lo; i <= lim.hi; i++ {
		b.set(i)
	}
	return b
}

func isFullMask(b bitmap, lim fieldLimit) bool { return b == fullMask(lim) }

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func joinNames(v []int, names []string) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = names[n]
	}
	return strings.Join(parts, ", ")
}

func joinRanges(v []int) string {
	if len(v) == 0 {
		return ""
	}
	var parts []string
	start, prev := v[0], v[0]
	flush := func() {
		if start == prev {
			parts = append(parts, strconv.Itoa(start))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", start, prev))
		}
	}
	for _, n := range v[1:] {
		if n == prev+1 {
			prev = n
			continue
		}
		flush()
		start, prev = n, n
	}
	flush()
	return strings.Join(parts, ", ")
}

func ordinal(n int) string {
	if n%100 >= 11 && n%100 <= 13 {
		return fmt.Sprintf("%dth", n)
	}
	switch n % 10 {
	case 1:
		return fmt.Sprintf("%dst", n)
	case 2:
		return fmt.Sprintf("%dnd", n)
	case 3:
		return fmt.Sprintf("%drd", n)
	default:
		return fmt.Sprintf("%dth", n)
	}
}

// Describe renders a human-readable summary of a 5-field cron expression.
// The output is intentionally concise (UI preview/audit text), never used
// for scheduling decisions. Complex/dynamic expressions fall back to a
// clearly-marked custom label so callers never show a misleading sentence.
func Describe(expr string) (string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "On demand only", nil
	}
	s, err := Parse(expr)
	if err != nil {
		return "", err
	}
	minuteN := bitsOf(s.minute, minuteFL)
	hourN := bitsOf(s.hour, hourFL)
	domN := bitsOf(s.dom, domFL)
	monN := bitsOf(s.month, monthFL)
	dowN := bitsOf(s.dow, dowFL)

	minFull := isFullMask(s.minute, minuteFL)
	hourFull := isFullMask(s.hour, hourFL)
	domFull := isFullMask(s.dom, domFL)
	monFull := isFullMask(s.month, monthFL)
	dowFull := isFullMask(s.dow, dowFL)

	daySuffix := ""
	dayKnown := true
	switch {
	case domFull && monFull && dowFull:
		// no day restriction
	case dowFull && domFull:
		daySuffix = " in " + joinNames(monN, cronMonthNames)
	case domFull && monFull:
		if len(dowN) == 7 {
			daySuffix = ""
		} else {
			// Collapse contiguous weekdays into a range for readability.
			daySuffix = " on " + joinNames(dowN, cronDayNames)
		}
	case monFull && dowFull:
		parts := make([]string, len(domN))
		for i, d := range domN {
			parts[i] = ordinal(d)
		}
		daySuffix = " on the " + strings.Join(parts, ", ")
	default:
		dayKnown = false
	}
	if !dayKnown {
		return fmt.Sprintf("Custom schedule (%s)", expr), nil
	}

	// Minute/hour shape.
	if minFull && hourFull {
		return "Every minute" + daySuffix, nil
	}
	if len(hourN) == 1 && len(minuteN) == 1 {
		hh := strconv.Itoa(hourN[0])
		if hourN[0] < 10 {
			hh = "0" + hh
		}
		mm := strconv.Itoa(minuteN[0])
		if minuteN[0] < 10 {
			mm = "0" + mm
		}
		return "At " + hh + ":" + mm + daySuffix, nil
	}
	if hourFull && !minFull {
		// */n or a list of minutes every hour.
		fields := strings.Fields(expr)
		if strings.HasPrefix(fields[0], "*/") {
			if step, err := strconv.Atoi(strings.TrimPrefix(fields[0], "*/")); err == nil {
				return fmt.Sprintf("Every %d minutes%s", step, daySuffix), nil
			}
		}
		return "At minute " + joinRanges(minuteN) + " of every hour" + daySuffix, nil
	}
	if minFull && !hourFull {
		return "Every minute during hour " + joinRanges(hourN) + daySuffix, nil
	}
	if len(hourN) == 1 {
		fields := strings.Fields(expr)
		if strings.HasPrefix(fields[0], "*/") {
			if step, err := strconv.Atoi(strings.TrimPrefix(fields[0], "*/")); err == nil {
				return fmt.Sprintf("Every %d minutes during hour %d%s", step, hourN[0], daySuffix), nil
			}
		}
		return fmt.Sprintf("At minutes %s during hour %d%s", joinRanges(minuteN), hourN[0], daySuffix), nil
	}
	fields := strings.Fields(expr)
	if strings.HasPrefix(fields[1], "*/") {
		if step, err := strconv.Atoi(strings.TrimPrefix(fields[1], "*/")); err == nil && len(minuteN) == 1 {
			mm := strconv.Itoa(minuteN[0])
			if minuteN[0] < 10 {
				mm = "0" + mm
			}
			return fmt.Sprintf("Every %d hours at minute %s%s", step, mm, daySuffix), nil
		}
	}
	return "At minutes " + joinRanges(minuteN) + " past hours " + joinRanges(hourN) + daySuffix, nil
}
