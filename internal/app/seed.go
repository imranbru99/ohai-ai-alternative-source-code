package app

import (
	"strings"
	"time"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

var firstRecipes = []Row{
	{"name": "Tomato pasta", "servings": 4, "minutes": 25, "ingredients": "400 g pasta\n2 cans chopped tomatoes\n1 onion\n2 cloves garlic\n2 tbsp olive oil\n60 g parmesan\nsalt", "steps": "Chop the onion and the garlic and fry them in the oil.\nAdd the tomatoes and let the sauce cook for 15 minutes.\nCook the pasta, mix and serve with parmesan."},
	{"name": "Vegetable curry with rice", "servings": 4, "minutes": 40, "ingredients": "300 g rice\n1 can coconut milk\n3 carrots\n1 red pepper\n1 onion\n1 tbsp curry powder\n200 g spinach\n1 tbsp olive oil", "steps": "Fry the onion and the curry powder in the oil.\nAdd the carrots, the pepper and the coconut milk and cook for 20 minutes.\nStir in the spinach. Serve with rice."},
	{"name": "Pancakes", "servings": 4, "minutes": 30, "ingredients": "300 g flour\n600 ml milk\n4 eggs\n50 g butter\n1 pinch salt\n4 apples", "steps": "Whisk flour, milk, eggs and salt.\nRest for 10 minutes, then bake in butter.\nServe with grated apples."},
	{"name": "Baked salmon and potatoes", "servings": 4, "minutes": 45, "ingredients": "1 kg potatoes\n600 g salmon\n1 cucumber\n250 g yoghurt\n1 lemon\n3 tbsp olive oil\n1 bunch dill", "steps": "Cut the potatoes, turn them in oil and bake them for 40 minutes at 200 °C.\nAdd the salmon after 25 minutes.\nMix yoghurt, cucumber, dill and lemon."},
	{"name": "Lentil soup", "servings": 6, "minutes": 40, "ingredients": "300 g lentils\n3 carrots\n2 potatoes\n1 onion\n1 l vegetable stock\n1 tbsp vinegar\n6 slices bread", "steps": "Chop the vegetables and fry them for a few minutes.\nAdd the lentils and the stock and cook for 30 minutes.\nSeason with vinegar and serve with bread."},
}

func (s *service) seedRecipes(ws, owner int64) (map[string]int64, error) {
	out := map[string]int64{}
	for _, r := range firstRecipes {
		x := Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now()}
		for k, v := range r {
			x[k] = v
		}
		id, err := s.a.DB.Insert("recipes", x)
		if err != nil {
			return nil, err
		}
		out[r.S("name")] = id
	}
	return out, nil
}

func (s *service) starter(ws, owner int64) error {
	u, err := s.a.DB.One("SELECT name FROM users WHERE id=?", owner)
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(strings.TrimSpace(u.S("name")), " ")
	if _, err := s.addPerson(ws, platform.Trunc(40, first), "adult", owner); err != nil {
		return err
	}
	_, err = s.seedRecipes(ws, owner)
	return err
}

const demoLetter = `Willow Primary School

Dear parents of class 3b,

On %s our class trip to the science museum takes place. We meet at 8.15 am at the school gate and are back at 3 pm.

Please bring:
- a packed lunch
- a rain jacket and sturdy shoes

Please return the consent form by %s. The trip costs 12.50 euros.

Parents' evening
Date: %s
Time: 19:00 to 20:30
Place: Main hall

The date of the summer concert is to be confirmed.

Kind regards
Ms Okafor`

// Seed adds sample records for the demo.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a: a, mail: a.MailPrivate}
	_, _ = a.DB.Run("UPDATE workspaces SET name='The Harbour Street house' WHERE id=?", ws)
	h := s.house(ws)
	now := today(h)
	if _, err := a.DB.Run("UPDATE house SET points=1 WHERE workspace_id=?", ws); err != nil {
		return err
	}
	user := func(mail string) int64 { return a.DB.Int("SELECT id FROM users WHERE email=?", mail+"@demo.test") }
	p := map[string]int64{}
	for _, x := range []struct {
		name, kind string
		user       int64
	}{{"Olivia", "adult", owner}, {"Mahin", "adult", user("manager")}, {"Elena", "child", user("editor")}, {"Leo", "child", 0}, {"Mia", "child", 0}, {"Grandpa Victor", "helper", user("viewer")}} {
		id, err := s.addPerson(ws, x.name, x.kind, x.user)
		if err != nil {
			return err
		}
		p[x.name] = id
	}
	who := func(ns ...string) string {
		out := []int64{}
		for _, n := range ns {
			out = append(out, p[n])
		}
		return pack(out)
	}
	mon := monday(now)
	if t, _ := parseDay(now); t.Weekday() == time.Sunday {
		mon = addDays(mon, 7)
	}
	d := func(n int) string { return addDays(mon, n) }
	for _, e := range []Row{
		{"title": "Swimming lesson", "place": "Harbour pool", "day": addDays(d(1), -56), "start": "15:30", "stop": "16:30", "repeat": "weekly", "who": who("Mia"), "lift": 1, "driver_id": p["Mahin"], "pickup_id": p["Olivia"], "bring": "Swimsuit\nTowel\nGoggles", "audience": "family"},
		{"title": "Football", "place": "North field", "day": addDays(d(2), -56), "start": "17:00", "stop": "18:30", "repeat": "weekly", "who": who("Leo"), "lift": 1, "driver_id": p["Grandpa Victor"], "bring": "Water bottle\nShin pads", "audience": "family"},
		{"title": "Piano", "place": "Mrs Lind", "day": addDays(d(3), -56), "start": "16:00", "stop": "16:45", "repeat": "weekly", "who": who("Elena"), "audience": "family"},
		{"title": "Dentist", "place": "Dr Adeyemi", "day": d(3), "start": "14:20", "stop": "15:00", "who": who("Leo", "Olivia"), "audience": "family"},
		{"title": "Late shift", "day": addDays(d(3), -56), "start": "14:00", "stop": "21:00", "repeat": "two_weeks", "who": who("Mahin"), "audience": "family"},
		{"title": "Bin collection", "day": addDays(d(4), -56), "repeat": "weekly", "audience": "family", "remind": 0},
		{"title": "Lunch at Grandpa’s", "place": "Mill Lane 4", "day": d(6), "start": "12:30", "stop": "15:00", "audience": "everyone"},
		{"title": "Birthday present for Mia", "day": d(5), "start": "10:00", "who": who("Olivia"), "audience": "adults", "note": "The red bicycle is reserved until Saturday."},
		{"title": "Vet with the cat", "place": "Dr Moor", "day": now, "start": "16:30", "stop": "17:15", "who": who("Leo"), "lift": 1, "driver_id": p["Olivia"], "pickup_id": p["Olivia"], "bring": "Cat basket\nVaccination card"},
		{"title": "Judo trial lesson", "place": "Mill Street gym", "day": addDays(now, 1), "start": "14:00", "stop": "15:30", "who": who("Mia", "Leo"), "lift": 1, "pickup_id": p["Mahin"], "bring": "Tracksuit"},
		{"title": "Sleepover at Sam’s", "day": d(4), "days": 2, "who": who("Elena"), "audience": "family", "bring": "Sleeping bag"},
	} {
		e["workspace_id"], e["created_by"], e["created_at"] = ws, owner, platform.Now()
		if _, err := a.DB.Insert("events", e); err != nil {
			return err
		}
	}
	rec, err := s.seedRecipes(ws, owner)
	if err != nil {
		return err
	}
	for i, n := range []string{"Tomato pasta", "Vegetable curry with rice", "Lentil soup", "Baked salmon and potatoes", "Pancakes", "Pizza with friends"} {
		if _, err := a.DB.Insert("meals", Row{"workspace_id": ws, "day": d(i), "slot": "dinner", "title": n, "recipe_id": rec[n], "servings": 5}); err != nil {
			return err
		}
	}
	if _, err := s.listMeals(ws, mon, d(6)); err != nil {
		return err
	}
	if err := s.addBuys(ws, "Olivia", splitBuys("2 l milk, 1 pack toilet paper, 6 apples, cat food")); err != nil {
		return err
	}
	if _, err := a.DB.Run("UPDATE buys SET done_at=?,done_by='Mahin' WHERE workspace_id=? AND key IN('rice','lentil')", platform.Now(), ws); err != nil {
		return err
	}
	for _, c := range []Row{
		{"title": "Set the table", "rota": who("Elena", "Leo", "Mia")},
		{"title": "Empty the dishwasher", "rota": who("Mahin", "Elena", "Leo", "Olivia"), "points": 2},
		{"title": "Feed the cat", "rota": who("Leo", "Mia"), "audience": "everyone", "note": "One cup in the evening. She will say that it was not enough."},
		{"title": "Take out the bins", "rota": who("Mahin", "Elena"), "on_days": "3", "points": 3},
	} {
		c["workspace_id"], c["created_at"], c["start"], c["since"] = ws, platform.Now(), addDays(now, -12), addDays(now, -12)
		if _, err := a.DB.Insert("chores", c); err != nil {
			return err
		}
	}
	if err := s.settle(ws, now); err != nil {
		return err
	}
	if _, err := a.DB.Run("UPDATE chore_turns SET done_at=?,done_by='Olivia',points=(SELECT points FROM chores WHERE id=chore_id) WHERE workspace_id=? AND (chore_id+CAST(substr(day,9,2) AS INTEGER))%7>0", platform.Now(), ws); err != nil {
		return err
	}
	for _, t := range []Row{{"title": "Pay the swimming course", "person_id": p["Mahin"], "due": addDays(now, 1), "audience": "adults"}, {"title": "Find the library card", "person_id": p["Elena"], "due": addDays(now, 3)}, {"title": "Give Grandpa the spare key", "person_id": p["Grandpa Victor"]}} {
		t["workspace_id"], t["created_at"] = ws, platform.Now()
		if _, err := a.DB.Insert("todos", t); err != nil {
			return err
		}
	}
	for _, n := range [][2]string{{"In an emergency", "Call the emergency number of the country first, then Olivia, then Mahin. The numbers are on the inside of the kitchen cupboard."}, {"Bedtime", "Mia at half past seven, Leo at eight. One story each. Elena reads until nine."}, {"Food", "Leo does not eat nuts. The cat pretends that she has not been fed."}} {
		if _, err := a.DB.Insert("house_notes", Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now(), "name": n[0], "text": n[1]}); err != nil {
			return err
		}
	}
	long := func(n int) string { t, _ := parseDay(d(n)); return t.Format("Monday 2 January") }
	text := strings.Replace(strings.Replace(strings.Replace(demoLetter, "%s", long(11), 1), "%s", long(7), 1), "%s", long(9), 1)
	id, err := a.DB.Insert("letters", Row{"workspace_id": ws, "subject": "Letter from Mia’s school", "sender": "Pasted by Olivia", "text": text, "day": now, "status": "reading", "created_at": platform.Now()})
	if err != nil {
		return err
	}
	l, err := a.Record("letters", ws, id)
	if err != nil {
		return err
	}
	return s.store(l, readLetter(l.S("subject"), text, mustDay(now), false), "rules", "")
}

func mustDay(s string) time.Time { t, _ := parseDay(s); return t }
