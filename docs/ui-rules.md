# Rules for our pages

How a page is laid out so that people get along with it, and what each rule rests on (E-1340). They hold for every page of the console and for our products. How it looks is not decided here: the look is `@cell/ui`.

**Beauty hides trouble.** People take a beautiful screen for an easy one, and are wrong. In the first study of this, 252 people judged 26 screens: how easy a screen looked went with how beautiful it was (r = 0.59), and much less with how easy it really was [1]; a repeat found even 0.92 between looks and seeming ease [2]. So "it looks great" never answers "can people use it". Count (below), and watch people.

Each rule says how firm it stands:

- **Proven**: measured in research, more than once or with many people.
- **Practice**: what the design systems and products of the leading makers do alike. Good reason to follow, no law.

## The rules

| # | Rule | How firm | Our measure |
|---|---|---|---|
| 1 | **What people come for stands on the first screen.** People spend 57 % of their time above the fold and 74 % within two screens [3]. | Proven | The three most frequent tasks of a page begin without scrolling, at 1440 × 900 |
| 2 | **One thing leads, the rest is quieter.** Size and place say what matters. When all cards are equal, none leads. At most one filled button per card or bar [4]. | Practice | One filled button in the first screen |
| 3 | **Fewer things to look at.** The more complex a page, the less people like it at first sight, within half a second and more than any color (548 people) [5]; simple pages that look as expected do best [6]. | Proven for the first impression | Count of what can be pressed; it falls with every rebuild |
| 4 | **Say each fact once.** A second place for the same number is one more thing to read and compare. | Follows from 3 | No fact twice on a page |
| 5 | **Groups of about four.** We hold three to five things in mind at once [7]; what stands close or in one frame is seen as one [8]. | Proven | Three to five rows in a group, each group with a heading |
| 6 | **Rather one page to glance over than deep ways.** Deeper structures cost time and lead astray; a middle way of breadth and depth beats both ends [9]. | Proven | Nothing deeper than one click from the page of the thing |
| 7 | **The rare one click deeper, never the frequent.** The page has what most need; the rest waits behind a name that says what is there. | Practice | What somebody does daily is never under "for technicians" |
| 8 | **A name says what comes.** People follow words that smell of their goal. Two words, the thing or the deed: "Log", "Give access". No statement instead of a name, no picture instead of a word. | Practice, from research on search for information | A test person's first press is right |
| 9 | **The setting shows its value.** A row says what it is and how it stands ("Internet: open"), so that most looks need no click. | Practice | No row without its value |
| 10 | **The same place, every time.** What acts on the whole thing stands at the top: open, restart [10]. What cannot be undone stands apart at the end and asks. | Practice | Deeds in one bar; Remove last |
| 11 | **Tabs only for separate jobs.** At most seven, never for what people compare or have to find; sections on one page come first [11]. | Practice | – |
| 12 | **Large enough to hit.** At least 24 × 24 px for a pointer (WCAG 2.2, AA) [12]; we take 36 in bars and rows, 44 on a phone. | Standard | `make a11y` |
| 13 | **What comes later has its place already.** Nothing pushes away what somebody reads or is about to press [17]. | Standard, from Google's measure for the web | `make steady`: nothing moves further than one row (48 px) |
| 14 | **A form takes a sentence and fills itself.** Somebody says what it is about, and the fields fill in. What is missing is assumed and marked as assumed; nothing is asked one by one, and nothing we know is asked at all. Shops ask for 11 fields where 8 would do, and people leave over it [18]; what somebody gave once must not be asked again (WCAG 2.2, A) [20]. | Standard for not asking twice, practice for few fields; the sentence is our own answer | One sentence and one press from the open form to saved, for whatever people enter most |
| 15 | **Changing stands openly at the thing.** Where a value is read, it is changed. Never only behind "More" or three dots. | Follows from 7 and 9 | No "Change" inside a menu |
| 16 | **A question before a deed says what happens next.** The thing by its name, what comes of it, and buttons that name the deed instead of yes and no [19]. No word that sounds like the opposite: "Cancel" beside "Cancel the contract". | Practice | Read the button alone, without the question: is it clear what it does? |
| 17 | **A sum says which time it is for.** "€4,200 this month", "€12,000 a year". Beside it stands nothing that seems to say otherwise: two numbers of one thing come from one calculation. | Follows from 4 | Every sum with its time, in the same line or the heading above it |
| 18 | **Nothing moves while somebody types.** What a field sets off (a hint, a hit, an error, more fields) has its place from the start, and the button stays where it is. In our own measurement a first press went beside the button because new boxes had pushed it down. | Follows from 13 | The places of all fields before and after typing are the same, in a browser test |

What is quoted often and does not carry a rule here: "seven plus or minus two" is about lists held in memory, not about menus. Hick's law (more choices take longer) has known limits: practice, well matched answers and very large sets [13]. It is no reason to hide what people need.

## What every screen carries

- Start from the question the person brings to the screen, then the picture that answers it: a map, a chart, a diagram before text. High level first; logs, diffs and raw data one deliberate click deeper.
- Overviews, not dumps: a long list becomes a summary that opens to every detail (twelve variables, three secrets, two to enter; one click shows them all). Show what people recognize: the product's logo wherever a known product, tool, framework or service appears (grow the set in `console/src/lib/logos`), a file tree with icons per type instead of a list of paths, file contents with syntax highlighting, steps as connected phases one can open.
- Every item on a screen leads to an action: open it, fix it, or hand it to an agent from the ask box right there, with that item as context.
- A failure says what failed, why in plain words, and what to do next (try again, adjust, ask the agent), with the evidence one click deeper. Never a raw error alone, never only "I can't". How it reads and looks: [voice.md](voice.md). The shape is E-519: the API answers `error`, `code`, `detail`, `next`, `evidence` and `raw`; the operator writes messages with `cell.Failure`, `cell.TimedOut` and `cell.Took` (never `5m0s`); the console shows them with `Failure.svelte`.

## The frame of a page

Every area of the console is laid out the same (E-1610), so people know where to look before they read:

1. **Head**: how it stands, in one sentence.
2. **The picture** that answers the page's question, right under the headline (`Front`, E-1780). One, not three. What is too long for one screen stands further down.
3. **Beside it, one narrow column** from 1200 px on: what waits for you (`Need`), only what a person decides, then what I recommend (`Offers`), each with its reason and the button that does it. Nothing waits, and the picture has the whole width. One button is filled, the first; the others are quiet.
4. **The line for the agent** (`AskBand` with `deeds`) under both: the ready deeds are what people come for most.
5. **More** (`More`): the rest as rows, each with how it stands. One press opens it over the page, `/page#key` from a link. A row without a value is fine only where nothing can be known.
6. **What happened here** (`Last` with `changes`): what the agents did, with **Undo**.

**Every mark names itself** (E-1690). Before a picture stays, ask someone who has never seen it what it says:

- A number stands where one would count. Points, beads and squares never stand for a count.
- The picture is made of the things themselves: the apps' logos, copies, layers, machines. Not a table, not bars alone: Security with its layers is the measure.
- The shape is one people know (check mark, bar, path, layer, pile, ring) or carries its word. No symbol of our own that needs a legend.
- Red is for what is down or under attack now (E-1780). What waits for a person is neutral: a white dot, a number, no frame. What was down for minutes is a mark in the line and a sentence.
- An app without a logo has a color of its own, always the same for its name, and two letters (`lib/appcolor.ts`).
- Not four lists of icon, word and value under each other: a path, layers, a machine that fills up, tiles.
- A card fills its width or shares it with another.
- Every icon, tile and line says something the word beside it does not, or it goes.
- What only technicians open is laid out with the same care.

**Show it as it is** (E-1760). What has parts that hold, contain or talk to each other is drawn as those parts, not as a list about them:

- A thing stands in what it stands in: the app in its machine, its files on that machine's disk. What it talks to stands beside it, joined by a line, with the measured number.
- Sizes are drawn to one scale and filled as far as they are full (`store` in `ds/viz/parts.ts`). What would be too small to see is drawn at the least size, with its number.
- Depth is real or left out (E-1770): a solid picture is a `Diorama` (`ds/viz/Diorama.svelte`) from the parts in `ds/viz/parts.ts`, with one view, light and materials; its sizes are worked out in a pure `*plan.ts` beside the page, with a unit test. Never a skewed box or a gradient that pretends to be a side. What is compared is equally high, so that only the area counts, and what a full thing ends at is one straight edge. It is drawn beside the page (E-1829): a page never waits for one, and a new material or light also goes into `ds/viz/byhand.ts`, which draws without a graphics card.
- A solid picture is built in layers before one's eyes (E-1910): first what others stand on (`base`), then what stands on it (`at`), all of it within two seconds. It answers the pointer at the part itself.
- What moves never holds up the page (E-1910): many equal things are one piece (`cable`, a shared geometry), more than a few hundred points of light go through `ds/viz/stamps.ts`, and nothing asks the browser for a size or a style in a frame. `make smooth` shows what came late.
- What nobody measured is its outline in dashes, never a guess.
- Each part opens its details.
- Where it gets too much to take in, leave out or put together, but never so far that a part is no longer something people know.

**A window says it at a glance** (E-1833; for every surface: [voice.md](voice.md), "Never a wall of text"). Someone in a hurry knows in seconds what it is about and what to press. `Glance` lays it out:

- A picture of the thing itself, where one explains something. Then one or two short sentences.
- One main button: what we recommend, never "Open". What is risky or rare stands in Details.
- Lines with a name and how it stands (`Opens`), each opens in place. What is fine is a tick with its name, not a paragraph.
- Everything else is behind "Details". At most 80 words before anyone presses, and no paragraph over 25; a page 150, on a phone 90. `make a11y` counts (E-1834).
- A long list of things to decide is headlines (E-1835): one line each, with the recommended answer only where the headline says all of it. The rest opens in place, and nothing moves up under the finger after an answer.
- Where the platform has a guess, it says the guess and asks whether it is right. The list of all choices comes for whom it is wrong.

**On a phone** (E-1613) the same frame is an app of its own. Whoever works there wants the most important things and large buttons:

- One sentence, the round signs (`AskBand` with `deeds`), one decision or recommendation at a time, one picture. The agent is the face in the middle of the bar.
- Everything else is a row that says how it stands and opens from below. `Section` and `More` do it by themselves; a card of your own goes into `Folded`, a group of rows into `Lines`. `main` on a `Section` keeps the one picture open.
- A list of things is lines with one button at the end, never a grid of cards with three.
- Back (the button, the swipe, the key) closes what lies over the page before it leaves the page. `Sheet` does it by itself; an overlay of your own calls `backCloses` from `ds/back.ts`.
- 44 px for whatever one presses, the main button over the width. No frame inside a frame.
- Look at it at 390 px and at 320 px in German. More than two and a half screens is a sign that something should be a row.

Something new for a page is first a recommendation or a row. It becomes a section of its own only when it is the picture.

## Look at it before you show it

`make look RUN=Backups` takes the page and its windows as people see them. How to judge it is in [CLAUDE.md](../CLAUDE.md), "Look at your own work"; on a page, ask in this order:

1. **Two seconds.** Look away, look back: what did you see first? It is the answer to the question somebody came with, or the order is wrong.
2. **Without the words.** Does the picture still say what it is about? Does it show the thing itself?
3. **Without one part.** Cover each part in turn. What nobody would miss goes.
4. **The edges.** Same gaps between same things, what belongs together starts on one line, no word alone on the last line, nothing cut off, in German and at 390 px too.
5. **Beside the best.** Next to the product you started from: what is calmer, clearer or more alive there?

What we hold against it, seen and approved by the user (2026-12-30): the storage and the backups as solid pictures, the machine and app pages, the help for reverse DNS.

## How a page holds still

A page may fill up bit by bit, and what happens may show while somebody looks. The room for it is there before (E-1360):

1. **What surely comes** keeps its room from the start: `holds` and `holdsAll` (`@cell/ui/holds`, shared by every surface) give a part the height it had when this person last saw it on this screen, else a guess. `Section`, `Head` and `Tile` take it as `hold`.
2. **What rarely comes** (a card, a warning, a line of news) keeps no empty room. It has one fixed area that is known for it, where it goes to the end and slides in; never a new box between two others. A line that comes and goes within seconds, such as "an app does not answer", stands at the end of the page: above a button it pushed it away from under a finger (E-1338).
3. **Small things** (a tick, a number, a badge) stand in a place of their own beside the text, drawn from the start, empty until known.
4. **What the headline needs is read together.** A headline that changes its mind moves the page and people's trust.
5. **Under a waiting sign stands nothing.** The rest of the page comes with it or after it, downwards.
6. **New numbers replace old ones in place.** While another period or filter loads, the old rows stay.

## How a form fills itself

Rules 14 to 18 came from measuring (E-1158): one sentence to the AI mostly worked, but whoever went the visible way by hand met long forms. The parts for it are in the kit of our own products (`kit/form` and `Say.svelte` in eigen-crm, copied by the others); the console follows the same way with its own.

1. **The sentence comes first**, typed or spoken, with an example a person would really say. The fields stand below from the start, so that nobody has to trust what they cannot see.
2. **Rules read while somebody types**, a model only what no rule could. Numbers and days are read by the program. No model there: the rules' part is done, and the form is an ordinary form.
3. **Only what they said goes in, and what is assumed says so**, beside the field's name, with the reason in a few words. Never made up: a field nobody spoke of and nothing suggests stays empty.
4. **What somebody set by hand stays**, whatever they say after it.
5. **Changing works the same**: "now €600 a month" changes one field and leaves the rest alone. There nothing is assumed over what stands.

## What products like ours put first

| Product | The page of one app or service opens with |
|---|---|
| Vercel | the production deployment, then the previews: "the two most important aspects of your projects" [14] |
| Render | its deploys: "Which commit is serving traffic? Did the deploy go through? If it didn't, what went wrong?" Roll back is right there [15] |
| AWS (Cloudscape) | name, deeds for the whole thing, a summary, then sections [10] |
| Shopify | what defines the thing in the wide column, status and summaries beside it; Delete among the secondary deeds, with a question [16] |

They agree: name and state, deeds at the top, **what runs now and whether the last change worked**, then the rest in named sections.

## How to rebuild a page

1. Write down who comes and for what, the most frequent first. Count for each how many presses it takes today and whether it begins on the first screen.
2. Give the frequent ones the top: a bar with their deeds, then at most three cards that answer their questions.
3. Everything else becomes a row in a group: name, value, one click to change it. A picture stays where it answers faster than words.
4. Cross out what stands there twice.
5. Count again, and let somebody who did not build it measure (`make problems`, [testing.md](testing.md)).

## Sources

Read on 2026-12-26. 7, 8 and 13 are the known reviews of their field; of 8 and 7 we checked the reference, not the whole text.

1. Kurosu, Kashimura 1995, [Apparent usability vs. inherent usability](https://chi1995.chistatic.hosting.acm.org/proceedings/shortppr/mk_bdy.htm)
2. Tractinsky 1997, [Aesthetics and apparent usability](https://chi1997.acm.org/proceedings/paper/nt.html), 293 students in three experiments
3. Nielsen Norman Group 2018, [Scrolling and attention](https://www.nngroup.com/articles/scrolling-and-attention/), 120 people, 130,000 fixations
4. Shopify, [Layout](https://shopify.dev/docs/apps/design-guidelines/layout)
5. Reinecke and others 2013, [Predicting users' first impressions](https://kgajos.seas.harvard.edu/papers/reinecke13aesthetics.pdf)
6. Tuch and others 2012, [Visual complexity and prototypicality](https://research.google/pubs/pub38315/), 59 and 82 people
7. Cowan 2001, [The magical number 4](https://pubmed.ncbi.nlm.nih.gov/11515286/)
8. Wagemans and others 2012, [A century of Gestalt psychology](https://pmc.ncbi.nlm.nih.gov/articles/PMC3482144)
9. Larson, Czerwinski 1998, [Memory, structure and scent](https://www.microsoft.com/en-us/research/publication/web-page-design-implications-memory-structure-scent-information-retrieval/)
10. AWS Cloudscape, [Details page](https://cloudscape.design/patterns/resource-management/details/details-page/)
11. AWS Cloudscape, [Details page with tabs](https://cloudscape.design/patterns/resource-management/details/details-page-with-tabs/); Nielsen Norman Group, [Tabs, used right](https://www.nngroup.com/articles/tabs-used-right/)
12. W3C, [Target size (minimum)](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html)
13. Proctor, Schneider 2018, [Hick's law for choice reaction time](https://www.pubmed.gov/28434379/)
14. Vercel, [Dashboard redesign](https://vercel.com/blog/dashboard-redesign)
15. Render, [Deploys page](https://render.com/blog/deploys-page)
16. Shopify, [Details template](https://shopify.dev/docs/api/app-home/latest/patterns/templates/details)
17. Google, [Optimize Cumulative Layout Shift](https://web.dev/articles/optimize-cls)
18. Baymard Institute 2024, [Checkout flow average form fields](https://baymard.com/blog/checkout-flow-average-form-fields): 11.3 fields shown, 8 needed
19. Nielsen Norman Group 2018, [Confirmation dialogs can prevent user errors](https://www.nngroup.com/articles/confirmation-dialog/)
20. W3C, [Redundant entry](https://www.w3.org/WAI/WCAG22/Understanding/redundant-entry.html)
