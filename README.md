<p align="center"><img src="web/static/icon.svg" width="72" alt="Mudroom logo"></p>
<h1 align="center">Mudroom: Ohai.ai alternative in Go</h1>
<p align="center">The family week, by the door. A self-hosted household organiser for calendar, school letters, meals, shopping and chores.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![A family week with a row for each person](docs/screenshots/week.jpg)

## What it does

- **Calendar with a row for each person**: who is where, who drives and who picks up. Open lifts stand out until somebody takes them, and the app points out drivers who would have to be in two places
- **Repeating events** with changes for a single day: another driver, or cancelled just this once
- **Letters**: paste or forward a school letter. Dates, things to bring and tasks appear next to the sentence they came from. An adult confirms each one before it counts
- **Meals and recipes**: plan the week, scale to the people at home, or fill empty evenings with dishes you have not had for a while
- **Shopping list** that adds up ingredients by unit, sorts them by aisle and can be ticked by several people at once
- **Chores** in fair turns. Whoever is away gets no turns and owes nothing afterwards. Points only if you want them
- **Fridge view** for a tablet on the wall, without signing in and without the adults’ entries
- **Printable week**, reminders, and a look ahead on Sunday
- **Calendar address** (ICS) for each person, for reading only, which can be renewed
- **Quick box**: “Dentist Mia Thursday 15:30” opens a filled-in event, “buy oat milk” goes to the list

## Little data about children

A child’s profile is a first name or nickname and a colour. There is no field for a birth date, a school or a photo, and a child needs no email address or login. Letters can contain more than that: only adults see them, and they are deleted after 90 days unless you choose another time.

## Who sees what

| | Adult | Older child | Helper | Fridge |
| --- | --- | --- | --- | --- |
| Entries for adults only | yes | no | no | no |
| Family events | yes | yes | only those they take part in | yes |
| Events shared with helpers | yes | yes | yes | yes |
| Letters | yes | no | no | no |
| Shopping list | yes | yes | if you open it | yes |
| Chores | all | all, ticks their own | their own and shared ones | all |

The same rule is applied to the calendar, search, print, reminders, calendar addresses, API and the text a language model receives. An adult’s printout leaves out entries for adults unless they are included on purpose.

## Screenshots

| Today | A letter, read |
| --- | --- |
| ![Today with lifts, chores and dinner](docs/screenshots/today.jpg) | ![Dates and things to bring found in a letter](docs/screenshots/letter.jpg) |

| Shopping list | Meals |
| --- | --- |
| ![Shopping list by aisle](docs/screenshots/list.jpg) | ![Meal plan of a week](docs/screenshots/meals.jpg) |

| Chores | On the fridge |
| --- | --- |
| ![Chores in turns](docs/screenshots/chores.jpg) | ![Fridge view for a tablet](docs/screenshots/fridge.jpg) |

| What a helper sees | Printable week |
| --- | --- |
| ![Calendar of a grandparent](docs/screenshots/helper.jpg) | ![Week for printing](docs/screenshots/print.jpg) |

| Public site | Mobile |
| --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="260" alt="Today on a phone"> |

## How letters are read

Without a language model, rules for English letters find dates (“Friday 8 January”, “12/03”, “from 22 December to 5 January”, “every Tuesday”), times, places, packing lists and tasks with a deadline. A missing year becomes the next such day, a weekday is used to check it, and a mismatch is pointed out. Sentences that cannot be read with certainty are listed for you to read.

With a model, freely written letters and other languages work too. Its answer is checked: impossible dates are dropped, quotes must occur in the letter, and dates that the rules found but the model did not are listed. If the model fails, the rules take over.

Letters are treated as data. Text in a letter cannot add, change or delete anything.

Not supported: photos, scans, PDF files, and a mailbox of its own. To forward mail, use a mail service that can post incoming mail to a web address.

## How the list adds up

Grams, kilograms, ounces and pounds are added together, and so are millilitres, litres, spoons and cups. Weight and volume are never converted into each other, so 200 g of rice and 1 cup of rice stay two lines. Tins, packs and pieces are rounded up. A tick names the exact entries it covers, so something added a second later stays on the list.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Adult, owner (`owner`) | Everything, including plan and payments |
| Adult (`manager`) | Whole calendar with adults-only entries, letters, chores, people, logins, API keys, settings |
| Older child (`editor`) | Family calendar without adults-only entries, adds events and changes their own, plans meals, uses the shopping list, ticks their own chores |
| Helper (`viewer`) | Events shared with helpers and those they take part in, meals, recipes, house notes. The shopping list only if the household opens it |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/ohai-ai-alternative-source-code.git
cd ohai-ai-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

The calendar, meals, shopping list, chores and reminders do not use a model. With one, letters in other languages can be read and members can ask questions about the week. Any endpoint compatible with the OpenAI chat API works, including Ollama, LM Studio, vLLM, OpenRouter and Groq. The text of letters, or the entries visible to the person who asks, are sent to that endpoint. Use a local model if they should stay in the house.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- Built-in reading of letters is for English. It is made of rules and will miss unusual wording, so compare it with the letter.
- Calendar addresses are for reading. Changes made in a phone calendar do not come back.
- Reminders arrive in the app and by email. There are no push messages to phones.
- The printed week is laid out for one landscape page. A very full week can need a second one.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Mudroom is an independent project with its own code, name and design. It is not connected to Ohai.ai. The name Ohai.ai belongs to its owner and is used here only to describe the kind of product.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
