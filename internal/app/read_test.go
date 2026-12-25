package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time { t, _ := time.Parse(dayForm, s); return t }

func brief(r Reading) string {
	out := []string{}
	for _, i := range r.Items {
		s := i.Kind + " " + i.Title + " " + i.Day
		if i.Last != "" && i.Last != i.Day {
			s += ".." + i.Last
		}
		if i.Start != "" {
			s += " " + i.Start
		}
		if i.Stop != "" {
			s += "-" + i.Stop
		}
		if i.Place != "" {
			s += " @" + i.Place
		}
		if i.Repeat != "" {
			s += " " + i.Repeat
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func TestLetter(t *testing.T) {
	const letter = `Willow Primary School
18 December 2026

Dear parents,

On Friday, 8 January our class trip to the science museum takes place. We meet at 8.15 am at the school gate and are back at 3 pm.

Please bring:
- a packed lunch
- a rain jacket and sturdy shoes

Please return the consent form by 4 January. The trip costs 12.50 euros.

Parents' evening
Date: Wednesday 13 January
Time: 19:00 to 20:30
Place: Main hall

The Christmas holidays are from 21 December to 3 January.
The date of the summer concert is to be confirmed.

Kind regards
Ms Okafor`
	r := readLetter("Class 3b", letter, day("2026-12-20"), false)
	want := `date Class trip to the science museum 2027-01-08 08:15-15:00 @School gate
bring Packed lunch 2027-01-08
bring Rain jacket 2027-01-08
bring Sturdy shoes 2027-01-08
task Please return the consent form by 4 January 2027-01-04
date Parents' evening 2027-01-13 19:00-20:30 @Main hall
date Christmas holidays 2026-12-21..2027-01-03`
	if got := brief(r); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if r.Written != "2026-12-18" || len(r.Unsure) != 1 || !strings.Contains(r.Unsure[0], "summer concert") {
		t.Error(r.Written, r.Unsure)
	}
}

func TestDates(t *testing.T) {
	for _, c := range []struct{ text, ref, want string }{
		{"on 9 January", "2026-12-20", "2027-01-09"},
		{"on 31 December", "2026-12-31", "2026-12-31"},
		{"on 1 January", "2026-12-31", "2027-01-01"},
		{"on 18 December", "2027-01-05", "2026-12-18 past"},
		{"on Friday 18 December", "2027-01-05", "2026-12-18 past"},
		{"on Saturday 18 December", "2027-01-05", "2027-12-18"},
		{"on March 3rd", "2027-01-05", "2027-03-03"},
		{"on March 3, 2028", "2027-01-05", "2028-03-03"},
		{"the 29th of February", "2027-01-05", "2028-02-29"},
		{"on 31 April", "2027-01-05", ""},
		{"from 3 to 7 March", "2027-01-05", "2027-03-03..2027-03-07"},
		{"30 March - 3 April", "2027-01-05", "2027-03-30..2027-04-03"},
		{"22 December to 5 January", "2026-12-01", "2026-12-22..2027-01-05"},
		{"by 12/03/2027", "2027-01-05", "2027-03-12 hint"},
		{"by 25/12", "2026-12-01", "2026-12-25"},
		{"Fr 12.03.", "2027-01-05", ""},
		{"on 12.03.2027", "2027-01-05", "2027-03-12"},
		{"tomorrow", "2026-12-31", "2027-01-01"},
		{"every Tuesday", "2026-12-20", "2026-12-22"},
		{"next Tuesday", "2026-12-20", "2026-12-22 hint"},
		{"on Monday 9 January", "2026-12-20", "2027-01-09 hint"},
		{"2027-02-30", "2026-12-20", ""},
		{"it costs 3.50 or 1/2", "2026-12-20", ""},
		{"we sat in the sun", "2026-12-20", ""},
	} {
		got := []string{}
		for _, f := range findDates(c.text, day(c.ref), false) {
			s := f.day
			if f.last != f.day {
				s += ".." + f.last
			}
			if f.past {
				s += " past"
			}
			if f.hint != "" {
				s += " hint"
			}
			got = append(got, s)
		}
		if g := strings.Join(got, ","); g != c.want {
			t.Errorf("%q on %s: got %q, want %q", c.text, c.ref, g, c.want)
		}
	}
	if f := findDates("by 04/03/2027", day("2027-01-01"), true); f[0].day != "2027-04-03" {
		t.Error("month first", f)
	}
}

func TestTimes(t *testing.T) {
	for in, want := range map[string]string{
		"at 3 pm": "15:00", "from 2 to 4 pm": "14:00-16:00", "11 to 1 pm": "11:00-13:00", "9-11.30am": "09:00-11:30", "at 8.15": "08:15", "8:30 to 15:00": "08:30-15:00", "at noon": "12:00", "12 am": "00:00",
		"4.50 euros": "", "costs £3.50": "", "€ 7.20": "", "25:00": "", "10:75": "", "class 3 to 4": "", "at 7 o'clock": "07:00", "from 9 to 12": "09:00-12:00", "about 1.5 km": "", "5 pm, back at 6.30 pm": "17:00,18:30",
	} {
		got := []string{}
		for _, m := range findTimes(in, nil) {
			s := m.start
			if m.stop != "" {
				s += "-" + m.stop
			}
			got = append(got, s)
		}
		if g := strings.Join(got, ","); g != want {
			t.Errorf("%q: got %q, want %q", in, g, want)
		}
	}
}

func TestLetterShapes(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"Football training is every Thursday at 17:00.", "date Football training 2026-12-24 17:00 weekly"},
		{"Sports day: 12 June. Please wear a red T-shirt and a cap.", "date Sports day 2027-06-12\nbring Red T-shirt 2027-06-12\nbring Cap 2027-06-12"},
		{"School is closed on 1 February.", "date School is closed 2027-02-01"},
		{"Please pay 15 euros by 8 January.", "task Please pay 15 euros by 8 January 2027-01-08"},
		{"Please confirm your place at the parents' evening on 14 January.", "task Please confirm your place at the parents' evening on 14 January \ndate Parents' evening 2027-01-14"},
		{"We hope you are well.", ""},
	} {
		if got := brief(readLetter("", c.text, day("2026-12-20"), false)); got != c.want {
			t.Errorf("%q: got\n%s\nwant\n%s", c.text, got, c.want)
		}
	}
	huge := strings.Repeat("Bring a hat on 3 March at 9:00 and 1/2 to 5 pm. ", 420)
	at := time.Now()
	if r := readLetter("", huge, day("2026-12-20"), false); len(r.Items) > 40 || time.Since(at) > 3*time.Second {
		t.Error("limits", len(r.Items), time.Since(at))
	}
	for _, x := range []string{"", ".", "\x00\xff\xfe 3 \xffMarch", "12.12.", "3–", "–:.", "Bring:", strings.Repeat("(", 3000), "𝟛 March ٣:٣٠"} {
		_ = fmt.Sprint(readLetter(x, x, day("2026-12-20"), false))
	}
}

func FuzzLetter(f *testing.F) {
	f.Add("Trip on 3 March at 9.15 am. Bring a hat.")
	f.Fuzz(func(t *testing.T, s string) {
		for _, i := range readLetter("x", s, day("2026-12-20"), false).Items {
			if i.Day != "" {
				if _, ok := parseDay(i.Day); !ok {
					t.Error(i)
				}
			}
			if i.Stop != "" && i.Stop <= i.Start {
				t.Error("ends before it starts", i)
			}
		}
	})
}
