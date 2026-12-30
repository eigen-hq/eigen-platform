# Rules for the API

The API is a product of its own: the console, `eigen`, every agent, people's own assistants and other companies' programs meet the platform there (E-1900). The bar is Stripe's: whoever knows one operation guesses the next. How messages read is in [voice.md](voice.md), what is open to AI in guardrail 14 ([guardrails.md](guardrails.md)). Where a rule gets in the way of whoever calls, they win; the pull request says why.

## Shape

1. **Start with the call, not with the table.** Write down what somebody wants, then the one call that does it, as a line one could run. If it takes three calls, the API lacks one.
2. **The words people use**, the same in the console, in `eigen` and here. No word of the mechanism underneath when people have one for it.
3. **A path names things**: plural, small letters, hyphens (`/v0/backup-places`). What belongs to a thing stands under it (`/v0/apps/{name}/backups`), what is the caller's own under `/v0/me`. A deed that is more than making, changing or removing is a `POST` under its thing: `/v0/apps/{name}/restart`.
4. **An operation is a verb and a noun**: `getApp` reads one, `listApps` many, `findOperation` and `searchContext` answer a question; `createBackup`, `setAccess`, `removeUser`. One verb for one deed: look at what the operations beside it are called.
5. **Setting the same thing twice does no harm.** `PUT` and `DELETE` say how it should be, not what to do once more.

## Fields

6. **One name for one thing, everywhere.** Before you name a field, search the contract for the one that means the same.
7. **A moment ends in `At`** (`createdAt`, `expiresAt`), in UTC. `at` alone is when the thing itself happened; `since`, `until`, `from` and `to` bound a span.
8. **A number says what it counts.** Sizes are bytes. A time span has its unit in the name (`minutes`, `last24h`). Money stands beside its `currency`.
9. **True means what the name says** (`paused`, `ready`), never the opposite of it (`notReady`). Three states are a word, not two switches.
10. **Left out means not known or not there**, and the description says which. No empty text and no zero in its place.

## Answers

11. **An answer is ready to use.** What every client would work out again (may this person decide it, does it fit, how does it stand in a sentence) the API says itself: `mayDecide`, `fits`, `says`. A client with logic of its own is an API that lacks a field.
12. **Whoever changes something gets back how it stands now**: 200 or 201 with the thing, 202 when it goes on or waits for a yes, 204 only when nothing is left to show.
13. **A list without end has `limit` and `before` from its first day.** Adding them later leaves out things for everyone who does not know of them.
14. **As short as the choice needs.** A list gives what one chooses by, the single thing the rest. An AI pays for every line, and a person waits for it.
15. **A failure is an answer too** (E-519, E-730): what happened, why, which operation solves it, and a `code` of its own.

## Words

16. **The first sentence of a description says what it does for whom**, in words an AI finds it by; `x-asked` holds how people ask for it (E-1201). Then only what one cannot guess: what waits for a yes, what cannot be undone, what is left out.

## Look at it

- `make look CLI="api show createBackup"` shows an operation as somebody who works with it reads it. Read that and nothing else: could you call it?
- Then call it: the answer of the test or of `make console-mock` as whole JSON, not only the field you built. Read it aloud as a sentence. What is there twice, what needs a second call, what does nobody know without the code?
- Ask for it in three everyday sentences (a line each in `TestFindsWhatPeopleMean`): does it come first?

## What a test holds

`TestNamesFollowTheRules` in `api/` checks 3, 4 and 7. What was there before stands in `api/style_known.txt` and only gets fewer: meet one of them in your work and give it its name, with everything that calls it, since there are no users yet (E-226). `TestEverythingIsOpenToAI`, `TestMessagesReadLikeAPerson` and the check of every answer against the contract are in `internal/api`.

## Learned from

Google's [API Improvement Proposals](https://google.aip.dev/general), where a small [linter](https://linter.aip.dev/) holds what a program can judge and people judge the rest ([names of times](https://google.aip.dev/142), [lists in pages from the start](https://google.aip.dev/158)); [Stripe](https://docs.stripe.com/api) (the same shape for everything, errors one can act on). Read on 2026-12-30.
