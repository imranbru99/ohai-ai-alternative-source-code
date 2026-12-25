package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

// home starts a household with an adult, an older child, a helper and a small child.
func home(t *testing.T) (*service, int64, map[string]int64) {
	t.Helper()
	web := fstest.MapFS{"templates/_base.html": {Data: []byte("")}, "templates/a.html": {Data: []byte("")}, "static/x": {Data: []byte("")}}
	a, err := platform.New(platform.Config{DataDir: t.TempDir(), Secret: "test", BaseURL: "http://x"}, Brand, web)
	if err != nil {
		t.Fatal(err)
	}
	x, cancel := context.WithCancel(context.Background())
	cancel() // no background work
	if err := Setup(x, a); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.DB.Close() })
	// the real log keeps no text, so these tests keep it themselves
	letters := func(to, subject, body string) {
		if _, err := a.DB.Insert("emails", Row{"recipient": to, "subject": subject, "body": body, "status": "test", "created_at": platform.Now()}); err != nil {
			t.Error(err)
		}
	}
	s, p := &service{a: a, mail: letters}, map[string]int64{}
	ws := int64(0)
	for _, u := range [][2]string{{"Ada", "owner"}, {"Bo", "manager"}, {"Cleo", "editor"}, {"Dan", "viewer"}} {
		id, err := a.CreateUser(u[0], strings.ToLower(u[0])+"@x.test", "a-long-password", "user")
		if err != nil {
			t.Fatal(err)
		}
		if ws == 0 {
			if ws, err = a.CreateWorkspace("Home", id); err != nil {
				t.Fatal(err)
			}
			p["Ada"] = a.DB.Int("SELECT id FROM people WHERE user_id=?", id)
			continue
		}
		if err := a.AddMember(ws, id, u[1]); err != nil {
			t.Fatal(err)
		}
		if p[u[0]], err = s.addPerson(ws, u[0], kinds[u[1]], id); err != nil {
			t.Fatal(err)
		}
	}
	if p["Kit"], err = s.addPerson(ws, "Kit", "child", 0); err != nil {
		t.Fatal(err)
	}
	return s, ws, p
}

func (s *service) put(t *testing.T, table string, r Row) int64 {
	t.Helper()
	r["created_at"] = platform.Now()
	id, err := s.a.DB.Insert(table, r)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func titles(os []Occ) string {
	out := []string{}
	for _, o := range os {
		out = append(out, o.Title())
	}
	return strings.Join(out, ",")
}

func TestSight(t *testing.T) {
	s, ws, p := home(t)
	d := "2027-03-01"
	fam := s.put(t, "events", Row{"workspace_id": ws, "title": "family", "day": d, "repeat": "daily", "who": pack([]int64{p["Kit"]}), "lift": 1})
	s.put(t, "events", Row{"workspace_id": ws, "title": "adults", "day": d, "audience": "adults"})
	s.put(t, "events", Row{"workspace_id": ws, "title": "open", "day": d, "audience": "everyone"})
	s.put(t, "events", Row{"workspace_id": ws, "title": "with Dan", "day": d, "who": pack([]int64{p["Dan"]})})
	s.put(t, "events", Row{"workspace_id": ws + 1, "title": "foreign", "day": d, "audience": "everyone"})
	if _, err := s.a.DB.Run("INSERT INTO event_days(event_id,day,driver_id) VALUES(?,?,?)", fam, "2027-03-02", p["Dan"]); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		e         eye
		day, want string
	}{
		{eye{ws, p["Ada"], "adult"}, d, "family,adults,open,with Dan"},
		{eye{ws, p["Cleo"], "child"}, d, "family,open,with Dan"},
		{eye{ws, p["Dan"], "helper"}, d, "open,with Dan"},
		{eye{ws, p["Dan"], "helper"}, "2027-03-02", "family"}, // only the day on which Dan drives
		{eye{ws, p["Dan"], "helper"}, "2027-03-03", ""},
		{eye{ws, 0, "helper"}, d, "open"}, // a read-only key
		{eye{ws, 0, "child"}, d, "family,open,with Dan"},
		{eye{ws, 0, ""}, d, ""},
	} {
		os, err := s.occs(c.e, c.day, c.day)
		if err != nil || titles(os) != c.want {
			t.Errorf("%v on %s: %q, want %q %v", c.e, c.day, titles(os), c.want, err)
		}
	}
	if _, err := s.occ(eye{ws, p["Dan"], "helper"}, fam, "2027-03-03"); err == nil {
		t.Error("a helper opened a day without them")
	}
}

func TestTicking(t *testing.T) {
	s, ws, _ := home(t)
	if err := s.addBuys(ws, "Ada", splitBuys("1 kg flour, 200 g flour, milk")); err != nil {
		t.Fatal(err)
	}
	ls, _ := s.lines(ws)
	if len(ls) != 2 || ls[0].Amount != "1.2 kg" {
		t.Fatal(ls)
	}
	// many shoppers tick different and equal lines while others add things
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := s.tick(ws, ls[i%2].Join(), true, fmt.Sprint("shopper", i)); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := s.addBuys(ws, "Bo", []Buy{{Qty: 10, Unit: "g", Name: "flour"}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	ls, _ = s.lines(ws)
	if len(ls) != 3 || !ls[0].Done || ls[0].Amount != "1.2 kg" || !ls[1].Done || ls[2].Done || ls[2].Amount != "400 g" {
		t.Errorf("%+v", ls)
	}
	if n, _ := s.tick(ws+1, ls[0].Join(), false, "x"); n != 0 {
		t.Error("another household unticked a line")
	}
}

func TestMealsToList(t *testing.T) {
	s, ws, _ := home(t)
	r := s.a.DB.Int("SELECT id FROM recipes WHERE workspace_id=? AND name='Tomato pasta'", ws)
	if err := s.setMeal(ws, "2027-03-01", "dinner", "Tomato pasta", r, 6); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 { // everybody presses the button
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = s.listMeals(ws, "2027-03-01", "2027-03-07") }()
	}
	wg.Wait()
	find := func(key string) (l Line) {
		ls, _ := s.lines(ws)
		for _, x := range ls {
			if x.Key == key && !x.Done {
				l = x
			}
		}
		return
	}
	if l := find("pasta"); l.Amount != "600 g" {
		t.Error("scaled once", l)
	}
	if _, err := s.tick(ws, find("onion").Join(), true, "Ada"); err != nil {
		t.Fatal(err)
	}
	if err := s.setMeal(ws, "2027-03-01", "dinner", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	ls, _ := s.lines(ws)
	if len(ls) != 1 || ls[0].Key != "onion" {
		t.Error("only what is in the basket stays", ls)
	}
}

func (s *service) heard(user string) string {
	rs, _ := s.a.DB.All("SELECT n.title FROM notifications n JOIN users u ON u.id=n.user_id WHERE u.name=? ORDER BY n.id", user)
	out := []string{}
	for _, r := range rs {
		out = append(out, r.S("title"))
	}
	_, _ = s.a.DB.Run("DELETE FROM notifications")
	return strings.Join(out, "|")
}

func TestReminders(t *testing.T) {
	s, ws, p := home(t)
	if _, err := s.a.DB.Run("UPDATE house SET timezone='America/New_York' WHERE workspace_id=?", ws); err != nil {
		t.Fatal(err)
	}
	if s.house(ws).S("timezone") != "America/New_York" {
		if _, err := s.a.DB.Run("UPDATE house SET timezone='America/New_York' WHERE workspace_id=?", ws); err != nil {
			t.Fatal(err)
		}
	}
	ny, _ := time.LoadLocation("America/New_York")
	at := func(day, clock string) time.Time { return inZone(day, clock, ny) }
	d := "2027-03-03"
	s.put(t, "events", Row{"workspace_id": ws, "title": "Judo", "day": d, "start": "15:00", "remind": 60, "who": pack([]int64{p["Kit"]}), "lift": 1, "driver_id": p["Dan"], "pickup_id": p["Bo"]})
	s.put(t, "events", Row{"workspace_id": ws, "title": "Secret", "day": d, "start": "15:00", "remind": 60, "audience": "adults"})
	s.remind(at(d, "13:59"))
	if x := s.heard("Bo"); x != "" {
		t.Error("too early", x)
	}
	for range 3 {
		s.remind(at(d, "14:01"))
	}
	rs, _ := s.a.DB.All("SELECT recipient,subject,body FROM emails ORDER BY id")
	if len(rs) != 4 || !strings.Contains(rs[0].S("body")+rs[1].S("body")+rs[2].S("body"), "Drives: Dan") {
		t.Error("mail", rs)
	}
	got := map[string]string{}
	all, _ := s.a.DB.All("SELECT u.name,group_concat(n.title,'|') AS x FROM notifications n JOIN users u ON u.id=n.user_id GROUP BY u.id")
	for _, r := range all {
		got[r.S("name")] = r.S("x")
	}
	if got["Bo"] != "15:00 Judo|15:00 Secret" || got["Dan"] != "15:00 Judo" || got["Cleo"] != "" || got["Ada"] != "15:00 Secret" {
		t.Error("who hears what", got)
	}
	s.heard("")
	s.put(t, "events", Row{"workspace_id": ws, "title": "Late", "day": d, "start": "10:00", "remind": 60})
	s.remind(at(d, "13:00"))
	if x := s.heard("Bo"); x != "" {
		t.Error("much too late", x)
	}
	s.put(t, "events", Row{"workspace_id": ws, "title": "Bins", "day": "2027-03-05", "remind": 0})
	s.remind(at("2027-03-04", "18:05"))
	if x := s.heard("Ada"); x != "Tomorrow: Bins" {
		t.Error("evening before", x)
	}
	// Sunday: everybody gets their own view
	s.put(t, "events", Row{"workspace_id": ws, "title": "Gift hunt", "day": "2027-03-09", "audience": "adults", "remind": -1})
	s.a.DB.Exec("DELETE FROM emails")
	s.remind(at("2027-03-07", "18:10"))
	s.remind(at("2027-03-07", "18:20"))
	rs, _ = s.a.DB.All("SELECT recipient,body FROM emails WHERE subject='The week ahead'")
	if len(rs) != 4 {
		t.Error("look ahead", rs)
	}
	for _, r := range rs {
		adult := r.S("recipient") == "ada@x.test" || r.S("recipient") == "bo@x.test"
		if strings.Contains(r.S("body"), "Gift hunt") != adult {
			t.Error("look ahead of", r)
		}
	}
	if _, err := s.a.DB.Run("UPDATE people SET mail=0"); err != nil {
		t.Fatal(err)
	}
	n := s.a.DB.Int("SELECT COUNT(*) FROM emails")
	s.put(t, "todos", Row{"workspace_id": ws, "title": "Pay", "due": "2027-03-08", "person_id": p["Cleo"]})
	s.heard("")
	s.remind(at("2027-03-08", "08:01"))
	if x := s.heard("Cleo"); x != "Today: Pay" || s.a.DB.Int("SELECT COUNT(*) FROM emails") != n {
		t.Error("task", x)
	}
}

func TestCalendarFile(t *testing.T) {
	l, _ := time.LoadLocation("Europe/Berlin")
	ev := Row{"id": int64(7), "title": "Zoo; bring, \\ \"all\"\nBEGIN:VEVENT", "day": "2027-03-26", "start": "09:00", "stop": "10:00", "repeat": "weekly", "place": strings.Repeat("ü", 90), "note": "a\r\nb"}
	out := ics(Row{"name": "Kit"}, expand(ev, nil, "2027-03-20", "2027-04-05"), nil, l, time.Unix(0, 0))
	for _, want := range []string{"DTSTART:20270326T080000Z", "DTSTART:20270402T070000Z", `SUMMARY:Zoo\; bring\, \\ "all"\nBEGIN:VEVENT`, `DESCRIPTION:a\nb`} {
		if !strings.Contains(out, want) {
			t.Error("missing", want, "\n", out)
		}
	}
	if strings.Count(out, "\r\nBEGIN:VEVENT\r\n") != 2 {
		t.Error("a title opened an event")
	}
	for _, line := range strings.Split(out, "\r\n") {
		if len(line) > 75 || strings.ContainsAny(line, "\r\n") {
			t.Error("long line", line)
		}
	}
	if x := strings.ReplaceAll(out, "\r\n ", ""); !strings.Contains(x, "LOCATION:"+strings.Repeat("ü", 90)) {
		t.Error("folding broke a letter")
	}
	day := ics(Row{}, expand(Row{"id": int64(1), "title": "Camp", "day": "2026-12-30", "days": int64(4)}, nil, "2026-12-01", "2027-02-01"), nil, l, time.Now())
	if !strings.Contains(day, "DTSTART;VALUE=DATE:20261230") || !strings.Contains(day, "DTEND;VALUE=DATE:20270103") {
		t.Error(day)
	}
}

func TestRemovedPerson(t *testing.T) {
	s, ws, p := home(t)
	kit, cleo := p["Kit"], p["Cleo"]
	s.put(t, "events", Row{"workspace_id": ws, "title": "only Kit", "day": "2027-03-01", "who": pack([]int64{kit})})
	s.put(t, "events", Row{"workspace_id": ws, "title": "both", "day": "2027-03-01", "who": pack([]int64{cleo, kit})})
	s.put(t, "chores", Row{"workspace_id": ws, "title": "x", "rota": pack([]int64{cleo, kit}), "start": "2027-03-01", "since": "2027-03-01"})
	if err := s.dropPerson(ws, kit); err != nil {
		t.Fatal(err)
	}
	os, _ := s.occs(eye{ws, p["Ada"], "adult"}, "2027-03-01", "2027-03-01")
	if titles(os) != "both" || len(os[0].Who) != 1 {
		t.Error(os)
	}
	if ts, _ := s.choresOn(eye{ws, p["Ada"], "adult"}, "2027-03-01", "2027-03-02"); len(ts) != 2 || ts[1].Person != cleo {
		t.Error(ts)
	}
}
