package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseBuy(t *testing.T) {
	for in, want := range map[string]string{
		"1 1/2 cups of flour, sifted": "1.5|cup|flour", "½ onion": "0.5||onion", "1½ l milk": "1.5|l|milk", "2-3 carrots": "3||carrots", "2 x 400 g chopped tomatoes": "800|g|chopped tomatoes",
		"1,5 kg potatoes": "1.5|kg|potatoes", "400g pasta": "400|g|pasta", "a pinch of salt": "1|pinch|salt", "salt": "0||salt", "- 2 eggs": "2||eggs", "1 (400 g) can beans": "1|can|beans", "3 T soy sauce": "3|tbsp|soy sauce",
		"2 cloves": "2||cloves", "an apple": "1||apple", "1/0 egg": "0||1/0 egg", "": "0||", "7up": "7||up", "99999999999 g gold": "0|g|gold",
	} {
		b := parseBuy(in)
		if got := fmt.Sprintf("%v|%s|%s", b.Qty, b.Unit, b.Name); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
	if b := splitBuys("milk, 1,5 kg potatoes\n2 eggs; , bread"); len(b) != 4 || b[1].Qty != 1.5 {
		t.Error(b)
	}
}

func TestSingle(t *testing.T) {
	for in, want := range map[string]string{"Onions": "onion", "1 large": "1", "ripe Tomatoes": "tomato", "strawberries": "strawberry", "bay leaves": "bay leaf", "couscous": "couscous", "glass": "glass", "radishes": "radish", "Fresh": "fresh", "red peppers": "red pepper", "pies": "pie", "peas": "pea"} {
		if got := single(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func buy(id int64, line string, done int64) Row {
	b := parseBuy(line)
	return Row{"id": id, "qty": b.Qty, "unit": b.Unit, "name": b.Name, "key": single(b.Name), "done_at": done, "dish": ""}
}

func TestGroup(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"200 g flour", "0.9 kg flour"}, "flour 1.1 kg"},
		{[]string{"1 cup milk", "2 cups milk"}, "milk 3 cups"},
		{[]string{"1 cup milk", "250 ml milk"}, "milk 490 ml"},
		{[]string{"1 tbsp oil", "1 tsp oil"}, "oil 20 ml"},
		{[]string{"1/3 cup rice", "1/3 cup rice", "1/3 cup rice"}, "rice 1 cup"},
		{[]string{"½ onion", "2 onions"}, "onion 3"},
		{[]string{"1.25 cans beans"}, "beans 2 cans"},
		{[]string{"2 onions", "1 onion"}, "onions 3"},
		{[]string{"200 g rice", "1 cup rice"}, "rice 200 g;rice 1 cup"},
		{[]string{"1 lb beef", "100 g beef"}, "beef 554 g"},
		{[]string{"salt", "2 g salt"}, "salt 2 g +"},
		{[]string{"1 can beans", "2 cans beans"}, "beans 3 cans"},
		{[]string{"999.6 g sugar"}, "sugar 1 kg"},
		{[]string{"1 bunch parsley", "1 bunch parsley"}, "parsley 2 bunches"},
		{[]string{"0.1 g saffron"}, "saffron 0.1 g"},
	} {
		rs := []Row{}
		for i, l := range c.in {
			rs = append(rs, buy(int64(i+1), l, 0))
		}
		out, n := []string{}, 0
		for _, l := range group(rs) {
			s := l.Name + " " + l.Amount
			if l.Some && l.Amount != "" {
				s += " +"
			}
			out, n = append(out, s), n+len(l.IDs)
		}
		if g := strings.Join(out, ";"); g != c.want || n != len(rs) {
			t.Errorf("%v: %q, want %q (%d ids)", c.in, g, c.want, n)
		}
	}
	// flour in the basket stays apart from flour added later
	if ls := group([]Row{buy(1, "1 kg flour", 5), buy(2, "200 g flour", 0)}); len(ls) != 2 || ls[1].Amount != "200 g" {
		t.Error(ls)
	}
}

func TestAisle(t *testing.T) {
	for in, want := range map[string]string{"red onions": "Fruit and vegetables", "coconut milk": "Dry goods and tins", "whole milk": "Milk, eggs and cheese", "chopped tomatoes": "Fruit and vegetables", "toilet paper": "Home and care", "lego": "Anything else", "black pepper": "Dry goods and tins"} {
		if got := aisleOf(single(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func dayList(os []Occ) string {
	out := []string{}
	for _, o := range os {
		s := o.Day
		if o.Off {
			s += "x"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestExpand(t *testing.T) {
	ev := func(day, repeat, until string, days int64) Row {
		return Row{"id": int64(1), "day": day, "repeat": repeat, "until": until, "days": days, "driver_id": int64(3)}
	}
	for _, c := range []struct {
		ev             Row
		from, to, want string
	}{
		{ev("2027-01-05", "", "", 1), "2027-01-01", "2027-01-31", "2027-01-05"},
		{ev("2027-01-05", "", "", 5), "2027-01-08", "2027-01-20", "2027-01-05"},
		{ev("2027-01-05", "", "", 3), "2027-01-08", "2027-01-20", ""},
		{ev("2020-01-07", "weekly", "", 1), "2027-01-01", "2027-01-15", "2027-01-05 2027-01-12"},
		{ev("2027-01-05", "two_weeks", "2027-02-02", 1), "2027-01-01", "2027-03-31", "2027-01-05 2027-01-19 2027-02-02"},
		{ev("2027-01-31", "monthly", "", 1), "2027-01-01", "2027-06-01", "2027-01-31 2027-03-31 2027-05-31"},
		{ev("2024-02-29", "yearly", "", 1), "2025-01-01", "2029-01-01", "2028-02-29"},
		{ev("2027-01-05", "daily", "", 1), "2026-12-01", "2027-01-07", "2027-01-05 2027-01-06 2027-01-07"},
		{ev("bad", "daily", "", 1), "2026-12-01", "2027-01-07", ""},
		{ev("1950-01-01", "daily", "", 2), "2027-01-07", "2027-01-07", "2027-01-06 2027-01-07"},
	} {
		if got := dayList(expand(c.ev, nil, c.from, c.to)); got != c.want {
			t.Errorf("%v %s..%s: %q, want %q", c.ev, c.from, c.to, got, c.want)
		}
	}
	os := expand(ev("2027-01-05", "weekly", "", 1), map[string]Row{"2027-01-05": {"off": int64(1), "driver_id": int64(-1), "pickup_id": int64(-1)}, "2027-01-12": {"driver_id": int64(9), "pickup_id": int64(0)}}, "2027-01-01", "2027-01-15")
	if !os[0].Off || os[0].Driver != 3 || os[1].Driver != 9 || os[1].Pickup != 0 {
		t.Error(os)
	}
}

func TestOverlap(t *testing.T) {
	o := func(a, b string) Occ { return Occ{Day: "2027-01-01", Start: a, Stop: b} }
	if !overlap(o("09:00", "10:00"), o("09:30", "")) || overlap(o("09:00", "10:00"), o("10:00", "11:00")) || overlap(o("", ""), o("10:00", "")) || !overlap(o("23:30", ""), o("23:45", "")) {
		t.Error("overlap")
	}
}

func names(ts []Turn) string {
	b := ""
	for _, t := range ts {
		b += string("-abcdef"[t.Person])
	}
	return b
}

func TestTurns(t *testing.T) {
	home := func(int64, string) bool { return false }
	ch := Row{"id": int64(1), "start": "2027-01-04", "rota": ",1,2,3,", "weeks": int64(1)}
	if g := names(turns(ch, nil, home, "2027-01-04", "2027-01-12")); g != "abcabcabc" {
		t.Error("in turn", g)
	}
	// b is away for six days: the others take turns, b goes next on the first day back and owes nothing more
	away := func(p int64, d string) bool { return p == 2 && d >= "2027-01-05" && d <= "2027-01-10" }
	if g := names(turns(ch, nil, away, "2027-01-04", "2027-01-16")); strings.Count(g[7:], "b") > 3 || g[:7] != "acacaca" || strings.Contains(g, "bb") {
		t.Error("away", g)
	}
	if g := names(turns(ch, nil, func(int64, string) bool { return true }, "2027-01-04", "2027-01-05")); g != "--" {
		t.Error("nobody", g)
	}
	// c did the turn of b: b is next
	past := []Row{{"day": "2027-01-04", "person_id": int64(1)}, {"day": "2027-01-05", "person_id": int64(3)}}
	if g := names(turns(ch, past, home, "2027-01-06", "2027-01-09")); g[0] != 'b' || strings.Count(g, "c") != 0 && g[1] == 'c' {
		t.Error("swapped", g)
	}
	week := Row{"start": "2027-01-06", "rota": ",1,2,", "weeks": int64(2), "on_days": "05"}
	got := []string{}
	for _, x := range turns(week, nil, home, "2027-01-04", "2027-02-01") {
		got = append(got, x.Day)
	}
	if g := strings.Join(got, " "); g != "2027-01-09 2027-01-18 2027-01-23 2027-02-01" {
		t.Error("every second week", g)
	}
	// somebody new does not inherit old turns
	fresh := Row{"start": "2026-01-01", "since": "2027-01-04", "rota": ",1,4,"}
	if g := names(turns(fresh, []Row{{"day": "2027-01-03", "person_id": int64(1)}}, home, "2027-01-04", "2027-01-08")); g != "dadad" {
		t.Error("new member", g)
	}
	// over a long time with absences nobody is far ahead
	count, r := map[int64]int{}, func(p int64, d string) bool { return (int(p)*7+daysBetween("2027-01-01", d))%11 < 3 }
	for _, x := range turns(ch, nil, r, "2027-01-04", "2027-12-31") {
		count[x.Person]++
	}
	if count[0] > 60 || max(count[1], count[2], count[3])-min(count[1], count[2], count[3]) > 6 {
		t.Error("fair", count)
	}
}

func TestDays(t *testing.T) {
	if monday("2027-01-03") != "2026-12-28" || monday("2027-01-04") != "2027-01-04" || addDays("2026-12-31", 1) != "2027-01-01" || daysBetween("2027-03-27", "2027-03-29") != 2 {
		t.Error("days")
	}
	for in, want := range map[string]string{"8:05": "08:05", "23:59": "23:59", "24:00": "", "8:5": "", "x": "", "-1:00": ""} {
		if got, _ := clockTime(in); got != want {
			t.Error(in, got)
		}
	}
}
