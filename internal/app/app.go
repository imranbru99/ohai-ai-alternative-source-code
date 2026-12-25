package app

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

const schema = `
CREATE TABLE IF NOT EXISTS house(workspace_id INTEGER PRIMARY KEY, timezone TEXT NOT NULL, month_first INTEGER NOT NULL DEFAULT 0, points INTEGER NOT NULL DEFAULT 0, helper_list INTEGER NOT NULL DEFAULT 0, servings INTEGER NOT NULL DEFAULT 4, look_at TEXT NOT NULL DEFAULT '18:00', letter_days INTEGER NOT NULL DEFAULT 90, fridge_token TEXT NOT NULL DEFAULT '', fridge_hash TEXT NOT NULL DEFAULT '', letter_token TEXT NOT NULL DEFAULT '', letter_hash TEXT NOT NULL DEFAULT '');
CREATE UNIQUE INDEX IF NOT EXISTS ix_house_fridge ON house(fridge_hash) WHERE fridge_hash<>'';
CREATE UNIQUE INDEX IF NOT EXISTS ix_house_letter ON house(letter_hash) WHERE letter_hash<>'';
CREATE TABLE IF NOT EXISTS people(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, name TEXT NOT NULL, color INTEGER NOT NULL DEFAULT 0, kind TEXT NOT NULL, user_id INTEGER NOT NULL DEFAULT 0, mail INTEGER NOT NULL DEFAULT 1, feed_token TEXT NOT NULL DEFAULT '', feed_hash TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_people ON people(workspace_id,id);
CREATE UNIQUE INDEX IF NOT EXISTS ix_people_user ON people(workspace_id,user_id) WHERE user_id>0;
CREATE UNIQUE INDEX IF NOT EXISTS ix_people_feed ON people(feed_hash) WHERE feed_hash<>'';
CREATE TABLE IF NOT EXISTS absences(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, person_id INTEGER NOT NULL REFERENCES people(id) ON DELETE CASCADE, day TEXT NOT NULL, last TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS ix_absences ON absences(workspace_id);
CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, title TEXT NOT NULL, place TEXT NOT NULL DEFAULT '', day TEXT NOT NULL, days INTEGER NOT NULL DEFAULT 1, start TEXT NOT NULL DEFAULT '', stop TEXT NOT NULL DEFAULT '', repeat TEXT NOT NULL DEFAULT '', until TEXT NOT NULL DEFAULT '', audience TEXT NOT NULL DEFAULT 'family', who TEXT NOT NULL DEFAULT '', lift INTEGER NOT NULL DEFAULT 0, driver_id INTEGER NOT NULL DEFAULT 0, pickup_id INTEGER NOT NULL DEFAULT 0, bring TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', remind INTEGER NOT NULL DEFAULT 60, letter_id INTEGER NOT NULL DEFAULT 0, created_by INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_events ON events(workspace_id,day);
CREATE TABLE IF NOT EXISTS event_days(event_id INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE, day TEXT NOT NULL, off INTEGER NOT NULL DEFAULT 0, driver_id INTEGER NOT NULL DEFAULT -1, pickup_id INTEGER NOT NULL DEFAULT -1, PRIMARY KEY(event_id,day));
CREATE TABLE IF NOT EXISTS letters(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, subject TEXT NOT NULL, sender TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, day TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'new', engine TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', unsure TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_letters ON letters(workspace_id,id);
CREATE TABLE IF NOT EXISTS letter_items(id INTEGER PRIMARY KEY AUTOINCREMENT, letter_id INTEGER NOT NULL REFERENCES letters(id) ON DELETE CASCADE, workspace_id INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, day TEXT NOT NULL DEFAULT '', last TEXT NOT NULL DEFAULT '', start TEXT NOT NULL DEFAULT '', stop TEXT NOT NULL DEFAULT '', place TEXT NOT NULL DEFAULT '', repeat TEXT NOT NULL DEFAULT '', who TEXT NOT NULL DEFAULT '', quote TEXT NOT NULL DEFAULT '', hint TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open', made TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS ix_letter_items ON letter_items(letter_id,id);
CREATE TABLE IF NOT EXISTS todos(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, title TEXT NOT NULL, person_id INTEGER NOT NULL DEFAULT 0, due TEXT NOT NULL DEFAULT '', audience TEXT NOT NULL DEFAULT 'family', letter_id INTEGER NOT NULL DEFAULT 0, done_at INTEGER NOT NULL DEFAULT 0, done_by TEXT NOT NULL DEFAULT '', created_by INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_todos ON todos(workspace_id,done_at);
CREATE TABLE IF NOT EXISTS meals(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, day TEXT NOT NULL, slot TEXT NOT NULL, title TEXT NOT NULL, recipe_id INTEGER NOT NULL DEFAULT 0, servings INTEGER NOT NULL, listed INTEGER NOT NULL DEFAULT 0, UNIQUE(workspace_id,day,slot));
CREATE TABLE IF NOT EXISTS buys(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, key TEXT NOT NULL, name TEXT NOT NULL, qty REAL NOT NULL DEFAULT 0, unit TEXT NOT NULL DEFAULT '', aisle TEXT NOT NULL, meal_id INTEGER NOT NULL DEFAULT 0, dish TEXT NOT NULL DEFAULT '', added_by TEXT NOT NULL DEFAULT '', done_at INTEGER NOT NULL DEFAULT 0, done_by TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_buys ON buys(workspace_id,id);
CREATE TABLE IF NOT EXISTS aisle_memory(workspace_id INTEGER NOT NULL, key TEXT NOT NULL, aisle TEXT NOT NULL, PRIMARY KEY(workspace_id,key));
CREATE TABLE IF NOT EXISTS chores(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, title TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', rota TEXT NOT NULL, on_days TEXT NOT NULL DEFAULT '', weeks INTEGER NOT NULL DEFAULT 1, start TEXT NOT NULL, since TEXT NOT NULL, until TEXT NOT NULL DEFAULT '', settled TEXT NOT NULL DEFAULT '', audience TEXT NOT NULL DEFAULT 'family', points INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_chores ON chores(workspace_id,id);
CREATE TABLE IF NOT EXISTS chore_turns(chore_id INTEGER NOT NULL REFERENCES chores(id) ON DELETE CASCADE, day TEXT NOT NULL, workspace_id INTEGER NOT NULL, person_id INTEGER NOT NULL, points INTEGER NOT NULL DEFAULT 0, done_at INTEGER NOT NULL DEFAULT 0, done_by TEXT NOT NULL DEFAULT '', PRIMARY KEY(chore_id,day));
CREATE INDEX IF NOT EXISTS ix_chore_turns ON chore_turns(workspace_id,day);
CREATE TABLE IF NOT EXISTS sent(workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL, key TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(workspace_id,user_id,key));
`

type service struct {
	a *platform.App
	// mail sends a private message; tests replace it to read what was sent
	mail func(to, subject, body string)
	mu   sync.Mutex // guards the steps “look, then write” of lifts and chores
}

// Setup registers modules, pages and background work.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a, mail: a.MailPrivate}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	if _, err := a.DB.Exec("UPDATE letters SET status='new' WHERE status='reading'"); err != nil {
		return err
	}
	s.calendarRoutes()
	s.letterRoutes()
	s.mealRoutes()
	s.choreRoutes()
	s.houseRoutes()
	s.outsideRoutes()
	s.apiRoutes()
	a.Dashboard = s.today
	a.Starter = s.starter
	a.Every(bg, 2*time.Second, s.readWaiting)
	a.Every(bg, 20*time.Second, func(context.Context) { s.remind(time.Now()) })
	a.Every(bg, time.Hour, func(context.Context) { s.tidy(time.Now()) })
	return nil
}

func (s *service) modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "recipes", Title: "Recipes", Singular: "recipe", Order: "name", Desc: "Your own dishes. Planned meals take their ingredients from here.", Fields: []platform.Field{
			{Name: "name", Label: "Dish", Type: "text", Required: true, List: true},
			{Name: "servings", Label: "Servings", Type: "number", Default: "4", List: true, Help: "The ingredients below are for this many people."},
			{Name: "minutes", Label: "Minutes", Type: "number", Default: "30", List: true},
			{Name: "ingredients", Label: "Ingredients", Type: "textarea", Required: true, Help: "One per line, amount first: 400 g pasta, 2 onions, 1/2 cup cream, salt."},
			{Name: "steps", Label: "Steps", Type: "textarea"},
		}, Check: func(_ *ctx, r Row) error {
			if _, set := r["servings"]; set && (r.I("servings") < 1 || r.I("servings") > 100) {
				return platform.UserError("Servings must be between 1 and 100.")
			}
			if r.I("minutes") < 0 || r.I("minutes") > 6000 {
				return platform.UserError("Enter the minutes as a number.")
			}
			return nil
		}},
		{Key: "house_notes", Title: "House notes", Singular: "note", Write: "manager", Order: "name", Desc: "Things that everybody in the house may read, helpers too: the doctor’s number, bedtime, how the oven works.", Fields: []platform.Field{
			{Name: "name", Label: "Title", Type: "text", Required: true, List: true},
			{Name: "text", Label: "Note", Type: "textarea", Required: true, List: true},
		}},
	}
}

func (s *service) tx(fn func(*sql.Tx) error) error {
	t, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	if err := fn(t); err != nil {
		_ = t.Rollback()
		return err
	}
	return t.Commit()
}

// house returns the household settings and creates them once.
func (s *service) house(ws int64) Row {
	h, _ := s.a.DB.One("SELECT * FROM house WHERE workspace_id=?", ws)
	if h == nil {
		o, _ := s.a.DB.One("SELECT u.timezone FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? AND m.role='owner'", ws)
		z := o.S("timezone")
		if z == "" {
			z = "UTC"
		}
		_, _ = s.a.DB.Run("INSERT OR IGNORE INTO house(workspace_id,timezone) VALUES(?,?)", ws, z)
		h, _ = s.a.DB.One("SELECT * FROM house WHERE workspace_id=?", ws)
	}
	return h
}

func zone(h Row) *time.Location {
	if l, err := time.LoadLocation(h.S("timezone")); err == nil {
		return l
	}
	return time.UTC
}

func today(h Row) string { return time.Now().In(zone(h)).Format(dayForm) }

var kinds = map[string]string{"owner": "adult", "manager": "adult", "editor": "child", "viewer": "helper"}

// people returns the household. The kind of a person with a login follows from their role.
func (s *service) people(ws int64) ([]Row, map[int64]Row, error) {
	rs, err := s.a.DB.All("SELECT p.*,COALESCE(m.role,'') AS role FROM people p LEFT JOIN members m ON m.workspace_id=p.workspace_id AND m.user_id=p.user_id WHERE p.workspace_id=? ORDER BY p.id", ws)
	by := map[int64]Row{}
	for _, r := range rs {
		if k := kinds[r.S("role")]; k != "" {
			r["kind"] = k
		}
		by[r.I("id")] = r
	}
	rank := map[string]int{"adult": 0, "child": 1, "helper": 2}
	slices.SortStableFunc(rs, func(a, b Row) int { return rank[a.S("kind")] - rank[b.S("kind")] })
	return rs, by, err
}

func (s *service) addPerson(ws int64, name, kind string, user int64) (int64, error) {
	used := map[int64]int{}
	rs, err := s.a.DB.All("SELECT color FROM people WHERE workspace_id=?", ws)
	if err != nil {
		return 0, err
	}
	for _, r := range rs {
		used[r.I("color")]++
	}
	color := int64(0)
	for i := int64(1); i < 10; i++ {
		if used[i] < used[color] {
			color = i
		}
	}
	return s.a.DB.Insert("people", Row{"workspace_id": ws, "name": name, "color": color, "kind": kind, "user_id": user, "created_at": platform.Now()})
}

// eye is the point of view of whoever looks: what is visible depends on it.
type eye struct {
	ws, person int64
	kind       string // adult, child or helper
}

// look returns the view of the signed-in person and gives new members a profile.
func (s *service) look(c *ctx) eye {
	e := eye{ws: c.WSID(), kind: kinds[c.Role]}
	p, _ := s.a.DB.One("SELECT id FROM people WHERE workspace_id=? AND user_id=?", e.ws, c.UID())
	if p == nil {
		first, _, _ := strings.Cut(strings.TrimSpace(c.User.S("name")), " ")
		_, _ = s.addPerson(e.ws, platform.Trunc(40, first), e.kind, c.UID())
		p, _ = s.a.DB.One("SELECT id FROM people WHERE workspace_id=? AND user_id=?", e.ws, c.UID())
	}
	e.person = p.I("id")
	return e
}

// keyEye is the view of an API key. A key is nobody’s person, so it sees no adults’ entries.
func keyEye(c *ctx) eye { return eye{ws: c.WSID(), kind: kinds[c.Role]} }

func (e eye) sees(audience string, involved bool) bool {
	switch e.kind {
	case "adult":
		return true
	case "child":
		return audience != "adults"
	case "helper":
		return audience == "everyone" || audience == "family" && involved
	}
	return false
}

// occs lists the visible events of some days, in order.
func (s *service) occs(e eye, from, to string) ([]Occ, error) {
	evs, err := s.a.DB.All("SELECT * FROM events WHERE workspace_id=? AND day<=? AND (repeat<>'' OR day>=?) AND (until='' OR repeat='' OR until>=?)", e.ws, to, addDays(from, -60), addDays(from, -60))
	if err != nil {
		return nil, err
	}
	ds, err := s.a.DB.All("SELECT d.* FROM event_days d JOIN events e ON e.id=d.event_id WHERE e.workspace_id=? AND d.day BETWEEN ? AND ?", e.ws, addDays(from, -60), to)
	if err != nil {
		return nil, err
	}
	by := map[int64]map[string]Row{}
	for _, d := range ds {
		if by[d.I("event_id")] == nil {
			by[d.I("event_id")] = map[string]Row{}
		}
		by[d.I("event_id")][d.S("day")] = d
	}
	out := []Occ{}
	for _, ev := range evs {
		for _, o := range expand(ev, by[ev.I("id")], from, to) {
			if e.sees(ev.S("audience"), o.Has(e.person)) {
				out = append(out, o)
			}
		}
	}
	sortOccs(out)
	return out, nil
}

// occ returns one visible event on one day.
func (s *service) occ(e eye, id int64, day string) (Occ, error) {
	ev, err := s.a.Record("events", e.ws, id)
	if err != nil {
		return Occ{}, err
	}
	if day == "" {
		day = ev.S("day")
	}
	if _, ok := parseDay(day); !ok {
		return Occ{}, platform.ErrNotFound
	}
	d, err := s.a.DB.One("SELECT * FROM event_days WHERE event_id=? AND day=?", id, day)
	if err != nil {
		return Occ{}, err
	}
	m := map[string]Row{}
	if d != nil {
		m[day] = d
	}
	for _, o := range expand(ev, m, day, day) {
		if o.Day == day && e.sees(ev.S("audience"), o.Has(e.person)) {
			return o, nil
		}
	}
	return Occ{}, platform.ErrNotFound
}

// away returns a function that tells whether a person is away on a day.
func (s *service) away(ws int64) (func(int64, string) bool, error) {
	rs, err := s.a.DB.All("SELECT * FROM absences WHERE workspace_id=?", ws)
	return func(p int64, day string) bool {
		return slices.ContainsFunc(rs, func(r Row) bool { return r.I("person_id") == p && r.S("day") <= day && day <= r.S("last") })
	}, err
}

// choresOn works out the visible turns of some days.
func (s *service) choresOn(e eye, from, to string) ([]Turn, error) {
	cs, err := s.a.DB.All("SELECT * FROM chores WHERE workspace_id=? ORDER BY id", e.ws)
	if err != nil {
		return nil, err
	}
	past, err := s.a.DB.All("SELECT * FROM chore_turns WHERE workspace_id=? AND day>=?", e.ws, addDays(from, -366))
	if err != nil {
		return nil, err
	}
	away, err := s.away(e.ws)
	if err != nil {
		return nil, err
	}
	by := map[int64][]Row{}
	for _, r := range past {
		by[r.I("chore_id")] = append(by[r.I("chore_id")], r)
	}
	out := []Turn{}
	for _, ch := range cs {
		if ch.S("audience") != "everyone" && e.kind == "helper" {
			// a helper sees a turn only when it is their own
			for _, t := range turns(ch, by[ch.I("id")], away, from, to) {
				if e.person > 0 && t.Person == e.person {
					out = append(out, t)
				}
			}
			continue
		}
		out = append(out, turns(ch, by[ch.I("id")], away, from, to)...)
	}
	slices.SortStableFunc(out, func(a, b Turn) int { return strings.Compare(a.Day, b.Day) })
	return out, nil
}

// settle stores the turns of past days, so that later changes do not rewrite them.
func (s *service) settle(ws int64, now string) error {
	cs, err := s.a.DB.All("SELECT * FROM chores WHERE workspace_id=? AND settled<?", ws, addDays(now, -1))
	if err != nil || len(cs) == 0 {
		return err
	}
	away, err := s.away(ws)
	if err != nil {
		return err
	}
	for _, ch := range cs {
		from := max(ch.S("start"), ch.S("since"), addDays(now, -366))
		if ch.S("settled") != "" {
			from = max(from, addDays(ch.S("settled"), 1))
		}
		past, err := s.a.DB.All("SELECT * FROM chore_turns WHERE chore_id=?", ch.I("id"))
		if err != nil {
			return err
		}
		if err := s.tx(func(t *sql.Tx) error {
			if from < now {
				for _, x := range turns(ch, past, away, from, addDays(now, -1)) {
					if _, err := t.Exec("INSERT OR IGNORE INTO chore_turns(chore_id,day,workspace_id,person_id) VALUES(?,?,?,?)", ch.I("id"), x.Day, ws, x.Person); err != nil {
						return err
					}
				}
			}
			_, err := t.Exec("UPDATE chores SET settled=? WHERE id=?", addDays(now, -1), ch.I("id"))
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) meals(ws int64, from, to string) ([]Row, error) {
	return s.a.DB.All("SELECT * FROM meals WHERE workspace_id=? AND day BETWEEN ? AND ? ORDER BY day,slot DESC", ws, from, to)
}

// todos lists visible tasks: open ones first by date, then those done in the last days.
func (s *service) todos(e eye) ([]Row, error) {
	rs, err := s.a.DB.All("SELECT * FROM todos WHERE workspace_id=? AND (done_at=0 OR done_at>?) ORDER BY done_at>0,CASE WHEN due='' THEN '9' ELSE due END,id LIMIT 500", e.ws, platform.Now()-3*86400)
	return slices.DeleteFunc(rs, func(r Row) bool { return !e.sees(r.S("audience"), e.person > 0 && r.I("person_id") == e.person) }), err
}

func (s *service) mayShop(e eye) bool {
	return e.kind != "helper" || s.house(e.ws).B("helper_list")
}

func (s *service) lines(ws int64) ([]Line, error) {
	rs, err := s.a.DB.All("SELECT * FROM buys WHERE workspace_id=? ORDER BY id", ws)
	return group(rs), err
}

// changed tells open pages of the household to load a part again. It carries no content.
func (s *service) changed(ws int64, what string) {
	s.a.Hub.Publish(fmt.Sprintf("ws:%d", ws), what, Row{})
}
