package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

// atFridge finds the household of a fridge address. The wall shows what the children may see.
func (s *service) atFridge(c *ctx) (eye, error) {
	h, err := s.a.DB.One("SELECT h.workspace_id FROM house h JOIN workspaces w ON w.id=h.workspace_id WHERE h.fridge_hash=? AND w.status='active'", platform.Hash(c.R.PathValue("token")))
	if err == nil && h == nil {
		err = platform.ErrNotFound
	}
	c.W.Header().Set("Cache-Control", "no-store")
	c.W.Header().Set("Referrer-Policy", "no-referrer")
	c.W.Header().Set("X-Robots-Tag", "noindex")
	return eye{ws: h.I("workspace_id"), kind: "child"}, err
}

func (s *service) outsideRoutes() {
	a := s.a
	page := func(name string) platform.Handler {
		return func(c *ctx) error {
			e, err := s.atFridge(c)
			if err != nil {
				return err
			}
			now := today(s.house(e.ws))
			ds, err := s.days(e, now, 2)
			if err != nil {
				return err
			}
			_, by, err := s.people(e.ws)
			if err != nil {
				return err
			}
			d, err := s.shop(e.ws)
			if err != nil {
				return err
			}
			d["Title"], d["Days"], d["P"], d["Fridge"], d["Now"] = "On the fridge", ds, by, "/fridge/"+c.R.PathValue("token"), now
			return c.Render(name, d)
		}
	}
	a.Public("GET /fridge/{token}", page("fridge"))
	a.Public("GET /fridge/{token}/part", page("fridge_part"))
	a.Public("POST /fridge/{token}", func(c *ctx) error {
		e, err := s.atFridge(c)
		if err != nil {
			return err
		}
		if !a.Allow(fmt.Sprintf("fridge:%d", e.ws), 240, time.Minute) {
			return platform.UserError("Too many taps. Wait a moment.")
		}
		done := c.F("done") == "1"
		if ch := (Row{"n": c.F("chore")}).I("n"); ch > 0 {
			err = s.doChore(e, ch, c.F("day"), done, 0, "At the fridge")
		} else {
			_, err = s.tick(e.ws, c.F("ids"), done, "At the fridge")
		}
		if err != nil {
			return err
		}
		return c.Go("/fridge/"+c.R.PathValue("token"), "")
	})
	a.Public("GET /calendar/{file}", func(c *ctx) error {
		t, ok := strings.CutSuffix(c.R.PathValue("file"), ".ics")
		if !ok || t == "" {
			return platform.ErrNotFound
		}
		p, err := a.DB.One("SELECT p.*,COALESCE(m.role,'') AS role FROM people p JOIN workspaces w ON w.id=p.workspace_id AND w.status='active' LEFT JOIN members m ON m.workspace_id=p.workspace_id AND m.user_id=p.user_id WHERE p.feed_hash=?", platform.Hash(t))
		if err != nil {
			return err
		}
		if p == nil || p.I("user_id") > 0 && p.S("role") == "" { // the login was removed
			return platform.ErrNotFound
		}
		if !a.Allow("feed:"+p.S("id"), 60, time.Hour) {
			c.W.WriteHeader(429)
			return nil
		}
		kind := p.S("kind")
		if k := kinds[p.S("role")]; k != "" {
			kind = k
		}
		e := eye{ws: p.I("workspace_id"), person: p.I("id"), kind: kind}
		h := s.house(e.ws)
		now := today(h)
		occs, err := s.occs(e, addDays(now, -60), addDays(now, 400))
		if err != nil {
			return err
		}
		_, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		mine := slices.DeleteFunc(occs, func(o Occ) bool { return o.Off || len(o.Who) > 0 && !o.Has(e.person) })
		c.W.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		c.W.Header().Set("Cache-Control", "private, no-store")
		c.W.Header().Set("X-Robots-Tag", "noindex")
		_, err = c.W.Write([]byte(ics(p, mine, by, zone(h), time.Now())))
		return err
	})
}

var icsText = strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r", "", "\n", "\\n")

func fold(b *strings.Builder, l string) {
	for n := 75; len(l) > n; n = 74 {
		i := n
		for i > 0 && !utf8.RuneStart(l[i]) {
			i--
		}
		b.WriteString(l[:i] + "\r\n ")
		l = l[i:]
	}
	b.WriteString(l + "\r\n")
}

// ics writes a calendar. Times are given in UTC for every single day, so that a change to summer time
// needs no zone table in the reader.
func ics(p Row, occs []Occ, by map[int64]Row, l *time.Location, now time.Time) string {
	var b strings.Builder
	put := func(s string) { fold(&b, s) }
	put("BEGIN:VCALENDAR")
	put("VERSION:2.0")
	put("PRODID:-//Mudroom//EN")
	put("X-WR-CALNAME:" + icsText.Replace(p.S("name")+" at home"))
	const utc = "20060102T150405Z"
	for _, o := range occs {
		put("BEGIN:VEVENT")
		put(fmt.Sprintf("UID:%d-%s@mudroom", o.ID, o.Day))
		put("DTSTAMP:" + now.UTC().Format(utc))
		if o.Start == "" {
			put("DTSTART;VALUE=DATE:" + strings.ReplaceAll(o.Day, "-", ""))
			put("DTEND;VALUE=DATE:" + strings.ReplaceAll(addDays(o.Last, 1), "-", ""))
		} else {
			from := inZone(o.Day, o.Start, l)
			to := from.Add(time.Hour)
			if o.Stop != "" {
				to = inZone(o.Last, o.Stop, l)
			}
			put("DTSTART:" + from.UTC().Format(utc))
			put("DTEND:" + to.UTC().Format(utc))
		}
		put("SUMMARY:" + icsText.Replace(o.Title()))
		if x := o.Row.S("place"); x != "" {
			put("LOCATION:" + icsText.Replace(x))
		}
		more := []string{}
		if o.Driver > 0 {
			more = append(more, "Drives: "+by[o.Driver].S("name"))
		}
		if o.Pickup > 0 {
			more = append(more, "Picks up: "+by[o.Pickup].S("name"))
		}
		if x := strings.TrimSpace(o.Row.S("bring")); x != "" {
			more = append(more, "Bring: "+strings.ReplaceAll(x, "\n", ", "))
		}
		if x := o.Row.S("note"); x != "" {
			more = append(more, x)
		}
		if len(more) > 0 {
			put("DESCRIPTION:" + icsText.Replace(strings.Join(more, "\n")))
		}
		put("END:VEVENT")
	}
	put("END:VCALENDAR")
	return b.String()
}

func occJSON(o Occ, by map[int64]Row) Row {
	who := []string{}
	for _, id := range o.Who {
		who = append(who, by[id].S("name"))
	}
	return Row{"id": o.ID, "title": o.Title(), "day": o.Day, "last": o.Last, "start": o.Start, "stop": o.Stop, "place": o.Row.S("place"), "who": who, "drives": by[o.Driver].S("name"), "picks_up": by[o.Pickup].S("name"), "needs_lift": o.Row.B("lift"), "bring": o.Row.S("bring"), "note": o.Row.S("note")}
}

func (s *service) apiRoutes() {
	a := s.a
	a.API("GET /api/v1/week", "viewer", func(c *ctx) error {
		e, day := keyEye(c), c.F("day")
		if _, ok := parseDay(day); !ok {
			if day != "" {
				return platform.UserError("Write the day as YYYY-MM-DD.")
			}
			day = today(s.house(e.ws))
		}
		ds, err := s.days(e, monday(day), 7)
		if err != nil {
			return err
		}
		_, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, d := range ds {
			r := Row{"day": d.Day}
			es, ms, ts := []Row{}, []Row{}, []Row{}
			for _, o := range d.Events {
				es = append(es, occJSON(o, by))
			}
			for _, m := range d.Meals {
				ms = append(ms, Row{"slot": m.S("slot"), "title": m.S("title"), "servings": m.I("servings")})
			}
			for _, t := range d.Turns {
				ts = append(ts, Row{"chore": t.Chore.S("title"), "person": by[t.Person].S("name"), "done": t.Done()})
			}
			r["events"], r["meals"], r["chores"] = es, ms, ts
			out = append(out, r)
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/events", "editor", func(c *ctx) error {
		in := map[string]any{}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object.")
		}
		e := keyEye(c)
		_, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		who := []string{}
		if l, ok := in["who"].([]any); ok {
			for _, n := range l {
				id := int64(0)
				for _, p := range by {
					if x, _ := n.(string); x != "" && strings.EqualFold(p.S("name"), x) {
						id = p.I("id")
					}
				}
				if id == 0 {
					return platform.UserError("Unknown name in who. Use the names of the profiles.")
				}
				who = append(who, fmt.Sprint(id))
			}
		}
		r, err := s.event(e, func(k string) string {
			if k == "driver_id" || k == "pickup_id" {
				return ""
			}
			return strings.TrimSpace(Row{"v": in[k]}.S("v"))
		}, who)
		if err != nil {
			return err
		}
		r["workspace_id"], r["created_by"], r["created_at"] = e.ws, c.UID(), platform.Now()
		id, err := a.DB.Insert("events", r)
		if err != nil {
			return err
		}
		s.changed(e.ws, "week")
		return c.JSON(201, Row{"id": id})
	})
	shop := func(c *ctx) (eye, bool) {
		e := keyEye(c)
		return e, s.mayShop(e)
	}
	a.API("GET /api/v1/list", "viewer", func(c *ctx) error {
		e, ok := shop(c)
		if !ok {
			return c.JSON(403, Row{"error": "the shopping list is closed for helpers and read-only keys"})
		}
		ls, err := s.lines(e.ws)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, l := range ls {
			out = append(out, Row{"ids": l.IDs, "name": l.Name, "amount": l.Amount, "aisle": l.Aisle, "for": l.From, "done": l.Done})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/list", "editor", func(c *ctx) error {
		var in struct{ Text string }
		if json.NewDecoder(c.R.Body).Decode(&in) != nil || len(in.Text) > 4000 {
			return platform.UserError("Send a JSON object with a text such as “2 l milk, bread”.")
		}
		bs := splitBuys(in.Text)
		if err := s.addBuys(c.WSID(), "API", bs); err != nil {
			return err
		}
		return c.JSON(201, Row{"added": len(bs)})
	})
	a.API("POST /api/v1/list/tick", "editor", func(c *ctx) error {
		var in struct {
			IDs  []int64
			Done *bool
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil || in.Done == nil {
			return platform.UserError("Send the ids of a line and done as true or false.")
		}
		n, err := s.tick(c.WSID(), pack(in.IDs), *in.Done, "API")
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"changed": n})
	})
	a.API("POST /api/v1/letters", "editor", func(c *ctx) error {
		var in struct{ Subject, From, Text string }
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object with subject and text.")
		}
		id, err := s.handIn(c.WSID(), in.Subject, in.From, in.Text)
		if err != nil {
			return err
		}
		return c.JSON(202, Row{"letter": id})
	})
}

// once remembers a message for a person and reports whether it is new.
func (s *service) once(ws, user int64, key string) bool {
	n, err := s.a.DB.Changed("INSERT OR IGNORE INTO sent(workspace_id,user_id,key,created_at) VALUES(?,?,?,?)", ws, user, key, platform.Now())
	return err == nil && n > 0
}

func (s *service) tell(p Row, title, href, body string) {
	s.a.Notify(p.I("user_id"), title, href)
	if p.B("mail") {
		if u, _ := s.a.DB.One("SELECT email FROM users WHERE id=? AND status='active'", p.I("user_id")); u != nil {
			s.a.Mail(u.S("email"), title, body+"\n\n"+s.a.Cfg.BaseURL+href+"\n\nTo stop these messages, open People and switch off reminders by email.")
		}
	}
}

// remind sends what is due. Each message goes out once, also after a restart; what is more than two
// hours late is not sent any more.
func (s *service) remind(now time.Time) {
	ws, err := s.a.DB.All("SELECT h.* FROM house h JOIN workspaces w ON w.id=h.workspace_id AND w.status='active'")
	if err != nil {
		slog.Error("reminders", "err", err)
		return
	}
	for _, h := range ws {
		if err := s.remindHouse(h, now); err != nil {
			slog.Error("reminders", "workspace", h.I("workspace_id"), "err", err)
		}
	}
}

func (s *service) remindHouse(h Row, now time.Time) error {
	ws, l := h.I("workspace_id"), zone(h)
	day := now.In(l).Format(dayForm)
	due := func(t time.Time) bool { return !t.After(now) && now.Sub(t) < 2*time.Hour }
	ps, by, err := s.people(ws)
	if err != nil {
		return err
	}
	occs, err := s.occs(eye{ws: ws, kind: "adult"}, day, addDays(day, 1))
	if err != nil {
		return err
	}
	for _, o := range occs {
		m := o.Row.I("remind")
		if o.Off || m < 0 || o.Day < day {
			continue
		}
		at := inZone(addDays(o.Day, -1), "18:00", l) // all day: the evening before
		if o.Start != "" && m > 0 {
			at = inZone(o.Day, o.Start, l).Add(-time.Duration(m) * time.Minute)
		}
		if !due(at) {
			continue
		}
		to, child := []Row{}, false
		for _, p := range ps {
			if o.Has(p.I("id")) || len(o.Who) == 0 && p.S("kind") != "helper" {
				child = child || p.S("kind") == "child"
				if p.S("role") != "" {
					to = append(to, p)
				}
			}
		}
		// a child without an adult on the event, or a lift that nobody took, concerns all adults
		if len(to) == 0 || o.Open() || child && !slices.ContainsFunc(to, func(p Row) bool { return p.S("kind") == "adult" }) {
			for _, p := range ps {
				if p.S("kind") == "adult" && p.S("role") != "" && !slices.ContainsFunc(to, func(x Row) bool { return x.I("id") == p.I("id") }) {
					to = append(to, p)
				}
			}
		}
		for _, p := range to {
			e := eye{ws: ws, person: p.I("id"), kind: p.S("kind")}
			if !e.sees(o.Row.S("audience"), o.Has(e.person)) || !s.once(ws, p.I("user_id"), fmt.Sprintf("event:%d:%s:%s:%d", o.ID, o.Day, o.Start, m)) {
				continue
			}
			title := o.Title()
			if o.Start != "" {
				title = o.Start + " " + title
			}
			if o.Day != day {
				title = "Tomorrow: " + title
			}
			body := when(o)
			if x := o.Row.S("place"); x != "" {
				body += "\n" + x
			}
			if o.Row.B("lift") {
				for _, x := range []struct {
					l string
					p int64
				}{{"Drives", o.Driver}, {"Picks up", o.Pickup}} {
					if n := by[x.p].S("name"); n != "" {
						body += "\n" + x.l + ": " + n
					} else {
						body += "\n" + x.l + ": nobody yet"
					}
				}
			}
			if x := strings.TrimSpace(o.Row.S("bring")); x != "" {
				body += "\nBring: " + strings.ReplaceAll(x, "\n", ", ")
			}
			s.tell(p, platform.Trunc(120, title), fmt.Sprintf("/app/calendar/%d/%s", o.ID, o.Day), body)
		}
	}
	// tasks, in the morning of their day
	if due(inZone(day, "08:00", l)) {
		ts, err := s.a.DB.All("SELECT * FROM todos WHERE workspace_id=? AND done_at=0 AND due=?", ws, day)
		if err != nil {
			return err
		}
		for _, t := range ts {
			for _, p := range ps {
				own := t.I("person_id") == p.I("id")
				if p.S("role") == "" || !own && (p.S("kind") != "adult" || by[t.I("person_id")].S("role") != "") {
					continue
				}
				if s.once(ws, p.I("user_id"), "todo:"+t.S("id")+":"+day) {
					s.tell(p, "Today: "+platform.Trunc(100, t.S("title")), "/app/todos", t.S("title"))
				}
			}
		}
	}
	// the look ahead on Sunday
	if t, _ := parseDay(day); t.Weekday() == time.Sunday && h.S("look_at") != "" && due(inZone(day, h.S("look_at"), l)) {
		for _, p := range ps {
			if p.S("role") == "" {
				continue
			}
			from := addDays(day, 1)
			text, err := s.weekText(eye{ws: ws, person: p.I("id"), kind: p.S("kind")}, from, 7)
			if err != nil {
				return err
			}
			if s.once(ws, p.I("user_id"), "week:"+from) {
				s.tell(p, "The week ahead", "/app/week?day="+from, text)
			}
		}
	}
	return nil
}

// tidy settles chores and deletes what is no longer needed.
func (s *service) tidy(now time.Time) {
	hs, err := s.a.DB.All("SELECT * FROM house")
	if err != nil {
		slog.Error("tidy", "err", err)
		return
	}
	for _, h := range hs {
		if err := s.settle(h.I("workspace_id"), now.In(zone(h)).Format(dayForm)); err != nil {
			slog.Error("chores", "err", err)
		}
		if n := h.I("letter_days"); n > 0 {
			if _, err := s.a.DB.Run("DELETE FROM letters WHERE workspace_id=? AND created_at<?", h.I("workspace_id"), now.Unix()-n*86400); err != nil {
				slog.Error("letters", "err", err)
			}
		}
	}
	_, _ = s.a.DB.Run("DELETE FROM sent WHERE created_at<?", now.Unix()-30*86400)
}
