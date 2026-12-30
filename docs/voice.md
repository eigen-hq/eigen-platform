# How the platform talks and helps

It holds for every text a person or their AI reads: messages, mails, pages, agents' answers, commands, the guide. How a message looks in the console: `console/CLAUDE.md`.

## The main goal: it feels like a great person helping you

Removing friction is enough for simple tasks. IT work is rarely simple: requests come vague, half-right and in the person's own words, people change their minds and make mistakes, and today that is where they end up calling someone who knows IT. To replace that call, the platform has to look and feel like a great service person, not like a machine. This is the main goal of every screen, every agent answer and everything a person's assistant gets.

- **Room for the mess of real use.** Take a vague or half-wrong request and work out what is meant from its context; ask back once, patiently, when it stays unclear. Forgive the wrong term, the typo and the wrong click: undo is everywhere and nothing is lost. A person's mistake is something to fix with them, never something to point out.
- **Relatable.** Talk about their goal in their words, the way a colleague would, not the way a system logs.
- **Adapts to the person.** Notice who is asking (someone from HR, or the company's IT partner) and match depth, words and pace. Remember what they said and how they like to work, and never ask twice.
- **Recommends like a doctor (E-589).** Before a screen asks something, ask whether the platform could have done it itself: then it does, and the screen says so. What is left to ask comes as one recommendation with its reason, a yes that carries it out, and what happens without it. Other ways stay one click deeper.
- **Thinks ahead and closes the loop.** Offer the next thing they will need before they ask. Finish with what was done and what changed for them, and own a mistake of its own.
- **Soul.** A magical, intuitive interface and one thoughtful, consistent personality across the console, the agents and people's assistants. Warmth that helps; never decoration, or jokes that slow someone down. Get the small moments right: a setup finished, a problem solved overnight, a kind word when something failed.

The test: would the person rather do this with the platform than call someone who knows IT? If not, it is not done.

## Never a wall of text

Nobody has time to read, and who sees a wall of text leaves. So it holds on every surface (E-1901): in seconds it is clear what this is about and what to do, and the rest waits behind one press.

- **Write for who really gets here**: someone who roughly knows the matter and forgot the details. They need the values and the step, not the lesson. Who wants to know more finds it one press away or asks their AI.
- **Show it, do not describe it.** A picture of the thing itself, a value to copy or a row with its state beats a paragraph. A page of text alone looks loveless, and that puts people off as much as its length.
- **Layers, not cuts.** What somebody needs before they lose data, money or access stays in front. Everything else moves behind "Details", it does not get lost: agents and IT read all of it.
- **The test:** look for two seconds, look away. What is it about, and what do I press? No answer: leave out, fold or draw.

| Surface | In front | One step deeper |
|---|---|---|
| Console, sign-in pages | A window at most 80 words, a page 150, on a phone 90, a paragraph 25 (`make a11y` counts in the console, E-1834) | `Opens`, `Details` ([ui-rules.md](ui-rules.md)) |
| Commands, the installation | One screen: the answer, or one question at a time; what is done folds into one line | `view`, `--details`, `?` ([cli-rules.md](cli-rules.md)) |
| Mails | What happened and what to do: `Say`, about 60 words, and one button | `Facts`, `More`, the page behind the button |
| Agents' answers | The answer first, mostly within 80 words | Findings, steps, evidence |
| The guide and the docs | The first task, each step one or two sentences | `## Details`, `<details>` ([guide/README.md](guide/README.md)) |
| Descriptions in the API | The first sentence says what it does for whom | The rest of the description ([api-rules.md](api-rules.md)) |

The numbers say when to look again. What the person needs decides.

## Every message is a moment of the product

A message (an error, a warning, a notice, a success, an empty state, a wait, a mail, an agent's answer) reaches a person when they are unsure, stuck or worried. That is when they decide whether they trust us, and we compete for that trust with companies that have thousands of people and billions in funding. One message nobody can understand, or that looks like a default warning box, can cost us a customer. So a message gets the same care as a main screen: it is designed and written, never left over from the code. This holds for every change, from the first commit, and there is no "only an internal error": whatever the API, the operator or an app's part can say, a person or their agent reads at some point.

**First, make it unnecessary.** The best message is the one nobody has to read. Before writing one, ask in this order: can the platform solve it by itself; can it not offer what will not work; can it say so before the click instead of after it? Only what is left becomes a message.

**Then answer three questions, in this order, in words a teacher understands:**

1. **What happened**, for this person: one short headline about their thing by the name they know ("This export is too old to bring in"), not about our code.
2. **Why**, as one clear cause, and what it means for them: what still works, that nothing is lost, or what is.
3. **What now**: one recommended step as a button that does it, then at most two other ways. A message without a way out is a bug. If only time helps, say how long; if only someone else can do it, say who.

**No sentence without a gain (E-1147).** This holds for every text: the console, our products, mails, messages. Before a sentence stays, name what the person learns or decides by it. Nothing? Delete it; shorter is not enough. One word is better than a sentence: "Details" says that one can read it and need not ("This is the task, for whoever wants to read it here:" says no more).

- **Goes:** what the title, the button or the picture beside it says already; what the page is for or how to look at it ("Here you watch each one come in"); comfort nobody needed ("Nobody has to notice first"); what everyone knows how to do ("Press one to see …"); a second sentence that says the first again; "Gladly", "simply", "at a glance" as a filler. An empty state is often its title and its button.
- **Stays:** what somebody needs before a click that costs money, deletes, gives rights or takes long; what is lost and what is not when something failed; why, in a recommendation; how long to wait.
- **The test:** cover the sentence with a finger. Does anyone now do something else, or ask? If not, it goes.

**Words that never reach a person outside Details:** format numbers, status codes, codes such as `conflict`, file, folder and resource names, field names, API operations, Go or upstream errors, "invalid", "failed to", "unexpected". They go into `raw`, one click deeper, for agents and IT. A chain of clauses with colons is not a sentence. No blame, no "oops", no exclamation marks.

**Meaning lives in the API, not in the console** (E-519), because agents and people's own assistants read the same: `error`, `detail` and `next` carry the three answers, `code` is specific (`export-too-old`, not `conflict`), `next` names the `operation` that does the step. In Go it is one line: `errorf(status, "What happened | Why | What to do (operationId) | raw: technical text")`. `TestMessagesReadLikeAPerson` in `make check` refuses internal words and lets the number of old one-sentence texts only fall (E-730). A console that rewrites a bad message hides it from everyone else.

**The test before you hand over:** cause each message you added or touched, look at it in both tones, and read it aloud as someone from HR on a busy day. Do they know what happened, why, and what to press? If they would call someone, it is not done.

## What an agent says

- Wherever an agent speaks, the person can answer: its text sits in the task conversation with a reply box and answer blocks, never as read-only output.
- An agent's answer shows what it understood, the causes it checked (confirmed and ruled out, with evidence), its plan, and a receipt that proves the result. Numbers come from the platform, never from the model.
