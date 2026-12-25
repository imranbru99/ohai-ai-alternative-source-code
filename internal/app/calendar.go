package app

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

// Entry is an event in the row of one person.
type Entry struct {
	Occ
	Drives, Picks bool // the person only drives or picks up
}

// Lane is the week of one person. The first lane belongs to everybody.
type Lane struct {
	Person Row
	Days   [][]Entry
	Away   []bool
}

// DayView is one day with everything that belongs to it.
type DayView struct {
	Day, Name, Short string
	Today            bool
	Events           []Occ
	Meals            []Row
	Turns            []Turn
}

func dayName(day, form string) string { t, _ := parseDay(day); return t.Format(form) }

func (s *service) lanes(e eye, occs []Occ, from string, n int) ([]Lane, error) {
	ps, _, err := s.people(e.ws)
	if err != nil {
		return nil, err
	}
	away, err := s.away(e.ws)
	if err != nil {
		return nil, err
	}
	out := []Lane{}
	for _, p := range append([]Row{nil}, ps...) {
		l, any := Lane{Person: p, Days: make([][]Entry, n), Away: make([]bool, n)}, false
		id := p.I("id")
		for i := range n {
			day := addDays(from, i)
			l.Away[i] = id > 0 && away(id, day)
			for _, o := range occs {
				if !o.On(day) {
					continue
				}
				x := Entry{Occ: o}
				switch {
				case id == 0 && len(o.Who) == 0:
				case id > 0 && slices.Contains(o.Who, id):
				case id > 0 && (o.Driver == id || o.Pickup == id):
					x.Drives, x.Picks = o.Driver == id, o.Pickup == id
				default:
					continue
				}
				l.Days[i], any = append(l.Days[i], x), true
			}
		}
		// helpers see the rows of people only when there is something to see
		if any || id > 0 && (e.kind != "helper" || id == e.person) {
			out = append(out, l)
		}
	}
	return out, nil
}

func (s *service) days(e eye, from string, n int) ([]DayView, error) {
	to, now := addDays(from, n-1), today(s.house(e.ws))
	occs, err := s.occs(e, from, to)
	if err != nil {
		return nil, err
	}
	ms, err := s.meals(e.ws, from, to)
	if err != nil {
		return nil, err
	}
	ts, err := s.choresOn(e, from, to)
	if err != nil {
		return nil, err
	}
	out := []DayView{}
	for i := range n {
		d := DayView{Day: addDays(from, i)}
		d.Name, d.Short, d.Today = dayName(d.Day, "Monday 2 January"), dayName(d.Day, "Mon 2"), d.Day == now
		for _, o := range occs {
			if o.On(d.Day) && !o.Off {
				d.Events = append(d.Events, o)
			}
		}
		for _, m := range ms {
			if m.S("day") == d.Day {
				d.Meals = append(d.Meals, m)
			}
		}
		for _, t := range ts {
			if t.Day == d.Day {
				d.Turns = append(d.Turns, t)
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// clashes finds drivers who would have to be in two places.
func clashes(occs []Occ, by map[int64]Row) []string {
	out := []string{}
	for i, a := range occs {
		for _, b := range occs[i+1:] {
			if a.Off || b.Off || !overlap(a, b) || a.ID == b.ID {
				continue
			}
			for _, p := range []int64{a.Driver, a.Pickup} {
				if p > 0 && (b.Driver == p || b.Pickup == p || slices.Contains(b.Who, p)) {
					t := fmt.Sprintf("%s: %s is needed for “%s” and “%s” at the same time.", dayName(a.Day, "Monday"), by[p].S("name"), a.Title(), b.Title())
					if !slices.Contains(out, t) {
						out = append(out, t)
					}
				}
			}
		}
	}
	return out
}

func (s *service) today(c *ctx) (string, Row, error) {
	e, h := s.look(c), s.house(c.WSID())
	now := today(h)
	if err := s.settle(e.ws, now); err != nil {
		return "", nil, err
	}
	ds, err := s.days(e, now, 2)
	if err != nil {
		return "", nil, err
	}
	_, by, err := s.people(e.ws)
	if err != nil {
		return "", nil, err
	}
	next, err := s.occs(e, now, addDays(now, 7))
	if err != nil {
		return "", nil, err
	}
	open := []Occ{}
	for _, o := range next {
		if o.Open() && o.Day >= now {
			open = append(open, o)
		}
	}
	td, err := s.todos(e)
	if err != nil {
		return "", nil, err
	}
	soon := []Row{}
	for _, t := range td {
		if t.I("done_at") == 0 && t.S("due") != "" && t.S("due") <= addDays(now, 2) {
			t["late"] = t.S("due") < now
			soon = append(soon, t)
		}
	}
	d := Row{"Title": dayName(now, "Monday, 2 January"), "Days": ds, "P": by, "Open": open, "Todos": soon, "Clashes": clashes(next, by), "E": e, "Me": e.person, "Adult": e.kind == "adult", "Child": e.kind == "child", "Now": now, "Points": h.B("points")}
	if e.kind == "adult" {
		d["Letters"], _ = s.a.DB.All("SELECT l.id,l.subject,(SELECT COUNT(*) FROM letter_items i WHERE i.letter_id=l.id AND i.status='open') AS n FROM letters l WHERE l.workspace_id=? AND n>0 ORDER BY l.id DESC LIMIT 5", e.ws)
	}
	if s.mayShop(e) {
		ls, err := s.lines(e.ws)
		if err != nil {
			return "", nil, err
		}
		n := 0
		for _, l := range ls {
			if !l.Done {
				n++
			}
		}
		d["Shop"], d["Buys"] = true, n
	}
	return "dash", d, nil
}

func (s *service) calendarRoutes() {
	a := s.a
	a.Member("GET /app/calendar", "viewer", func(c *ctx) error {
		e, h := s.look(c), s.house(c.WSID())
		now, day := today(h), c.F("day")
		if _, ok := parseDay(day); !ok {
			day = now
		}
		from := monday(day)
		occs, err := s.occs(e, from, addDays(from, 6))
		if err != nil {
			return err
		}
		ls, err := s.lanes(e, occs, from, 7)
		if err != nil {
			return err
		}
		ds, err := s.days(e, from, 7)
		if err != nil {
			return err
		}
		_, by, _ := s.people(e.ws)
		return c.Render("calendar", Row{"Title": "Calendar", "Lanes": ls, "Days": ds, "P": by, "From": from, "Range": dayName(from, "2 January") + " to " + dayName(addDays(from, 6), "2 January 2006"), "Prev": addDays(from, -7), "Next": addDays(from, 7), "Write": e.kind != "helper", "Clashes": clashes(occs, by), "Me": e.person})
	})
	a.Member("GET /app/week", "viewer", func(c *ctx) error {
		e, h := s.look(c), s.house(c.WSID())
		day := c.F("day")
		if _, ok := parseDay(day); !ok {
			day = addDays(today(h), 1)
		}
		from := monday(day)
		// paper hangs on the wall: entries for adults only are left out unless asked for
		adult, all := e.kind == "adult", c.F("all") == "1"
		if adult && !all {
			e.kind = "child"
		}
		ds, err := s.days(e, from, 7)
		if err != nil {
			return err
		}
		_, by, _ := s.people(e.ws)
		return c.Render("week", Row{"Adult": adult, "All": all, "Title": "Week of " + dayName(from, "2 January 2006"), "Days": ds, "P": by, "From": from, "Prev": addDays(from, -7), "Next": addDays(from, 7)})
	})
	form := func(c *ctx, e eye, ev Row, title, action string) error {
		ps, _, err := s.people(e.ws)
		if err != nil {
			return err
		}
		return c.Render("event_form", Row{"Title": title, "Ev": ev, "Who": ids(ev.S("who")), "People": ps, "Action": action, "Adult": e.kind == "adult"})
	}
	a.Member("GET /app/calendar/add", "editor", func(c *ctx) error {
		e := s.look(c)
		ev := Row{"day": today(s.house(e.ws)), "audience": "family", "remind": int64(60)}
		for _, k := range []string{"title", "day", "last", "start", "stop", "place"} {
			if v := c.F(k); v != "" {
				ev[k] = platform.Trunc(120, v)
			}
		}
		ev["who"] = pack(ids(c.F("who")))
		if ev.S("last") == "" {
			ev["last"] = ev["day"]
		}
		return form(c, e, ev, "New event", "/app/calendar")
	})
	a.Member("POST /app/calendar", "editor", func(c *ctx) error {
		e := s.look(c)
		r, err := s.eventFrom(c, e)
		if err != nil {
			return err
		}
		r["workspace_id"], r["created_by"], r["created_at"] = e.ws, c.UID(), platform.Now()
		if _, err := a.DB.Insert("events", r); err != nil {
			return err
		}
		c.Audit("event.create", r.S("title"))
		s.changed(e.ws, "week")
		return c.Go("/app/calendar?day="+r.S("day"), "Added.")
	})
	// mine loads an event that the person may change
	mine := func(c *ctx) (eye, Row, error) {
		e := s.look(c)
		o, err := s.occ(e, c.ID("id"), "")
		if err != nil {
			return e, nil, err
		}
		if e.kind != "adult" && o.Row.I("created_by") != c.UID() {
			return e, nil, platform.ErrForbidden
		}
		return e, o.Row, nil
	}
	a.Member("GET /app/calendar/{id}/edit", "editor", func(c *ctx) error {
		e, ev, err := mine(c)
		if err != nil {
			return err
		}
		ev["last"] = addDays(ev.S("day"), int(max(1, ev.I("days")))-1)
		return form(c, e, ev, "Change event", "/app/calendar/"+ev.S("id"))
	})
	a.Member("POST /app/calendar/{id}", "editor", func(c *ctx) error {
		e, ev, err := mine(c)
		if err != nil {
			return err
		}
		r, err := s.eventFrom(c, e)
		if err != nil {
			return err
		}
		sets, args := []string{}, []any{}
		for k, v := range r {
			sets, args = append(sets, k+"=?"), append(args, v)
		}
		if _, err := a.DB.Run("UPDATE events SET "+strings.Join(sets, ",")+" WHERE id=? AND workspace_id=?", append(args, ev.I("id"), e.ws)...); err != nil {
			return err
		}
		c.Audit("event.update", r.S("title"))
		s.changed(e.ws, "week")
		return c.Go("/app/calendar?day="+r.S("day"), "Saved.")
	})
	a.Member("POST /app/calendar/{id}/delete", "editor", func(c *ctx) error {
		e, ev, err := mine(c)
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("DELETE FROM events WHERE id=? AND workspace_id=?", ev.I("id"), e.ws); err != nil {
			return err
		}
		c.Audit("event.delete", ev.S("title"))
		s.changed(e.ws, "week")
		return c.Go("/app/calendar", "Deleted.")
	})
	a.Member("GET /app/calendar/{id}/{day}", "viewer", func(c *ctx) error {
		e := s.look(c)
		o, err := s.occ(e, c.ID("id"), c.R.PathValue("day"))
		if err != nil {
			return err
		}
		ps, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		drivers := slices.DeleteFunc(ps, func(p Row) bool { return p.S("kind") == "child" })
		return c.Render("event", Row{"Title": o.Title(), "O": o, "When": when(o), "P": by, "Drivers": drivers, "Adult": e.kind == "adult", "Edit": e.kind == "adult" || c.Can("editor") && o.Row.I("created_by") == c.UID(), "CanDrive": e.person > 0 && e.kind != "child", "Repeats": repeats[o.Row.S("repeat")]})
	})
	a.Member("POST /app/calendar/{id}/{day}", "viewer", func(c *ctx) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		e := s.look(c)
		o, err := s.occ(e, c.ID("id"), c.R.PathValue("day"))
		if err != nil {
			return err
		}
		to := fmt.Sprintf("/app/calendar/%d/%s", o.ID, o.Day)
		set := func(col string, v int64) error {
			_, err := a.DB.Run("INSERT INTO event_days(event_id,day,"+col+") VALUES(?,?,?) ON CONFLICT(event_id,day) DO UPDATE SET "+col+"=excluded."+col, o.ID, o.Day, v)
			return err
		}
		do, msg := c.F("do"), "Saved for this day."
		switch do {
		case "drive", "pickup": // an open lift goes to the first who takes it
			now, col := o.Driver, "driver_id"
			if do == "pickup" {
				now, col = o.Pickup, "pickup_id"
			}
			if e.person == 0 || e.kind == "child" {
				return platform.ErrForbidden
			}
			if now != 0 {
				return c.Fail(to, "Somebody else already took this lift.")
			}
			if err := set(col, e.person); err != nil {
				return err
			}
			msg = "Thank you. The lift is yours."
		case "lifts", "off", "on":
			if e.kind != "adult" {
				return platform.ErrForbidden
			}
			if do != "lifts" {
				v := int64(0)
				if do == "off" {
					v, msg = 1, "Cancelled for this day only."
				}
				if err := set("off", v); err != nil {
					return err
				}
				break
			}
			for _, col := range []string{"driver_id", "pickup_id"} {
				p, err := s.driver(e.ws, c.F(col), o.Row.S("audience"))
				if err != nil {
					return err
				}
				if err := set(col, p); err != nil {
					return err
				}
			}
		default:
			return platform.UserError("Choose what to change.")
		}
		c.Audit("event."+do, o.Title()+" "+o.Day)
		s.changed(e.ws, "week")
		if e.kind == "helper" && do != "drive" && do != "pickup" {
			to = "/app"
		}
		return c.Go(to, msg)
	})
	a.Member("POST /app/quick", "editor", func(c *ctx) error {
		e := s.look(c)
		to, msg, err := s.quick(e, c.User.S("name"), c.F("text"))
		if err != nil {
			return err
		}
		return c.Go(to, msg)
	})
}

var repeats = map[string]string{"daily": "every day", "weekly": "every week", "two_weeks": "every second week", "monthly": "every month", "yearly": "every year"}

func when(o Occ) string {
	t := dayName(o.Day, "Monday 2 January 2006")
	if o.Last != o.Day {
		t += " to " + dayName(o.Last, "Monday 2 January")
	}
	if o.Start != "" {
		t += ", " + o.Start
		if o.Stop != "" {
			t += " to " + o.Stop
		}
	}
	return t
}

// driver checks a person who is meant to drive.
func (s *service) driver(ws int64, id, audience string) (int64, error) {
	n, _ := strconv.ParseInt(id, 10, 64)
	if n == 0 {
		return 0, nil
	}
	_, by, err := s.people(ws)
	if err != nil {
		return 0, err
	}
	p := by[n]
	if p == nil {
		return 0, platform.UserError("This person is not part of the household.")
	}
	if p.S("kind") == "child" {
		return 0, platform.UserError(p.S("name") + " is a child and cannot be the driver.")
	}
	if audience == "adults" && p.S("kind") != "adult" {
		return 0, platform.UserError("An entry for adults only cannot give a task to " + p.S("name") + ".")
	}
	return n, nil
}

var reminders = []int64{-1, 0, 15, 30, 60, 120, 180}

// eventFrom reads and checks the form of an event.
func (s *service) eventFrom(c *ctx, e eye) (Row, error) {
	_ = c.F("title") // parses the form
	return s.event(e, c.F, c.R.Form["who"])
}

func (s *service) event(e eye, f func(string) string, who []string) (Row, error) {
	r := Row{"title": f("title"), "place": platform.Trunc(200, f("place")), "day": f("day"), "repeat": f("repeat"), "until": f("until"), "audience": f("audience"), "bring": strings.ReplaceAll(platform.Trunc(2000, f("bring")), "\r", ""), "note": platform.Trunc(4000, f("note")), "lift": 0}
	if r.S("title") == "" || len([]rune(r.S("title"))) > 120 {
		return nil, platform.UserError("Give the event a name of up to 120 characters.")
	}
	if _, ok := parseDay(r.S("day")); !ok {
		return nil, platform.UserError("Choose a day.")
	}
	last := f("last")
	if last == "" {
		last = r.S("day")
	}
	if _, ok := parseDay(last); !ok || last < r.S("day") || daysBetween(r.S("day"), last) > 59 {
		return nil, platform.UserError("The last day must be on or after the first, within 60 days.")
	}
	n := daysBetween(r.S("day"), last) + 1
	r["days"] = n
	for _, k := range []string{"start", "stop"} {
		r[k] = ""
		if v := f(k); v != "" {
			t, ok := clockTime(v)
			if !ok {
				return nil, platform.UserError("Write times like 8:30 or 16:00.")
			}
			r[k] = t
		}
	}
	if r.S("start") == "" && r.S("stop") != "" {
		return nil, platform.UserError("Add a start time as well.")
	}
	if r.S("stop") != "" && n == 1 && r.S("stop") <= r.S("start") {
		return nil, platform.UserError("The event ends before it starts.")
	}
	if rp := r.S("repeat"); rp != "" {
		longest := map[string]int{"daily": 1, "weekly": 7, "two_weeks": 14, "monthly": 28, "yearly": 60}[rp]
		if longest == 0 {
			return nil, platform.UserError("Choose how often it repeats.")
		}
		if n > longest {
			return nil, platform.UserError("The event is longer than the time until it repeats.")
		}
		if u := r.S("until"); u != "" {
			if _, ok := parseDay(u); !ok || u < r.S("day") {
				return nil, platform.UserError("The last repeat must be after the first day.")
			}
		}
	} else {
		r["until"] = ""
	}
	if r.S("audience") == "" {
		r["audience"] = "family"
	}
	if !slices.Contains([]string{"family", "adults", "everyone"}, r.S("audience")) || r.S("audience") == "adults" && e.kind != "adult" {
		return nil, platform.UserError("Choose who may see this event.")
	}
	_, by, err := s.people(e.ws)
	if err != nil {
		return nil, err
	}
	list := []int64{}
	for _, w := range who {
		for _, id := range ids(w) {
			p := by[id]
			if p == nil {
				return nil, platform.UserError("This person is not part of the household.")
			}
			if r.S("audience") == "adults" && p.S("kind") != "adult" {
				return nil, platform.UserError(p.S("name") + " could not see an entry for adults only. Leave the name out, or write it into the note.")
			}
			if !slices.Contains(list, id) {
				list = append(list, id)
			}
		}
	}
	r["who"] = pack(list)
	for _, k := range []string{"driver_id", "pickup_id"} {
		if r[k], err = s.driver(e.ws, f(k), r.S("audience")); err != nil {
			return nil, err
		}
	}
	if v := f("lift"); v == "1" || v == "true" || r.I("driver_id")+r.I("pickup_id") > 0 {
		r["lift"] = 1
	}
	m, err := strconv.ParseInt(f("remind"), 10, 64)
	if err != nil || !slices.Contains(reminders, m) {
		m = 60
	}
	r["remind"] = m
	return r, nil
}

var buyRe = regexp.MustCompile(`(?i)^(?:(?:please\s+)?(?:buy|add|get|we need|need)\s+)(.+?)(?:\s+(?:to|on)\s+(?:the\s+)?(?:shopping\s+)?list)?$`)
var onList = regexp.MustCompile(`(?i)\b(?:to|on)\s+(?:the\s+)?(?:shopping\s+)?list$`)

// quick understands “buy oat milk” and “Dentist Mia Thursday 15:30”. Anything else is a search.
func (s *service) quick(e eye, name, text string) (string, string, error) {
	if text == "" || len(text) > 500 {
		return "", "", platform.UserError("Write a few words first.")
	}
	ref, _ := parseDay(today(s.house(e.ws)))
	ds := findDates(text, ref, s.house(e.ws).B("month_first"))
	if m := buyRe.FindStringSubmatch(text); m != nil && (len(ds) == 0 || onList.MatchString(text)) {
		bs := splitBuys(strings.ReplaceAll(m[1], " and ", ", "))
		if err := s.addBuys(e.ws, name, bs); err != nil {
			return "", "", err
		}
		return "/app/list", fmt.Sprintf("Added to the list: %d.", len(bs)), nil
	}
	if len(ds) == 0 {
		return "/app/find?q=" + url.QueryEscape(text), "", nil
	}
	ts := findTimes(text, ds)
	rest := without(text, ds, ts)
	ps, _, err := s.people(e.ws)
	if err != nil {
		return "", "", err
	}
	who := named(rest, ps)
	title := upper(strings.Trim(looseEnd.ReplaceAllString(strings.TrimSpace(rest), ""), " ,.;:-"))
	q := url.Values{"title": {title}, "day": {ds[0].day}, "last": {ds[0].last}, "who": {pack(who)}}
	if len(ts) > 0 {
		q.Set("start", ts[0].start)
		q.Set("stop", ts[0].stop)
	}
	return "/app/calendar/add?" + q.Encode(), "", nil
}

// named finds the people of the household in a text.
func named(text string, ps []Row) []int64 {
	out := []int64{}
	low := " " + strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !(r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127) }), " ") + " "
	low = strings.ReplaceAll(low, "’s ", " ")
	for _, p := range ps {
		if n := strings.ToLower(p.S("name")); len(n) > 1 && strings.Contains(low, " "+n+" ") {
			out = append(out, p.I("id"))
		}
	}
	return out
}

func inZone(day, at string, l *time.Location) time.Time {
	t, _ := time.ParseInLocation(dayForm+" 15:04", day+" "+at, l)
	return t
}
