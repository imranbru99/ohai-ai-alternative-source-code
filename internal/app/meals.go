package app

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

func (s *service) aisle(ws int64, key, unit string) string {
	if m, _ := s.a.DB.One("SELECT aisle FROM aisle_memory WHERE workspace_id=? AND key=?", ws, key); m != nil {
		return m.S("aisle")
	}
	if unit == "can" || unit == "jar" {
		return "Dry goods and tins"
	}
	return aisleOf(key)
}

func (s *service) addBuys(ws int64, by string, bs []Buy) error {
	if len(bs) == 0 {
		return platform.UserError("Write what to buy.")
	}
	if s.a.DB.Int("SELECT COUNT(*) FROM buys WHERE workspace_id=?", ws) > 2000 {
		return platform.UserError("The list is full. Clear the basket first.")
	}
	for _, b := range bs {
		if len([]rune(b.Name)) > 80 {
			return platform.UserError("Keep each entry under 80 characters.")
		}
	}
	for _, b := range bs {
		k := single(b.Name)
		if _, err := s.a.DB.Insert("buys", Row{"workspace_id": ws, "key": k, "name": upper(b.Name), "qty": b.Qty, "unit": b.Unit, "aisle": s.aisle(ws, k, b.Unit), "added_by": by, "created_at": platform.Now()}); err != nil {
			return err
		}
	}
	s.changed(ws, "list")
	return nil
}

// listMeals puts the ingredients of planned meals on the list. Every meal goes there once.
func (s *service) listMeals(ws int64, from, to string) (int, error) {
	ms, err := s.a.DB.All("SELECT m.id,m.title,m.servings,r.ingredients,r.servings AS serves FROM meals m JOIN recipes r ON r.id=m.recipe_id AND r.workspace_id=m.workspace_id WHERE m.workspace_id=? AND m.day BETWEEN ? AND ? AND m.listed=0 ORDER BY m.day", ws, from, to)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, m := range ms {
		type entry struct {
			Buy
			key, aisle string
		}
		es := []entry{}
		for _, l := range strings.Split(strings.ReplaceAll(m.S("ingredients"), "\r", ""), "\n") {
			if b := parseBuy(l); b.Name != "" && len(es) < 80 {
				b.Qty = b.Qty * float64(m.I("servings")) / float64(max(1, m.I("serves")))
				b.Name = platform.Trunc(80, b.Name)
				k := single(b.Name)
				es = append(es, entry{b, k, s.aisle(ws, k, b.Unit)})
			}
		}
		err := s.tx(func(t *sql.Tx) error {
			res, err := t.Exec("UPDATE meals SET listed=1 WHERE id=? AND listed=0", m.I("id"))
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); k == 0 {
				return nil
			}
			n++
			for _, e := range es {
				if _, err := t.Exec("INSERT INTO buys(workspace_id,key,name,qty,unit,aisle,meal_id,dish,created_at) VALUES(?,?,?,?,?,?,?,?,?)", ws, e.key, upper(e.Name), e.Qty, e.Unit, e.aisle, m.I("id"), m.S("title"), platform.Now()); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return n, err
		}
	}
	s.changed(ws, "list")
	return n, nil
}

// setMeal plans, changes or removes one meal. Ingredients of the old plan leave the list unless they are
// already in the basket.
func (s *service) setMeal(ws int64, day, slot, title string, recipe, servings int64) error {
	return s.tx(func(t *sql.Tx) error {
		if _, err := t.Exec("DELETE FROM buys WHERE done_at=0 AND workspace_id=?1 AND meal_id IN (SELECT id FROM meals WHERE workspace_id=?1 AND day=?2 AND slot=?3)", ws, day, slot); err != nil {
			return err
		}
		if _, err := t.Exec("DELETE FROM meals WHERE workspace_id=? AND day=? AND slot=?", ws, day, slot); err != nil {
			return err
		}
		if title == "" {
			return nil
		}
		_, err := t.Exec("INSERT INTO meals(workspace_id,day,slot,title,recipe_id,servings) VALUES(?,?,?,?,?,?)", ws, day, slot, title, recipe, servings)
		return err
	})
}

// atHome counts the people who eat at home on a day. Helpers are not counted.
func (s *service) atHome(ws int64, day string) int64 {
	ps, _, _ := s.people(ws)
	away, err := s.away(ws)
	n := int64(0)
	for _, p := range ps {
		if p.S("kind") != "helper" && err == nil && !away(p.I("id"), day) {
			n++
		}
	}
	return max(1, n)
}

// tick marks entries as bought or not. Saying the same twice changes nothing, so two shoppers cannot
// undo each other.
func (s *service) tick(ws int64, list string, done bool, by string) (int64, error) {
	ns := ids(list)
	if len(ns) == 0 || len(ns) > 500 {
		return 0, platform.UserError("This entry is no longer on the list.")
	}
	in := strings.Trim(pack(ns), ",") // numbers only
	q, args := "UPDATE buys SET done_at=0,done_by='' WHERE workspace_id=? AND done_at>0 AND id IN ("+in+")", []any{ws}
	if done {
		q, args = "UPDATE buys SET done_at=?,done_by=? WHERE workspace_id=? AND done_at=0 AND id IN ("+in+")", []any{platform.Now(), by, ws}
	}
	n, err := s.a.DB.Changed(q, args...)
	if n > 0 {
		s.changed(ws, "list")
	}
	return n, err
}

// Aisle is a part of the shop.
type Aisle struct {
	Name  string
	Lines []Line
}

func (s *service) shop(ws int64) (Row, error) {
	ls, err := s.lines(ws)
	if err != nil {
		return nil, err
	}
	out, done, open := []Aisle{}, []Line{}, 0
	for _, a := range aisles {
		x := Aisle{Name: a.key}
		for _, l := range ls {
			if l.Aisle == a.key && !l.Done {
				x.Lines = append(x.Lines, l)
				open++
			}
		}
		if len(x.Lines) > 0 {
			out = append(out, x)
		}
	}
	for _, l := range ls {
		if l.Done {
			done = append(done, l)
		}
	}
	return Row{"Aisles": out, "Done": done, "OpenN": open}, nil
}

func aisleNames() []string {
	out := []string{}
	for _, a := range aisles {
		out = append(out, a.key)
	}
	return out
}

func (s *service) mealRoutes() {
	a := s.a
	a.Member("GET /app/meals", "viewer", func(c *ctx) error {
		e, h := s.look(c), s.house(c.WSID())
		now, day := today(h), c.F("day")
		if _, ok := parseDay(day); !ok {
			day = now
		}
		from := monday(day)
		ds, err := s.days(e, from, 7)
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT id,name,minutes FROM recipes WHERE workspace_id=? ORDER BY name LIMIT 500", e.ws)
		if err != nil {
			return err
		}
		type slot struct {
			Slot string
			Meal Row
		}
		plan := []Row{}
		waiting := 0
		for _, d := range ds {
			row := Row{"day": d.Day, "name": d.Name, "today": d.Today, "over": d.Day < now, "home": s.atHome(e.ws, d.Day)}
			slots := []slot{{"lunch", nil}, {"dinner", nil}}
			for _, m := range d.Meals {
				if m.S("slot") == "lunch" {
					slots[0].Meal = m
				} else {
					slots[1].Meal = m
				}
				if m.I("recipe_id") > 0 && !m.B("listed") && d.Day >= now {
					waiting++
				}
			}
			row["slots"] = slots
			plan = append(plan, row)
		}
		return c.Render("meals", Row{"Title": "Meals", "Plan": plan, "Recipes": rs, "From": from, "Range": dayName(from, "2 January") + " to " + dayName(addDays(from, 6), "2 January 2006"), "Prev": addDays(from, -7), "Next": addDays(from, 7), "Write": e.kind != "helper", "Waiting": waiting})
	})
	a.Member("POST /app/meals", "editor", func(c *ctx) error {
		ws, day, slot := c.WSID(), c.F("day"), c.F("slot")
		if _, ok := parseDay(day); !ok || !slices.Contains([]string{"lunch", "dinner"}, slot) {
			return platform.UserError("Choose a day.")
		}
		to := "/app/meals?day=" + day
		title, recipe, servings := platform.Trunc(100, c.F("title")), Row{"n": c.F("recipe")}.I("n"), Row{"n": c.F("servings")}.I("n")
		if recipe > 0 {
			r, err := a.Record("recipes", ws, recipe)
			if err != nil {
				return platform.UserError("This recipe does not exist any more.")
			}
			title = r.S("name")
		}
		if servings == 0 {
			servings = s.atHome(ws, day)
		}
		if servings < 1 || servings > 100 {
			return platform.UserError("Plan for 1 to 100 people.")
		}
		if c.F("do") == "clear" {
			title = ""
		} else if title == "" {
			return platform.UserError("Choose a recipe or write what there is.")
		}
		if err := s.setMeal(ws, day, slot, title, recipe, servings); err != nil {
			return err
		}
		s.changed(ws, "list")
		return c.Go(to, "Saved.")
	})
	a.Member("POST /app/meals/list", "editor", func(c *ctx) error {
		from := c.F("from")
		if _, ok := parseDay(from); !ok {
			return platform.UserError("Choose a week.")
		}
		n, err := s.listMeals(c.WSID(), max(from, today(s.house(c.WSID()))), addDays(from, 6))
		if err != nil {
			return err
		}
		if n == 0 {
			return c.Go("/app/meals?day="+from, "Everything from this week is already on the list.")
		}
		return c.Go("/app/list", fmt.Sprintf("Added the ingredients of %d meals.", n))
	})
	a.Member("POST /app/meals/fill", "editor", func(c *ctx) error {
		ws, from := c.WSID(), c.F("from")
		if _, ok := parseDay(from); !ok {
			return platform.UserError("Choose a week.")
		}
		// dishes that were not on the table for the longest time come first
		rs, err := a.DB.All("SELECT r.id,r.name,(SELECT MAX(day) FROM meals m WHERE m.recipe_id=r.id AND m.day<=?2) AS last FROM recipes r WHERE r.workspace_id=?1 AND r.id NOT IN (SELECT recipe_id FROM meals WHERE workspace_id=?1 AND day BETWEEN ?3 AND ?2) ORDER BY last IS NOT NULL,last,r.id", ws, addDays(from, 6), from)
		if err != nil {
			return err
		}
		n := 0
		for i := range 7 {
			day := addDays(from, i)
			if n == len(rs) {
				break
			}
			if day < today(s.house(ws)) || a.DB.Int("SELECT COUNT(*) FROM meals WHERE workspace_id=? AND day=? AND slot='dinner'", ws, day) > 0 {
				continue
			}
			if err := s.setMeal(ws, day, "dinner", rs[n].S("name"), rs[n].I("id"), s.atHome(ws, day)); err != nil {
				return err
			}
			n++
		}
		if n == 0 {
			return c.Go("/app/meals?day="+from, "Nothing to fill: every evening is planned, or all recipes are already in this week.")
		}
		return c.Go("/app/meals?day="+from, fmt.Sprintf("Planned %d evenings with dishes you have not had for a while.", n))
	})
	shopper := func(c *ctx) (eye, error) {
		e := s.look(c)
		if !s.mayShop(e) {
			return e, platform.ErrForbidden
		}
		return e, nil
	}
	list := func(page string) platform.Handler {
		return func(c *ctx) error {
			e := s.look(c)
			if !s.mayShop(e) {
				if page == "list" {
					return c.Render("closed", Row{"Title": "Shopping list", "Text": "The adults have not opened the shopping list for helpers."})
				}
				return platform.ErrForbidden
			}
			d, err := s.shop(e.ws)
			if err != nil {
				return err
			}
			d["Title"], d["AisleNames"], d["Fridge"] = "Shopping list", aisleNames(), ""
			return c.Render(page, d)
		}
	}
	a.Member("GET /app/list", "viewer", list("list"))
	a.Member("GET /app/list/part", "viewer", list("list_part"))
	a.Member("POST /app/list", "viewer", func(c *ctx) error {
		e, err := shopper(c)
		if err != nil {
			return err
		}
		if len(c.F("text")) > 4000 {
			return platform.UserError("That is too much at once.")
		}
		if err := s.addBuys(e.ws, c.User.S("name"), splitBuys(c.F("text"))); err != nil {
			return err
		}
		return c.Go("/app/list", "")
	})
	a.Member("POST /app/list/tick", "viewer", func(c *ctx) error {
		e, err := shopper(c)
		if err != nil {
			return err
		}
		if _, err := s.tick(e.ws, c.F("ids"), c.F("done") == "1", c.User.S("name")); err != nil {
			return err
		}
		return c.Go("/app/list", "")
	})
	a.Member("POST /app/list/change", "viewer", func(c *ctx) error {
		e, err := shopper(c)
		if err != nil {
			return err
		}
		in := strings.Trim(pack(ids(c.F("ids"))), ",")
		if in == "" {
			return platform.UserError("This entry is no longer on the list.")
		}
		if c.F("do") == "remove" {
			if _, err := a.DB.Run("DELETE FROM buys WHERE workspace_id=? AND id IN ("+in+")", e.ws); err != nil {
				return err
			}
		} else {
			to := c.F("aisle")
			if !slices.Contains(aisleNames(), to) {
				return platform.UserError("Choose a part of the shop.")
			}
			b, err := a.DB.One("SELECT key FROM buys WHERE workspace_id=? AND id IN ("+in+") LIMIT 1", e.ws)
			if err != nil {
				return err
			}
			if b == nil {
				return platform.UserError("This entry is no longer on the list.")
			}
			if _, err := a.DB.Run("INSERT INTO aisle_memory(workspace_id,key,aisle) VALUES(?,?,?) ON CONFLICT(workspace_id,key) DO UPDATE SET aisle=excluded.aisle", e.ws, b.S("key"), to); err != nil {
				return err
			}
			if _, err := a.DB.Run("UPDATE buys SET aisle=? WHERE workspace_id=? AND key=?", to, e.ws, b.S("key")); err != nil {
				return err
			}
		}
		s.changed(e.ws, "list")
		return c.Go("/app/list", "")
	})
	a.Member("POST /app/list/clear", "editor", func(c *ctx) error {
		if _, err := a.DB.Run("DELETE FROM buys WHERE workspace_id=? AND done_at>0", c.WSID()); err != nil {
			return err
		}
		s.changed(c.WSID(), "list")
		return c.Go("/app/list", "The basket is empty.")
	})
}
