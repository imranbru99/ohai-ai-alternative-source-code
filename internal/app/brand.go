// Package app contains the product modules.
package app

import "github.com/imranbru99/ohai-ai-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Mudroom", Tagline: "The family week, by the door",
	Description: "Mudroom is a self-hosted family organiser. One calendar with a row for each person, school letters read into dates and packing lists, meals that write the shopping list, and chores that take fair turns.",
	Repo:        "https://github.com/imranbru99/ohai-ai-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "clock", Title: "A row for each person", Text: "The week shows who is where, who drives and who picks up. A lift without a driver stands out until somebody takes it."},
		{Icon: "mail", Title: "Letters read for you", Text: "Paste or forward a school letter. Dates, things to bring and tasks are listed next to the sentence they came from, and an adult confirms each one."},
		{Icon: "book", Title: "Meals that write the list", Text: "Plan dinners from your own recipes. Ingredients are scaled, added up by unit and sorted by aisle."},
		{Icon: "check", Title: "Fair chores", Text: "The next turn goes to whoever has waited longest. People who are away are left out, without a debt when they come back."},
		{Icon: "home", Title: "A view for the fridge", Text: "Put an old tablet on the wall: today, tomorrow, dinner, chores and the list, without signing in and without the adults’ entries."},
		{Icon: "users", Title: "Room for helpers", Text: "Grandparents and babysitters see the events they take part in and those you share with them, the meals and the house notes."},
		{Icon: "bell", Title: "Reminders and a Sunday look ahead", Text: "People get a reminder for what concerns them, and a summary of the coming week at the time you choose."},
		{Icon: "globe", Title: "In the calendar you use now", Text: "Each person gets a private, read-only calendar address for a phone or computer. Renew it and the old one stops."},
	},
	FAQ: []platform.QA{
		{Q: "What do you store about children?", A: "A first name or nickname and a colour. There is no field for a birth date, school or photo, and a child needs no email address. An older child can have a login if you want."},
		{Q: "Do I need a language model?", A: "No. The calendar, meals, list, chores and reminders do not use one. English letters are read by built-in rules. A connected model reads other languages and freely written letters better, and can answer questions about the week."},
		{Q: "Can it read a photo or a PDF?", A: "No. Copy the text of the letter into the box, or let your mail service forward it as text. The app lists sentences that it could not read with certainty."},
		{Q: "Does anything go into the calendar by itself?", A: "No. Everything found in a letter waits until an adult adds it."},
		{Q: "Is Mudroom the same as Ohai.ai?", A: "No. It is an independent project with its own code and has no connection to Ohai.ai."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Flat", Blurb: "For a couple or a small family.", Limits: map[string]int64{"letters": 15, "questions": 30, "seats": 3}, Perks: []string{"3 logins, unlimited profiles", "15 letters a month", "30 questions a month"}},
		{Key: "family", Name: "House", Blurb: "For a full house with helpers.", Price: 600, Limits: map[string]int64{"letters": 150, "questions": 600, "seats": 10}, Perks: []string{"10 logins, unlimited profiles", "150 letters a month", "600 questions a month"}},
		{Key: "large", Name: "Homestead", Blurb: "For shared houses and family groups.", Price: 1500, Limits: map[string]int64{"letters": -1, "questions": -1, "seats": -1}, Perks: []string{"Unlimited logins", "Unlimited letters", "Unlimited questions"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/calendar", Label: "Calendar", Icon: "clock", Min: "viewer"}, {Href: "/app/letters", Label: "Letters", Icon: "mail", Min: "manager"}, {Href: "/app/meals", Label: "Meals", Icon: "book", Min: "viewer"}, {Href: "/app/list", Label: "Shopping list", Icon: "list", Min: "viewer"}, {Href: "/app/chores", Label: "Chores", Icon: "check", Min: "viewer"}, {Href: "/app/todos", Label: "To do", Icon: "file", Min: "viewer"}, {Href: "/app/recipes", Label: "Recipes", Icon: "folder", Min: "viewer"}, {Href: "/app/house_notes", Label: "House notes", Icon: "key", Min: "viewer"}, {Href: "/app/people", Label: "People", Icon: "users", Min: "viewer"}, {Href: "/app/house", Label: "Household", Icon: "home", Min: "manager"},
	},
	Metrics: map[string]string{"letters": "letters", "questions": "questions"},
	Post: platform.Post{Title: "The Sunday quarter of an hour", Summary: "A short look ahead takes a surprising weight off the week.",
		Body: "In many families one person knows that the gym bag has to be packed on Tuesday and that the present for Friday is still missing. That person is tired.\n\nSit down together on Sunday for fifteen minutes. Go through the days from Monday on and ask three questions for each: who is where, who drives, what has to be taken along. Write the answers where everybody can see them, and let everybody take one task.\n\nMudroom has a row for each person and a view for an old tablet on the fridge. The talk at the table is still the important part."},
	About:     []string{"A mudroom is the room by the door where the boots, the bags and the notes from school end up. This is the same place for the things a family has to remember.", "We build it for households where one person carries the whole week in their head. The week belongs on the wall, where everybody can take a part of it."},
	DocsIntro: "Read the family week, hand in letters and use the shopping list from your own software.",
}
