package app

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const dayForm = "2006-01-02"

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(dayForm, s)
	return t, err == nil && t.Year() >= 1900 && t.Year() <= 2200
}

func addDays(day string, n int) string {
	t, _ := parseDay(day)
	return t.AddDate(0, 0, n).Format(dayForm)
}

func daysBetween(a, b string) int {
	x, _ := parseDay(a)
	y, _ := parseDay(b)
	return int(y.Sub(x).Hours() / 24)
}

// monday returns the first day of the week that contains day.
func monday(day string) string {
	t, _ := parseDay(day)
	return addDays(day, -(int(t.Weekday())+6)%7)
}

// clockTime checks and completes a time such as 8:05.
func clockTime(s string) (string, bool) {
	h, m, ok := strings.Cut(s, ":")
	x, e1 := strconv.Atoi(h)
	y, e2 := strconv.Atoi(m)
	if !ok || e1 != nil || e2 != nil || x < 0 || x > 23 || y < 0 || y > 59 || len(m) != 2 || len(h) > 2 {
		return "", false
	}
	return two(x) + ":" + two(y), true
}

func two(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// ids reads a stored list such as ",3,7,".
func ids(s string) []int64 {
	out := []int64{}
	for _, p := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(p, 10, 64); err == nil && n > 0 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func pack(ns []int64) string {
	if len(ns) == 0 {
		return ""
	}
	b := ","
	for _, n := range ns {
		b += strconv.FormatInt(n, 10) + ","
	}
	return b
}

// Occ is one event on its real day.
type Occ struct {
	Row            Row
	ID             int64
	Day, Last      string // first and last day
	Start, Stop    string
	Who            []int64 // nobody means the whole family
	Driver, Pickup int64
	Off            bool // cancelled for this day
}

// Title of the event.
func (o Occ) Title() string { return o.Row.S("title") }

// On reports whether the event touches a day.
func (o Occ) On(day string) bool { return o.Day <= day && day <= o.Last }

// Open reports whether a needed lift has nobody.
func (o Occ) Open() bool {
	return !o.Off && o.Row.B("lift") && (o.Driver == 0 || o.Pickup == 0)
}

// Has reports whether a person takes part, drives or picks up.
func (o Occ) Has(p int64) bool {
	return p > 0 && (o.Driver == p || o.Pickup == p || slices.Contains(o.Who, p))
}

// expand lists the occurrences of an event that touch the days from..to.
// days holds changes for single days.
func expand(ev Row, days map[string]Row, from, to string) []Occ {
	first, ok := parseDay(ev.S("day"))
	end, ok2 := parseDay(to)
	if !ok || !ok2 || from > to {
		return nil
	}
	length := int(max(1, min(ev.I("days"), 60)))
	until := ev.S("until")
	out := []Occ{}
	add := func(t time.Time) bool {
		day := t.Format(dayForm)
		if t.After(end) || (until != "" && day > until) {
			return false
		}
		last := addDays(day, length-1)
		if last < from {
			return true
		}
		o := Occ{Row: ev, ID: ev.I("id"), Day: day, Last: last, Start: ev.S("start"), Stop: ev.S("stop"), Who: ids(ev.S("who")), Driver: ev.I("driver_id"), Pickup: ev.I("pickup_id")}
		if d := days[day]; d != nil {
			o.Off = d.B("off")
			if n := d.I("driver_id"); n >= 0 {
				o.Driver = n
			}
			if n := d.I("pickup_id"); n >= 0 {
				o.Pickup = n
			}
		}
		out = append(out, o)
		return true
	}
	step, months := 0, 0
	switch ev.S("repeat") {
	case "daily":
		step = 1
	case "weekly":
		step = 7
	case "two_weeks":
		step = 14
	case "monthly":
		months = 1
	case "yearly":
		months = 12
	default:
		add(first)
		return out
	}
	lead, _ := parseDay(addDays(from, -length))
	if step > 0 {
		n := 0
		if lead.After(first) {
			n = int(lead.Sub(first).Hours()/24) / step
		}
		for ; add(first.AddDate(0, 0, n*step)); n++ {
		}
		return out
	}
	n := 0
	if lead.After(first) {
		n = max(0, ((lead.Year()-first.Year())*12+int(lead.Month())-int(first.Month()))/months-1)
	}
	for ; ; n++ {
		t := time.Date(first.Year(), first.Month()+time.Month(n*months), 1, 0, 0, 0, 0, time.UTC)
		if t.After(end) {
			return out
		}
		// a month without this day is left out
		if d := t.AddDate(0, 0, first.Day()-1); d.Month() == t.Month() && !add(d) {
			return out
		}
	}
}

func sortOccs(os []Occ) {
	slices.SortStableFunc(os, func(a, b Occ) int {
		if c := strings.Compare(a.Day, b.Day); c != 0 {
			return c
		}
		return strings.Compare(a.Start, b.Start)
	})
}

// overlap reports whether two timed events on one day meet. An event without an end is taken as one hour.
func overlap(a, b Occ) bool {
	if a.Start == "" || b.Start == "" || a.Day != b.Day {
		return false
	}
	stop := func(o Occ) string {
		if o.Stop != "" {
			return o.Stop
		}
		t, _ := time.Parse("15:04", o.Start)
		if t.Hour() == 23 {
			return "24:00"
		}
		return t.Add(time.Hour).Format("15:04")
	}
	return a.Start < stop(b) && b.Start < stop(a)
}

// turnOn reports whether a chore is due on a day.
func turnOn(ch Row, day string) bool {
	if day < ch.S("start") || (ch.S("until") != "" && day > ch.S("until")) {
		return false
	}
	t, _ := parseDay(day)
	if on := ch.S("on_days"); on != "" && !strings.Contains(on, strconv.Itoa((int(t.Weekday())+6)%7)) {
		return false
	}
	w := int(max(1, ch.I("weeks")))
	return daysBetween(monday(ch.S("start")), monday(day))/7%w == 0
}

// Turn is one chore on one day.
type Turn struct {
	Chore  Row
	Day    string
	Person int64 // 0 when nobody is at home
	Row    Row   // stored state, if any
}

// Done reports whether the chore is ticked.
func (t Turn) Done() bool { return t.Row.I("done_at") > 0 }

// share is a whole turn, divisible by any usual number of people.
const share = 27720 * 13 * 17

// turns works out who does a chore from..to. On every due day the people at home earn an equal part of
// a turn, and the one who has earned most and done least goes next. Whoever is away earns nothing, so
// there is no debt afterwards. past holds the stored turns; these are never given to someone else.
func turns(ch Row, past []Row, away func(int64, string) bool, from, to string) []Turn {
	rota := ids(ch.S("rota"))
	stored := map[string]Row{}
	for _, r := range past {
		stored[r.S("day")] = r
	}
	begin := max(ch.S("start"), addDays(from, -366))
	if from < begin {
		begin = min(begin, from)
	}
	earned, last := map[int64]int64{}, map[int64]string{}
	out := []Turn{}
	for day := begin; day <= to; day = addDays(day, 1) {
		r := stored[day]
		if r == nil && (day < ch.S("since") || !turnOn(ch, day)) {
			continue
		}
		home := []int64{}
		for _, p := range rota {
			if !away(p, day) {
				home = append(home, p)
			}
		}
		if day >= ch.S("since") {
			for _, p := range home {
				earned[p] += share / int64(len(home))
			}
		}
		t := Turn{Chore: ch, Day: day, Row: r}
		if r != nil {
			t.Person = r.I("person_id")
		} else {
			for _, p := range home {
				if t.Person == 0 || earned[p] > earned[t.Person] || earned[p] == earned[t.Person] && last[p] < last[t.Person] {
					t.Person = p
				}
			}
		}
		if day >= ch.S("since") {
			earned[t.Person] -= share
		}
		last[t.Person] = day
		if day >= from {
			out = append(out, t)
		}
	}
	return out
}
