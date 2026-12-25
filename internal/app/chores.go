package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

// doChore ticks or unticks a turn. who names the person who really did it; 0 keeps the plan.
func (s *service) doChore(e eye, id int64, day string, done bool, who int64, by string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := today(s.house(e.ws))
	if _, ok := parseDay(day); !ok || day > now || day < addDays(now, -14) {
		return platform.UserError("Chores can be ticked on their day and up to two weeks later.")
	}
	ts, err := s.choresOn(e, day, day)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ts, func(t Turn) bool { return t.Chore.I("id") == id })
	if i < 0 {
		return platform.ErrNotFound
	}
	t := ts[i]
	p := t.Person
	if who > 0 {
		p = who
	}
	if e.kind != "adult" && e.person > 0 && p != e.person {
		return platform.UserError("You can tick your own chores, or say that you did it for somebody.")
	}
	at, points := int64(0), int64(0)
	if done {
		if t.Done() {
			return nil // somebody was faster
		}
		at = platform.Now()
		if s.house(e.ws).B("points") {
			points = t.Chore.I("points")
		}
	} else {
		by = ""
	}
	_, err = s.a.DB.Run("INSERT INTO chore_turns(chore_id,day,workspace_id,person_id,points,done_at,done_by) VALUES(?,?,?,?,?,?,?) ON CONFLICT(chore_id,day) DO UPDATE SET person_id=excluded.person_id,points=excluded.points,done_at=excluded.done_at,done_by=excluded.done_by", id, day, e.ws, p, points, at, by)
	if err == nil {
		s.changed(e.ws, "week")
	}
	return err
}

func (s *service) choreFrom(c *ctx) (Row, error) {
	_ = c.F("title")
	r := Row{"title": c.F("title"), "note": platform.Trunc(1000, c.F("note")), "start": c.F("start"), "until": c.F("until"), "audience": "family", "weeks": Row{"n": c.F("weeks")}.I("n"), "points": Row{"n": c.F("points")}.I("n")}
	if r.S("title") == "" || len([]rune(r.S("title"))) > 100 {
		return nil, platform.UserError("Give the chore a name of up to 100 characters.")
	}
	if _, ok := parseDay(r.S("start")); !ok {
		return nil, platform.UserError("Choose the first day.")
	}
	if u := r.S("until"); u != "" {
		if _, ok := parseDay(u); !ok || u < r.S("start") {
			return nil, platform.UserError("The last day must be after the first.")
		}
	}
	if !slices.Contains([]int64{1, 2, 4}, r.I("weeks")) {
		r["weeks"] = 1
	}
	if n := r.I("points"); n < 0 || n > 100 {
		return nil, platform.UserError("Give 0 to 100 points.")
	}
	if c.F("everyone") == "1" {
		r["audience"] = "everyone"
	}
	on := ""
	for _, d := range []string{"0", "1", "2", "3", "4", "5", "6"} {
		if slices.Contains(c.R.Form["on"], d) {
			on += d
		}
	}
	if len(on) == 7 {
		on = ""
	}
	r["on_days"] = on
	_, by, err := s.people(c.WSID())
	if err != nil {
		return nil, err
	}
	rota := []int64{}
	for _, w := range c.R.Form["who"] {
		for _, id := range ids(w) {
			if by[id] == nil {
				return nil, platform.UserError("This person is not part of the household.")
			}
			rota = append(rota, id)
		}
	}
	if len(rota) == 0 {
		return nil, platform.UserError("Choose at least one person.")
	}
	slices.Sort(rota)
	r["rota"] = pack(slices.Compact(rota))
	return r, nil
}

func (s *service) choreRoutes() {
	a := s.a
	a.Member("GET /app/chores", "viewer", func(c *ctx) error {
		e, h := s.look(c), s.house(c.WSID())
		now, day := today(h), c.F("day")
		if err := s.settle(e.ws, now); err != nil {
			return err
		}
		if _, ok := parseDay(day); !ok {
			day = now
		}
		from := monday(day)
		ts, err := s.choresOn(e, from, addDays(from, 6))
		if err != nil {
			return err
		}
		ps, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		// one row per chore, one column per day
		rows, days := []Row{}, []DayView{}
		for i := range 7 {
			d := addDays(from, i)
			days = append(days, DayView{Day: d, Short: dayName(d, "Mon 2"), Today: d == now})
		}
		for _, t := range ts {
			i := slices.IndexFunc(rows, func(r Row) bool { return r.I("id") == t.Chore.I("id") })
			if i < 0 {
				rows = append(rows, Row{"id": t.Chore.I("id"), "chore": t.Chore, "cells": make([]*Turn, 7)})
				i = len(rows) - 1
			}
			x := t
			rows[i]["cells"].([]*Turn)[daysBetween(from, t.Day)] = &x
		}
		d := Row{"Title": "Chores", "Rows": rows, "Days": days, "P": by, "People": ps, "From": from, "Range": dayName(from, "2 January") + " to " + dayName(addDays(from, 6), "2 January 2006"), "Prev": addDays(from, -7), "Next": addDays(from, 7), "Now": now, "Old": addDays(now, -14), "Adult": e.kind == "adult", "Me": e.person, "Points": h.B("points")}
		if e.kind == "adult" {
			d["All"], _ = a.DB.All("SELECT * FROM chores WHERE workspace_id=? ORDER BY title", e.ws)
		}
		if h.B("points") && e.kind != "helper" {
			d["Score"], err = a.DB.All("SELECT p.name,p.color,COALESCE(SUM(CASE WHEN t.day>=?2 THEN t.points END),0) AS week,COALESCE(SUM(t.points),0) AS month FROM people p JOIN chore_turns t ON t.person_id=p.id AND t.done_at>0 AND t.day>=?3 WHERE p.workspace_id=?1 GROUP BY p.id ORDER BY p.id", e.ws, monday(now), addDays(now, -27))
			if err != nil {
				return err
			}
		}
		return c.Render("chores", d)
	})
	form := func(c *ctx, r Row, title, action string) error {
		ps, _, err := s.people(c.WSID())
		if err != nil {
			return err
		}
		on := []string{}
		for _, x := range r.S("on_days") {
			on = append(on, string(x))
		}
		return c.Render("chore_form", Row{"Title": title, "Ch": r, "Rota": ids(r.S("rota")), "On": on, "People": ps, "Action": action, "DayNames": []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, "Points": s.house(c.WSID()).B("points")})
	}
	a.Member("GET /app/chores/add", "manager", func(c *ctx) error {
		return form(c, Row{"start": today(s.house(c.WSID())), "weeks": int64(1), "points": int64(1)}, "New chore", "/app/chores")
	})
	a.Member("POST /app/chores", "manager", func(c *ctx) error {
		r, err := s.choreFrom(c)
		if err != nil {
			return err
		}
		r["workspace_id"], r["created_at"], r["since"] = c.WSID(), platform.Now(), r["start"]
		if _, err := a.DB.Insert("chores", r); err != nil {
			return err
		}
		c.Audit("chore.create", r.S("title"))
		return c.Go("/app/chores", "Added.")
	})
	a.Member("GET /app/chores/{id}/edit", "manager", func(c *ctx) error {
		r, err := a.Record("chores", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		return form(c, r, "Change chore", "/app/chores/"+r.S("id"))
	})
	a.Member("POST /app/chores/{id}", "manager", func(c *ctx) error {
		old, err := a.Record("chores", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if c.F("do") == "delete" {
			if _, err := a.DB.Run("DELETE FROM chores WHERE id=?", old.I("id")); err != nil {
				return err
			}
			c.Audit("chore.delete", old.S("title"))
			return c.Go("/app/chores", "Deleted.")
		}
		now := today(s.house(c.WSID()))
		if err := s.settle(c.WSID(), now); err != nil {
			return err
		}
		r, err := s.choreFrom(c)
		if err != nil {
			return err
		}
		if r.S("rota") != old.S("rota") { // a new group starts even
			r["since"] = max(now, r.S("start"))
		}
		sets, args := []string{}, []any{}
		for k, v := range r {
			sets, args = append(sets, k+"=?"), append(args, v)
		}
		if _, err := a.DB.Run("UPDATE chores SET "+strings.Join(sets, ",")+" WHERE id=?", append(args, old.I("id"))...); err != nil {
			return err
		}
		c.Audit("chore.update", r.S("title"))
		return c.Go("/app/chores", "Saved.")
	})
	a.Member("POST /app/chores/{id}/{day}", "viewer", func(c *ctx) error {
		e, day := s.look(c), c.R.PathValue("day")
		to := "/app/chores?day=" + day
		if c.F("back") == "today" {
			to = "/app"
		}
		if c.F("do") == "give" { // hand a turn to somebody else
			if e.kind != "adult" {
				return platform.ErrForbidden
			}
			ch, err := a.Record("chores", e.ws, c.ID("id"))
			if err != nil {
				return err
			}
			p, err := a.Record("people", e.ws, Row{"n": c.F("who")}.I("n"))
			if err != nil {
				return platform.UserError("Choose a person.")
			}
			if _, ok := parseDay(day); !ok || day < today(s.house(e.ws)) || !turnOn(ch, day) {
				return platform.UserError("This turn cannot be changed any more.")
			}
			n, err := a.DB.Changed("INSERT INTO chore_turns(chore_id,day,workspace_id,person_id) VALUES(?,?,?,?) ON CONFLICT(chore_id,day) DO UPDATE SET person_id=excluded.person_id WHERE done_at=0", ch.I("id"), day, e.ws, p.I("id"))
			if err != nil {
				return err
			}
			if n == 0 {
				return c.Fail(to, "This chore is already done.")
			}
			s.changed(e.ws, "week")
			return c.Go(to, fmt.Sprintf("%s takes this turn.", p.S("name")))
		}
		who := int64(0)
		if v := (Row{"n": c.F("who")}).I("n"); v > 0 {
			if _, err := a.Record("people", e.ws, v); err != nil {
				return platform.UserError("Choose a person.")
			}
			who = v
		}
		if err := s.doChore(e, c.ID("id"), day, c.F("done") == "1", who, c.User.S("name")); err != nil {
			return err
		}
		return c.Go(to, "")
	})
	// to do
	a.Member("GET /app/todos", "viewer", func(c *ctx) error {
		e := s.look(c)
		rs, err := s.todos(e)
		if err != nil {
			return err
		}
		ps, by, err := s.people(e.ws)
		if err != nil {
			return err
		}
		now := today(s.house(e.ws))
		for _, r := range rs {
			r["late"] = r.S("due") != "" && r.S("due") < now && r.I("done_at") == 0
		}
		return c.Render("todos", Row{"Title": "To do", "Rows": rs, "People": ps, "P": by, "Adult": e.kind == "adult", "Write": e.kind != "helper"})
	})
	a.Member("POST /app/todos", "editor", func(c *ctx) error {
		e := s.look(c)
		aud := "family"
		if c.F("adults") == "1" && e.kind == "adult" {
			aud = "adults"
		}
		title, due, person := c.F("title"), c.F("due"), Row{"n": c.F("person_id")}.I("n")
		if title == "" || len([]rune(title)) > 200 {
			return platform.UserError("Write what has to be done, in up to 200 characters.")
		}
		if _, ok := parseDay(due); !ok && due != "" {
			return platform.UserError("Choose a valid day.")
		}
		if person > 0 {
			_, by, err := s.people(e.ws)
			if err != nil {
				return err
			}
			if by[person] == nil {
				return platform.UserError("This person is not part of the household.")
			}
			if aud == "adults" && by[person].S("kind") != "adult" {
				return platform.UserError(by[person].S("name") + " could not see an entry for adults only.")
			}
			if u := by[person].I("user_id"); u > 0 && u != c.UID() && by[person].S("role") != "" {
				a.Notify(u, "For you: "+platform.Trunc(80, title), "/app/todos")
			}
		}
		if _, err := a.DB.Insert("todos", Row{"workspace_id": e.ws, "title": title, "due": due, "person_id": person, "audience": aud, "created_by": c.UID(), "created_at": platform.Now()}); err != nil {
			return err
		}
		return c.Go("/app/todos", "Added.")
	})
	a.Member("POST /app/todos/{id}", "viewer", func(c *ctx) error {
		e := s.look(c)
		t, err := a.Record("todos", e.ws, c.ID("id"))
		if err != nil {
			return err
		}
		if !e.sees(t.S("audience"), e.person > 0 && t.I("person_id") == e.person) {
			return platform.ErrNotFound
		}
		to := "/app/todos"
		if c.F("back") == "today" {
			to = "/app"
		}
		switch c.F("do") {
		case "delete":
			if e.kind != "adult" && t.I("created_by") != c.UID() {
				return platform.ErrForbidden
			}
			_, err = a.DB.Run("DELETE FROM todos WHERE id=?", t.I("id"))
		case "undo":
			_, err = a.DB.Run("UPDATE todos SET done_at=0,done_by='' WHERE id=?", t.I("id"))
		default:
			_, err = a.DB.Run("UPDATE todos SET done_at=?,done_by=? WHERE id=? AND done_at=0", platform.Now(), c.User.S("name"), t.I("id"))
		}
		if err != nil {
			return err
		}
		return c.Go(to, "")
	})
}
