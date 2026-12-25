package app

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Buy is one line of a recipe or of the shopping list.
type Buy struct {
	Qty        float64 // 0 means “some”
	Unit, Name string
}

type unit struct {
	dim    string // g, ml or the unit itself
	factor float64
	names  string
}

// Units of one dimension are added up. Weight and volume are never turned into each other.
var units = map[string]unit{
	"mg": {"g", .001, "mg"}, "g": {"g", 1, "g gr gram grams gramme grammes"}, "kg": {"g", 1000, "kg kgs kilo kilos kilogram kilograms"},
	"oz": {"g", 28.349523125, "oz ounce ounces"}, "lb": {"g", 453.59237, "lb lbs pound pounds"},
	"ml": {"ml", 1, "ml millilitre millilitres milliliter milliliters"}, "cl": {"ml", 10, "cl"}, "dl": {"ml", 100, "dl"}, "l": {"ml", 1000, "l litre litres liter liters"},
	"tsp": {"ml", 5, "tsp teaspoon teaspoons"}, "tbsp": {"ml", 15, "tbsp tbsps tablespoon tablespoons"}, "cup": {"ml", 240, "cup cups"},
	"can": {"can", 1, "can cans tin tins"}, "jar": {"jar", 1, "jar jars"}, "pack": {"pack", 1, "pack packs packet packets pkt bag bags box boxes"}, "bunch": {"bunch", 1, "bunch bunches"},
	"clove": {"clove", 1, "clove cloves"}, "slice": {"slice", 1, "slice slices"}, "pinch": {"pinch", 1, "pinch pinches"}, "bottle": {"bottle", 1, "bottle bottles"}, "handful": {"handful", 1, "handful handfuls"}, "": {"", 1, ""},
}

var unitNames = map[string]string{}

func init() {
	for k, u := range units {
		for _, n := range strings.Fields(u.names) {
			unitNames[n] = k
		}
	}
	for i, a := range aisles {
		for _, w := range strings.Split(a.words, ",") {
			aisleWords = append(aisleWords, aisleWord{single(strings.TrimSpace(w)), i})
		}
	}
	// the longest name decides: “coconut milk” is not “milk”
	slices.SortStableFunc(aisleWords, func(a, b aisleWord) int { return len(b.word) - len(a.word) })
}

var fractions = map[rune]float64{'½': .5, '⅓': 1. / 3, '⅔': 2. / 3, '¼': .25, '¾': .75, '⅕': .2, '⅛': .125}

var amountRe = regexp.MustCompile(`^(\d+)\s*/\s*(\d+)|^\d+(?:[.,]\d+)?`)

// number reads an amount at the start of s: 2, 1.5, 1,5, 1/2, 1 1/2, ½ and 1½.
func number(s string) (float64, string, bool) {
	total, found, whole := 0.0, false, false
	for {
		t := strings.TrimLeft(s, " ")
		r := []rune(t)
		if len(r) > 0 && fractions[r[0]] > 0 {
			return total + fractions[r[0]], string(r[1:]), true
		}
		m := amountRe.FindStringSubmatch(t)
		if m == nil || (whole && m[2] == "") {
			break
		}
		if m[2] != "" {
			a, _ := strconv.ParseFloat(m[1], 64)
			b, _ := strconv.ParseFloat(m[2], 64)
			if b == 0 {
				break
			}
			return total + a/b, t[len(m[0]):], true
		}
		n, _ := strconv.ParseFloat(strings.Replace(m[0], ",", ".", 1), 64)
		total, s, found = n, t[len(m[0]):], true
		if whole = !strings.ContainsAny(m[0], ".,"); !whole {
			break
		}
	}
	return total, s, found
}

var (
	parens  = regexp.MustCompile(`\([^)]*\)`)
	upTo    = regexp.MustCompile(`^\s*(?:-|–|to)\s*(\d.*)$`)
	times   = regexp.MustCompile(`^\s*[x×]\s*(\d.*)$`)
	oneWord = regexp.MustCompile(`(?i)^(?:an?|one)\s+`)
	bullets = regexp.MustCompile(`^\s*(?:[-*•–]|\d+[.)]\s)\s*`)
	spaces  = regexp.MustCompile(`\s+`)
)

// parseBuy reads a line such as “1 1/2 cups of flour, sifted”.
func parseBuy(line string) Buy {
	s := strings.TrimSpace(parens.ReplaceAllString(bullets.ReplaceAllString(line, ""), " "))
	q, rest, ok := number(s)
	if ok {
		if m := upTo.FindStringSubmatch(rest); m != nil { // 2-3 onions: buy the larger number
			if q2, r2, ok := number(m[1]); ok {
				q, rest = max(q, q2), r2
			}
		} else if m := times.FindStringSubmatch(rest); m != nil { // 2 x 400 g
			if q2, r2, ok := number(m[1]); ok {
				q, rest = q*q2, r2
			}
		}
	} else if m := oneWord.FindString(s); m != "" {
		q, rest = 1, s[len(m):]
	} else {
		rest = s
	}
	b := Buy{Qty: q}
	rest = strings.TrimSpace(rest)
	word, after, _ := strings.Cut(rest, " ")
	w := strings.TrimSuffix(word, ".")
	u := unitNames[strings.ToLower(w)]
	if w == "T" {
		u = "tbsp"
	}
	if u != "" && q > 0 && strings.TrimSpace(after) != "" {
		b.Unit, rest = u, after
	}
	rest = strings.TrimSpace(rest)
	if len(rest) > 3 && strings.EqualFold(rest[:3], "of ") {
		rest = rest[3:]
	}
	rest, _, _ = strings.Cut(rest, ",")
	b.Name = strings.TrimSpace(spaces.ReplaceAllString(rest, " "))
	if b.Qty > 1e6 || math.IsNaN(b.Qty) || math.IsInf(b.Qty, 0) {
		b.Qty = 0
	}
	return b
}

var describing = map[string]bool{}

func init() {
	for _, w := range strings.Fields("fresh freshly large small medium big ripe chopped sliced diced grated peeled minced crushed ground finely roughly organic cooked raw warm cold about some extra whole softened melted") {
		describing[w] = true
	}
}

// single brings a name to one form, so that “Onions” and “1 large onion” meet.
func single(name string) string {
	ws := strings.Fields(strings.ToLower(name))
	out := []string{}
	for _, w := range ws {
		if w = strings.Trim(w, ".;:!"); w != "" && !describing[w] {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		out = ws
	}
	if len(out) == 0 {
		return ""
	}
	w := out[len(out)-1]
	switch {
	case len(w) < 4 || strings.HasSuffix(w, "ss") || strings.HasSuffix(w, "us") || w == "molasses" || w == "hummus" || w == "couscous":
	case w == "leaves" || w == "loaves" || w == "halves":
		w = w[:len(w)-3] + "f"
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		w = w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "oes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "xes"):
		w = w[:len(w)-2]
	case strings.HasSuffix(w, "s"):
		w = w[:len(w)-1]
	}
	out[len(out)-1] = w
	return strings.Join(out, " ")
}

func round(f float64, places int) string {
	return strconv.FormatFloat(math.Round(f*math.Pow10(places))/math.Pow10(places), 'f', -1, 64)
}

// amount writes a number the way a list needs it.
func amount(q float64, u string) string {
	if q <= 0 {
		return ""
	}
	if u == "g" && math.Round(q) >= 1000 || u == "ml" && math.Round(q) >= 1000 {
		q, u = q/1000, map[string]string{"g": "kg", "ml": "l"}[u]
	}
	s := ""
	switch u {
	case "g", "ml", "mg":
		if s = round(q, 0); q < 10 {
			s = round(q, 1)
		}
	case "kg", "l", "lb", "oz", "cl", "dl":
		s = round(q, 2)
	default:
		whole, part := math.Floor(q+.005), q-math.Floor(q+.005)
		for r, f := range fractions {
			if math.Abs(part-f) < .01 && (r == '½' || r == '⅓' || r == '⅔' || r == '¼' || r == '¾') {
				s = string(r)
				if whole > 0 {
					s = round(whole, 0) + s
				}
			}
		}
		if s == "" {
			s = round(q, 1)
		}
	}
	if s == "0" {
		s = round(q, 3)
	}
	if u == "" {
		return s
	}
	if q > 1.004 && units[u].dim == u && u != "g" && u != "ml" || q > 1.004 && u == "cup" {
		if strings.HasSuffix(u, "ch") {
			u += "e"
		}
		u += "s"
	}
	return s + " " + u
}

// Line is a group of entries that a shopper sees as one.
type Line struct {
	Key, Name, Amount, Aisle string
	IDs                      []int64
	From                     []string
	Done                     bool
	Some                     bool // one entry had no amount
}

// Join returns the ids for a form.
func (l Line) Join() string { return strings.Trim(pack(l.IDs), ",") }

// group adds up entries of the same thing. Ticked and open entries stay apart: flour that is
// needed after the first bag went into the basket shows up as a new line.
func group(rows []Row) []Line {
	type sum struct {
		Line
		dim, unit string
		same      bool
		own, base float64
	}
	out, at := []*sum{}, map[string]*sum{}
	for _, r := range rows {
		u := r.S("unit")
		q, _ := r["qty"].(float64)
		dim := units[u].dim
		if q == 0 {
			dim = "some"
		}
		done := r.I("done_at") > 0
		k := strconv.FormatBool(done) + "|" + r.S("key") + "|" + dim
		g := at[k]
		if g == nil {
			g = &sum{Line: Line{Key: r.S("key"), Name: r.S("name"), Aisle: r.S("aisle"), Done: done, Some: q == 0}, dim: dim, unit: u, same: true}
			at[k], out = g, append(out, g)
		}
		g.IDs = append(g.IDs, r.I("id"))
		if f := r.S("dish"); f != "" && !slices.Contains(g.From, f) {
			g.From = append(g.From, f)
		}
		g.same = g.same && g.unit == u
		g.own += q
		g.base += q * units[u].factor
	}
	ls := []Line{}
	for _, g := range out {
		if g.dim == "some" { // “salt” joins “2 g salt”
			joined := false
			for _, o := range out {
				if o != g && o.Key == g.Key && o.Done == g.Done && o.dim != "some" && !joined {
					o.IDs, o.Some, joined = append(o.IDs, g.IDs...), true, true
					for _, f := range g.From {
						if !slices.Contains(o.From, f) {
							o.From = append(o.From, f)
						}
					}
				}
			}
			if joined {
				g.IDs = nil
			}
			continue
		}
		switch g.dim { // nobody sells a quarter of a tin
		case "", "can", "jar", "pack", "bottle", "bunch":
			g.own = math.Ceil(g.own - .01)
		}
		if g.same {
			g.Amount = amount(g.own, g.unit)
		} else {
			g.Amount = amount(g.base, g.dim)
		}
	}
	for _, g := range out {
		if len(g.IDs) > 0 {
			ls = append(ls, g.Line)
		}
	}
	return ls
}

type aisleWord struct {
	word string
	n    int
}

var aisleWords []aisleWord

var aisles = []struct{ key, words string }{
	{"Fruit and vegetables", "apple,banana,pear,orange,lemon,lime,grape,berry,strawberry,blueberry,raspberry,melon,mango,avocado,tomato,cucumber,pepper,bell pepper,red pepper,carrot,onion,garlic,potato,sweet potato,leek,celery,broccoli,cauliflower,cabbage,spinach,lettuce,salad,courgette,zucchini,aubergine,eggplant,mushroom,pumpkin,squash,pea pod,green bean,sweetcorn,corn cob,ginger,herb,basil,parsley,coriander,cilantro,mint,dill,thyme,rosemary,chive,beetroot,radish,spring onion,kale,fennel,chilli"},
	{"Bakery", "bread,roll,bun,baguette,toast,bagel,wrap,tortilla,pita,croissant,breadcrumb,cake"},
	{"Milk, eggs and cheese", "milk,butter,egg,cheese,parmesan,mozzarella,feta,cheddar,cream,sour cream,yoghurt,yogurt,quark,margarine,creme fraiche,ricotta,oat milk,halloumi"},
	{"Meat and fish", "chicken,beef,pork,mince,minced meat,ham,bacon,sausage,turkey,lamb,salmon,tuna steak,fish,fish finger,prawn,cod,tofu"},
	{"Dry goods and tins", "flour,sugar,salt,black pepper,pepper corn,rice,pasta,spaghetti,noodle,lasagne sheet,oat,muesli,cereal,lentil,chickpea,bean,kidney bean,tuna,oil,olive oil,vinegar,stock,stock cube,broth,soy sauce,ketchup,mustard,mayonnaise,honey,jam,peanut butter,nut,almond,raisin,chocolate,cocoa,baking powder,yeast,spice,cumin,paprika,cinnamon,curry powder,coconut milk,chopped tomato,passata,tomato paste,tomato puree,tomato sauce,pesto,couscous,quinoa,cracker,biscuit,crisp,vanilla sugar,cornflour,oregano,bay leaf,sweetcorn tin"},
	{"Frozen", "ice cream,frozen pea,pea,frozen berry,frozen spinach,pizza,ice cube,puff pastry"},
	{"Drinks", "water,sparkling water,juice,apple juice,orange juice,coffee,tea,beer,wine,lemonade,squash drink"},
	{"Home and care", "toilet paper,kitchen roll,washing powder,detergent,soap,shampoo,toothpaste,toothbrush,nappy,diaper,wipe,bin bag,sponge,plaster,battery,light bulb,tissue,foil,baking paper,dishwasher tablet,sun cream,cat food,dog food"},
	{"Anything else", ""},
}

func aisleOf(key string) string {
	for _, a := range aisleWords {
		if a.word != "" && (key == a.word || strings.HasSuffix(key, " "+a.word)) {
			return aisles[a.n].key
		}
	}
	for _, a := range aisleWords {
		if a.word != "" && strings.HasPrefix(key, a.word+" ") {
			return aisles[a.n].key
		}
	}
	return "Anything else"
}

var commas = regexp.MustCompile(`,\s+|,\s*$|[\n;]+`)

// splitBuys cuts free text into entries. A comma inside a number stays.
func splitBuys(s string) []Buy {
	out := []Buy{}
	for _, p := range commas.Split(strings.ReplaceAll(s, "\r", ""), -1) {
		if b := parseBuy(p); b.Name != "" && len(out) < 100 {
			out = append(out, b)
		}
	}
	return out
}
