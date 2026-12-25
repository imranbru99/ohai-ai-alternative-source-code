package app

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"
)

// Item is one thing found in a letter. It counts only after an adult adds it.
type Item struct {
	Kind        string // date, bring or task
	Title       string
	Day, Last   string
	Start, Stop string
	Place       string
	Repeat      string
	Quote       string // the sentence it came from
	Hint        string // what to check
}

// Reading is everything found in a letter.
type Reading struct {
	Items   []Item
	Unsure  []string // sentences a person has to read
	Written string   // date in the head of the letter
}

const monthNames = `jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?`
const weekdayNames = `mon(?:day)?|tue(?:s|sday)?|wed(?:s|nesday)?|thu(?:r|rs|rsday)?|fri(?:day)?|sat(?:urday)?|sun(?:day)?`
const wd = `(?:\b(` + weekdayNames + `)\b\.?,?\s+(?:the\s+)?)?`
const nth = `(?:st|nd|rd|th)?`

var (
	dayMonth   = regexp.MustCompile(`(?i)` + wd + `\b(\d{1,2})` + nth + `(?:\s*(?:-|–|to|until|and)\s*(\d{1,2})` + nth + `)?\s+(?:of\s+)?(` + monthNames + `)\b\.?(?:,?\s+(\d{4})\b)?`)
	monthDay   = regexp.MustCompile(`(?i)` + wd + `\b(` + monthNames + `)\.?\s+(\d{1,2})` + nth + `\b(?:\s*(?:-|–|to|until)\s*(\d{1,2})` + nth + `\b)?(?:,?\s+(\d{4})\b)?`)
	isoDay     = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	numericDay = regexp.MustCompile(`(?i)` + wd + `\b(\d{1,2})([./])(\d{1,2})(?:[./](\d{4}|\d{2})\b)?`)
	nearDay    = regexp.MustCompile(`(?i)\b(the day after tomorrow|today|tonight|tomorrow|(?:(?:this|next|every|each)\s+)?(?:` + weekdayNames + `)s?)\b`)
	before     = regexp.MustCompile(`(?i)\b(?:on|by|until|from|to|before|till|date:?|when:?|due)\s*$`)
	clock      = `(\d{1,2})(?:([:.])(\d{2}))?\s*(am\b|pm\b|a\.m\.?|p\.m\.?|o['’]?clock)?`
	timeRange  = regexp.MustCompile(`(?i)\b` + clock + `\s*(?:-|–|to|until|till)\s*` + clock)
	timeOne    = regexp.MustCompile(`(?i)\b(?:` + clock + `|(noon|midday))`)
	timeBefore = regexp.MustCompile(`(?i)(?:\b(?:at|from|by|until|till|to|around|before|after|time:?|starts?|ends?|begins?|leave|leaves|leaving|back)|@|-|–)\s*$`)
	timeAfter  = regexp.MustCompile(`(?i)^\s*(?:€|£|\$|%|eur|euros?|pounds?|dollars?|usd|gbp|km|kg|cm|m\b|miles?|litres?|percent|years?|weeks?|days?|children|pupils|minutes|hours)`)
	joins      = regexp.MustCompile(`(?i)^\s*(?:-|–|to|until|till)\s*$`)
	deadline   = regexp.MustCompile(`(?i)\b(?:by|before|until|till|deadline|latest|no later than|due|closes?)\b`)
	taskWords  = regexp.MustCompile(`(?i)\b(?:return|sign up|signed|sign|pay|reply|respond|register|enrol|hand in|send (?:back|in|us)|fill (?:in|out)|complete|let us know|let me know|confirm|rsvp|order|transfer|(?:bring|give) (?:\w+ ){0,3}back|deadline|permission slip|consent form)\b`)
	bringWords = regexp.MustCompile(`(?i)\b(?:please bring|bring along|bring|pack|wear|take along|should have|must have|will need|needs|need|don['’]?t forget|remember)\b\s*(?:to\s+(?:bring|wear|pack)\s+)?(?:along\s+)?(?:the following\s*)?:?`)
	vagueWords = regexp.MustCompile(`(?i)\b(?:week \d+|end of (?:the )?(?:term|month|year)|tbc|tba|to be confirmed|will follow|half[- ]term|after easter|before christmas|after the holidays|before the holidays|usual time|beginning of (?:` + monthNames + `))\b`)
	hintOfDate = regexp.MustCompile(`(?i)\b(?:` + monthNames + `|` + weekdayNames + `)\b.*\d|\d.*\b(?:` + monthNames + `)\b|\b\d{1,2}\.\d{1,2}\.`)
	eventWords = `trip|outing|excursion|visit|parents['’]? evening|parent evening|evening|assembly|concert|play|show|performance|sports day|photo day|photographer|picture day|party|fair|fete|festival|market|meeting|workshop|swimming|practice|training|match|game|tournament|lesson|course|test|exam|vaccination|check-?up|appointment|open day|holidays?|closure|day off|inset day|camp|disco|celebration|parade|ceremony|rehearsal|recital|sleepover|picnic|bake sale|book week|project week|first day|last day|dress[- ]up day|costume day`
	eventRe    = regexp.MustCompile(`(?i)\b((?:[\w'’-]+\s+){0,3}(?:` + eventWords + `)\b(?:\s+(?:to|of|with|for)\s+(?:the\s+|our\s+|a\s+)?(?:[\w'’-]+)(?:\s+(?:museum|zoo|farm|park|theatre|theater|castle|lake|sea|pool|hall|centre|center|library|station|class|school|year|club|town)\b)?)?)`)
	eventWord  = regexp.MustCompile(`(?i)\b(?:` + eventWords + `)\b`)
	placeLabel = regexp.MustCompile(`(?i)\b(?:place|where|venue|location|meeting point)\s*:\s*([^.;\n]{2,80})`)
	placeRe    = regexp.MustCompile(`(?i)\b(?:in|at|outside)\s+(?:the\s+|our\s+)?((?:[\w'’-]+\s+){0,2}(?:hall|gym|gymnasium|library|pool|museum|playground|canteen|cafeteria|classroom|theatre|theater|church|station|stadium|entrance|gate|room \w+|club ?house|centre|center|zoo|park|surgery|clinic))\b`)
	labelStart = regexp.MustCompile(`(?i)^\s*(?:date|when|day|time|start|event|what|dates?)\s*:\s*`)
	loose      = regexp.MustCompile(`(?i)^(?:(?:on|at|from|by|until|the|our|a|an|and|this|next|dear|please|there (?:will be|is)|we (?:are going|are planning|will have|have|invite you to)|it is|is|will be|takes? place|will take place|to|for|in|your|you are invited to|starts?|-|–|:|,)\s+)+`)
	looseEnd   = regexp.MustCompile(`(?i)(?:[\s,:;–-]+(?:on|at|from|by|until|the|a|an|and|is|will be|takes? place|will take place|to|in|starts?|of|between|begins?|latest)?)+$`)
)

var smallWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("at the our for to of on a an your is are will be have has this next in and with by from their its there") {
		smallWords[w] = true
	}
}

type span struct{ a, b int }

type found struct {
	span
	day, last, start, stop, repeat, hint string
	past, weekly                         bool
}

func monthOf(s string) time.Month {
	return time.Month(strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(s[:3]))/3 + 1)
}

func weekdayOf(s string) time.Weekday {
	return time.Weekday(strings.Index("sunmontuewedthufrisat", strings.ToLower(s[:3])) / 3)
}

func realDay(y int, m time.Month, d int) (time.Time, bool) {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return t, t.Day() == d && t.Month() == m
}

// yearFor adds the year a writer left out. The next such day counts, unless the day passed within the last
// eight weeks: a letter of 5 January that mentions 18 December looks back. A weekday decides in doubt.
func yearFor(d int, m time.Month, week string, ref time.Time) (day time.Time, past bool, hint string, ok bool) {
	var next, back time.Time
	for y := ref.Year() - 1; y <= ref.Year()+4; y++ {
		t, real := realDay(y, m, d)
		if !real {
			continue
		}
		if t.Before(ref) {
			back = t
		} else if next.IsZero() {
			next = t
		}
	}
	if next.IsZero() {
		return
	}
	day, ok = next, true
	recent := !back.IsZero() && ref.Sub(back) <= 56*24*time.Hour
	if recent {
		day, past = back, true
	}
	if week != "" {
		w := weekdayOf(week)
		switch {
		case day.Weekday() == w:
		case recent && next.Weekday() == w:
			day, past = next, false
		default:
			hint = fmt.Sprintf("%s is a %s, but the letter says %s. Check the date.", day.Format("2 January 2006"), day.Weekday(), w)
		}
	}
	return
}

func findDates(s string, ref time.Time, monthFirst bool) []found {
	fs, used := []found{}, []span{}
	taken := func(a, b int) bool {
		return slices.ContainsFunc(used, func(u span) bool { return a < u.b && u.a < b })
	}
	at := func(m []int, i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	num := func(x string) int { n, _ := strconv.Atoi(x); return n }
	put := func(m []int, week string, d, d2 int, mon time.Month, year string, hint string) {
		if taken(m[0], m[1]) || mon < 1 || mon > 12 || d < 1 {
			return
		}
		f := found{span: span{m[0], m[1]}, hint: hint}
		var t time.Time
		var ok bool
		if y := num(year); y > 0 {
			if y < 100 {
				y += 2000
			}
			if t, ok = realDay(y, mon, d); ok && week != "" && t.Weekday() != weekdayOf(week) {
				f.hint = fmt.Sprintf("%s is a %s, but the letter says %s. Check the date.", t.Format("2 January 2006"), t.Weekday(), weekdayOf(week))
			}
			f.past = ok && t.Before(ref)
		} else {
			var h string
			if t, f.past, h, ok = yearFor(d, mon, week, ref); h != "" {
				f.hint = h
			}
		}
		if !ok {
			return
		}
		f.day, f.last = t.Format(dayForm), t.Format(dayForm)
		if d2 > d {
			if e, ok := realDay(t.Year(), mon, d2); ok {
				f.last = e.Format(dayForm)
			}
		}
		fs, used = append(fs, f), append(used, f.span)
	}
	for _, m := range isoDay.FindAllStringSubmatchIndex(s, -1) {
		put(m, "", num(at(m, 3)), 0, time.Month(num(at(m, 2))), at(m, 1), "")
	}
	for _, m := range dayMonth.FindAllStringSubmatchIndex(s, -1) {
		put(m, at(m, 1), num(at(m, 2)), num(at(m, 3)), monthOf(at(m, 4)), at(m, 5), "")
	}
	for _, m := range monthDay.FindAllStringSubmatchIndex(s, -1) {
		put(m, at(m, 1), num(at(m, 3)), num(at(m, 4)), monthOf(at(m, 2)), at(m, 5), "")
	}
	for _, m := range numericDay.FindAllStringSubmatchIndex(s, -1) {
		d, mo, year, week := num(at(m, 2)), num(at(m, 4)), at(m, 5), at(m, 1)
		dotted := at(m, 3) == "." && strings.HasPrefix(s[m[1]:], ".")
		if year == "" && week == "" && !dotted && (at(m, 3) == "." || !before.MatchString(s[:m[0]])) {
			continue // 3.30 is a time, 1/2 is an amount
		}
		if year == "" && week == "" && dotted && !before.MatchString(s[:m[0]]) && strings.TrimSpace(s[:m[0]]) != "" {
			continue
		}
		if monthFirst && at(m, 3) == "/" {
			d, mo = mo, d
		}
		hint := ""
		if mo > 12 && d <= 12 {
			d, mo = mo, d
		} else if d <= 12 && mo <= 12 && d != mo && at(m, 3) == "/" {
			hint = fmt.Sprintf("Read as %d %s. It could also mean %d %s.", d, time.Month(mo), mo, time.Month(d))
		}
		if dotted {
			m[1]++
		}
		put(m, week, d, 0, time.Month(mo), year, hint)
	}
	for _, m := range nearDay.FindAllStringSubmatchIndex(s, -1) {
		if taken(m[0], m[1]) {
			continue
		}
		w := strings.ToLower(at(m, 1))
		f := found{span: span{m[0], m[1]}}
		t := ref
		switch w {
		case "today", "tonight":
		case "tomorrow":
			t = ref.AddDate(0, 0, 1)
		case "the day after tomorrow":
			t = ref.AddDate(0, 0, 2)
		default:
			p := strings.Fields(w)
			name := p[len(p)-1]
			if len(p) == 1 && len(name) < 6 { // “sat”, “sun” and “wed” alone are too short to be sure
				continue
			}
			f.weekly = len(p) == 2 && (p[0] == "every" || p[0] == "each") || len(p) == 1 && strings.HasSuffix(name, "days")
			n := (int(weekdayOf(name)) - int(ref.Weekday()) + 7) % 7
			if n == 0 {
				n = 7
			}
			t = ref.AddDate(0, 0, n)
			if f.weekly {
				f.repeat = "weekly"
			} else if len(p) == 2 && p[0] == "next" {
				f.hint = fmt.Sprintf("“Next %s” can also mean %s.", weekdayOf(name), t.AddDate(0, 0, 7).Format("2 January"))
			} else {
				f.hint = "Only a weekday is given. Check the date."
			}
		}
		f.day, f.last = t.Format(dayForm), t.Format(dayForm)
		fs, used = append(fs, f), append(used, f.span)
	}
	slices.SortFunc(fs, func(a, b found) int { return a.a - b.a })
	// “30 March to 3 April” is one range
	for i := 0; i+1 < len(fs); i++ {
		if a, b := fs[i], fs[i+1]; joins.MatchString(s[a.b:b.a]) && a.repeat == "" {
			if b.day < a.day { // 22 December to 5 January
				t, _ := parseDay(b.day)
				if n, ok := realDay(t.Year()+1, t.Month(), t.Day()); ok {
					b.day = n.Format(dayForm)
				}
			}
			if n := daysBetween(a.day, b.day); n > 0 && n < 60 {
				fs[i].last, fs[i].b = b.day, b.b
				fs = slices.Delete(fs, i+1, i+2)
			}
		}
	}
	return fs
}

type moment struct {
	span
	start, stop string
}

func hour(h, m, half string) (int, int, bool) {
	x, _ := strconv.Atoi(h)
	y, _ := strconv.Atoi(m)
	half = strings.ToLower(half)
	if strings.HasPrefix(half, "p") && x < 12 {
		x += 12
	} else if strings.HasPrefix(half, "a") && x == 12 {
		x = 0
	}
	return x, y, x < 24 && y < 60
}

func findTimes(s string, dates []found) []moment {
	out := []moment{}
	blocked := func(a, b int) bool {
		return slices.ContainsFunc(dates, func(f found) bool { return a < f.b && f.a < b }) || slices.ContainsFunc(out, func(m moment) bool { return a < m.b && m.a < b }) ||
			a > 0 && strings.ContainsAny(s[a-1:a], "€£$/#") || a > 1 && strings.HasSuffix(strings.TrimRight(s[:a], " "), "€") || timeAfter.MatchString(s[b:])
	}
	at := func(m []int, i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	for _, m := range timeRange.FindAllStringSubmatchIndex(s, -1) {
		h1, m1, half1, h2, m2, half2 := at(m, 1), at(m, 3), at(m, 4), at(m, 5), at(m, 7), at(m, 8)
		if blocked(m[0], m[1]) || m1+half1+m2+half2 == "" && !strings.HasSuffix(strings.ToLower(strings.TrimRight(s[:m[0]], " ")), "from") {
			continue
		}
		if half1 == "" && half2 != "" { // 2 to 4 pm, 11 to 1 pm
			a, _ := strconv.Atoi(h1)
			b, _ := strconv.Atoi(h2)
			if half1 = half2; a%12 > b%12 && strings.HasPrefix(strings.ToLower(half2), "p") {
				half1 = "am"
			}
			if a > 12 {
				half1 = ""
			}
		}
		a, b, ok := hour(h1, m1, half1)
		c, d, ok2 := hour(h2, m2, half2)
		if ok && ok2 && a*60+b < c*60+d {
			out = append(out, moment{span{m[0], m[1]}, two(a) + ":" + two(b), two(c) + ":" + two(d)})
		}
	}
	for _, m := range timeOne.FindAllStringSubmatchIndex(s, -1) {
		if blocked(m[0], m[1]) {
			continue
		}
		if at(m, 5) != "" {
			out = append(out, moment{span{m[0], m[1]}, "12:00", ""})
			continue
		}
		sep, half := at(m, 2), at(m, 4)
		if half == "" && (sep == "" || sep == "." && !timeBefore.MatchString(s[:m[0]])) {
			continue
		}
		if a, b, ok := hour(at(m, 1), at(m, 3), half); ok {
			out = append(out, moment{span{m[0], m[1]}, two(a) + ":" + two(b), ""})
		}
	}
	slices.SortFunc(out, func(a, b moment) int { return a.a - b.a })
	return out
}

// sentences splits a letter into lines and sentences.
func sentences(text string) []string {
	out := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		l = strings.TrimSpace(l)
		from := 0
		for i := 0; i+2 < len(l); i++ {
			if !strings.ContainsRune(".!?", rune(l[i])) || l[i+1] != ' ' || !(l[i+2] >= 'A' && l[i+2] <= 'Z') {
				continue
			}
			w := l[strings.LastIndexByte(l[:i], ' ')+1 : i]
			if slices.Contains([]string{"Mr", "Mrs", "Ms", "Dr", "St", "No", "Prof"}, w) || len(w) == 1 {
				continue
			}
			if _, err := strconv.Atoi(w); err == nil && l[i] == '.' && len(w) < 3 {
				continue // 12. March
			}
			out, from = append(out, l[from:i+1]), i+2
		}
		out = append(out, l[from:])
	}
	return out
}

func without(s string, ds []found, ts []moment) string {
	b := []byte(s)
	blank := func(x span) {
		for i := x.a; i < x.b; i++ {
			b[i] = ' '
		}
	}
	for _, d := range ds {
		blank(d.span)
	}
	for _, t := range ts {
		blank(t.span)
	}
	return spaces.ReplaceAllString(string(b), " ")
}

func upper(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 0 {
		r[0] = []rune(strings.ToUpper(string(r[:1])))[0]
	}
	return string(r)
}

// titleOf names an event after the words of its sentence.
func titleOf(rest, heading, subject string) string {
	rest = strings.TrimSpace(labelStart.ReplaceAllString(rest, ""))
	if m := eventRe.FindString(rest); m != "" {
		// “your place at the parents' evening” begins after the last small word
		if i := eventWord.FindStringIndex(m); i != nil {
			ws := strings.Fields(m[:i[0]])
			for k := len(ws) - 1; k >= 0; k-- {
				if smallWords[strings.ToLower(ws[k])] {
					ws = ws[k+1:]
					break
				}
			}
			m = strings.TrimSpace(strings.Join(ws, " ") + " " + m[i[0]:])
		}
		if m = loose.ReplaceAllString(m, ""); len(m) > 2 {
			return upper(platform.Trunc(70, m))
		}
	}
	if heading != "" {
		return upper(platform.Trunc(70, heading))
	}
	t := strings.Trim(looseEnd.ReplaceAllString(loose.ReplaceAllString(strings.Trim(rest, " .,;:!–-"), ""), ""), " .,;:!–-")
	if len(t) > 3 {
		return upper(platform.Trunc(70, t))
	}
	if subject != "" {
		return upper(platform.Trunc(70, subject))
	}
	return "Date from a letter"
}

var bringSplit = regexp.MustCompile(`(?i)\s*(?:,|;|\band\b|&)\s*(?:and\s+)?`)
var article = regexp.MustCompile(`(?i)^(?:an?|the|your|their|his|her|some|also|please|with|along|to bring|to wear)\s+`)
var bringEnd = regexp.MustCompile(`(?i)\s+(?:on|to school|with (?:them|you)|by|for the (?:day|trip)|if|because|so that|as|in case|every day|each day|with their name.*)\b.*$|[.!?].*$`)

func things(s string) []string {
	s = bringEnd.ReplaceAllString(s, "")
	out := []string{}
	for _, p := range bringSplit.Split(s, -1) {
		p = strings.Trim(p, " .,:;!-–•*\"“”")
		for q := ""; q != p; {
			q = p
			p = article.ReplaceAllString(p, "")
		}
		if len(p) > 1 && len(p) < 80 && strings.ContainsFunc(p, func(r rune) bool { return r >= 'A' }) && !slices.Contains([]string{"child", "children", "following", "it", "them"}, strings.ToLower(p)) {
			out = append(out, upper(p))
		}
	}
	return out
}

// readLetter finds dates, things to bring and tasks in an English letter.
func readLetter(subject, text string, ref time.Time, monthFirst bool) Reading {
	r := Reading{Items: []Item{}, Unsure: []string{}}
	ss := sentences(text)
	// the date in the head of the letter
	for i, s := range ss[:min(6, len(ss))] {
		ds := findDates(s, ref.AddDate(0, 0, 1), monthFirst)
		if len(ds) != 1 || !regexp.MustCompile(`\d{4}`).MatchString(s) || len(strings.TrimSpace(without(s, ds, nil))) > 25 || labelStart.MatchString(s) && !strings.HasPrefix(strings.ToLower(s), "date") {
			continue
		}
		if t, ok := parseDay(ds[0].day); ok && !t.After(ref) && ref.Sub(t) < 300*24*time.Hour {
			ref, r.Written = t, ds[0].day
			ss[i] = ""
			break
		}
	}
	heading, listing, lastDay, open := "", false, "", -1
	add := func(i Item) {
		i.Quote = platform.Trunc(300, i.Quote)
		if len(r.Items) < 40 {
			r.Items = append(r.Items, i)
		}
	}
	for _, s := range ss {
		if s == "" {
			listing = false
			continue
		}
		bullet := bullets.MatchString(s) && len(bullets.FindString(s)) > 0
		if listing && (bullet || len(s) < 60 && !strings.ContainsAny(s, ".:")) {
			for _, t := range things(bullets.ReplaceAllString(s, "")) {
				add(Item{Kind: "bring", Title: t, Day: lastDay, Quote: s})
			}
			continue
		}
		listing = false
		ds := findDates(s, ref, monthFirst)
		ts := findTimes(s, ds)
		rest := without(s, ds, ts)
		task, bring := taskWords.MatchString(s), bringWords.FindStringIndex(s)
		got := false
		place := ""
		if m := placeLabel.FindStringSubmatch(s); m != nil {
			place = strings.TrimSpace(m[1])
		} else if m := placeRe.FindStringSubmatch(s); m != nil {
			place = upper(m[1])
		}
		// the deadline of a task is not an event
		due := -1
		if task {
			for i, d := range ds {
				if deadline.MatchString(s[max(0, d.a-24):d.a]) || deadline.MatchString(s[:min(len(s), 20)]) && i == 0 {
					due = i
				}
			}
			it := Item{Kind: "task", Title: upper(platform.Trunc(110, strings.Trim(s, " .!"))), Quote: s}
			if due >= 0 {
				it.Day, it.Hint = ds[due].day, ds[due].hint
			}
			if due < 0 || !ds[due].past {
				add(it)
				got = true
			}
		}
		for i, d := range ds {
			if i == due {
				got = true
				continue
			}
			if d.past && d.last < ref.Format(dayForm) {
				r.Unsure = append(r.Unsure, s+" (this date is already over)")
				got = true
				continue
			}
			end := len(s)
			if i+1 < len(ds) {
				end = ds[i+1].a
			}
			for _, t := range ts {
				if (t.a > d.b && t.a < end || i == 0 && t.a < d.a) && (d.start == "" || d.stop == "" && t.start > d.start) {
					if d.start == "" {
						d.start, d.stop = t.start, t.stop
					} else {
						d.stop = t.start
					}
				}
			}
			it := Item{Kind: "date", Title: titleOf(rest, heading, subject), Day: d.day, Last: d.last, Start: d.start, Stop: d.stop, Repeat: d.repeat, Place: place, Quote: s, Hint: d.hint}
			lastDay, got = d.day, true
			// the same day mentioned again fills the gaps of the first mention
			if k := slices.IndexFunc(r.Items, func(x Item) bool {
				return x.Kind == "date" && x.Day == it.Day && (x.Title == it.Title || eventRe.FindString(rest) == "")
			}); k >= 0 {
				x := &r.Items[k]
				if x.Start == "" {
					x.Start, x.Stop = it.Start, it.Stop
				}
				if x.Place == "" {
					x.Place = it.Place
				}
				open = k
				continue
			}
			add(it)
			open = len(r.Items) - 1
		}
		// “Time: 9:00” below “Date: Friday”
		if len(ds) == 0 && open >= 0 && open < len(r.Items) && r.Items[open].Kind == "date" {
			x := &r.Items[open]
			if len(ts) > 0 && x.Start == "" {
				x.Start, x.Stop, got = ts[0].start, ts[0].stop, true
				if len(ts) > 1 && x.Stop == "" && ts[1].start > x.Start {
					x.Stop = ts[1].start
				}
			} else if len(ts) > 0 && ts[0].start == x.Start {
				got = true
			}
			if place != "" && x.Place == "" {
				x.Place, got = place, true
			}
		}
		if bring != nil && !task {
			after := without(s, ds, ts)
			if m := bringWords.FindStringIndex(after); m != nil {
				after = after[m[1]:]
			}
			if ls := things(after); len(ls) > 0 && len(ls) < 16 {
				for _, t := range ls {
					add(Item{Kind: "bring", Title: t, Day: lastDay, Quote: s})
				}
				got = true
			} else if strings.HasSuffix(strings.TrimSpace(s), ":") {
				listing, got = true, true
			}
		}
		if vagueWords.MatchString(s) || !got && (hintOfDate.MatchString(s) || len(ts) > 0) {
			r.Unsure = append(r.Unsure, s)
		}
		if !got && len(s) < 60 && !strings.ContainsAny(s[len(s)-1:], ".,;!?") && !regexp.MustCompile(`(?i)^(?:dear|hello|hi|kind|best|yours|many thanks)\b`).MatchString(s) {
			heading = strings.Trim(s, " :*#")
		} else if !got {
			heading = ""
		}
	}
	if len(r.Unsure) > 20 {
		r.Unsure = r.Unsure[:20]
	}
	return r
}
