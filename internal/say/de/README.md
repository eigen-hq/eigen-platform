# What the platform says, in German

The code is written in English. What of it reaches a person (an answer of the API, what the operator found, a mail) is said in their language when it leaves (E-1134). Its German stands here, one file per Go file: `internal/api/rules.go` has its words in `api/rules.go.txt`. What several files say stands once in `common.txt`.

You wrote or changed a sentence: `go run ./internal/say/words` puts it here with a `?` below. Put its German there, then `go test ./internal/say/...`. The English line comes from the code; change it there, never here.

```
// {why}: it ran out of memory | it starts | …
{title} does not answer, because {~why}
  {title} antwortet nicht: {why}
```

- The line with two spaces is the German. `?` waits, `=` stays English: a name, or what only agents and programs read.
- `// {why}: …` says what an argument can be.
- Every argument has to be in the German, wherever it fits, with the same name and without its sign.

| In the English | It holds |
|---|---|
| `{title}` | a name, or what somebody else wrote: it stays as it is |
| `{#n}` | a number: 1.5 becomes 1,5 |
| `{@left}` | a time or how long: `3 days` becomes `3 Tage`, behind "in" or "seit" `3 Tagen` |
| `{&names}`, `{/names}` | a list with "and" or "or" |
| `{~why}` | words of the platform's own, which have their German here too; also `{&~parts}`, `{/~parts}` |

German often needs another form for one value. Then the argument chooses, and the last way without a `=` holds for all others:

```
{#n} apps are paused.
  {n|1=Eine App ist|{n} Apps sind} pausiert.
Remove {~what} of {title}
  {what|the key=Den Schlüssel|the file=Die Datei|{what}} von {title} entfernen
```

A page to read from top to bottom (the emergency sheet, the summary of the audit evidence) has its words in `internal/api/papers/<name>.de.html`: change both languages together.

## So that a sentence is found

- Write it in one piece, with `fmt.Sprintf` or `+`: a sentence glued together from halves has no German for its halves. For numbers there is `count(n, "app", "apps")`, for lists `cell.AndList`.
- What others wrote stands behind a colon or in quotes. Then it is clear where the platform's words end.
- A sentence with less than three words of its own (`{name} is locked`) is found only with a name in it: more words around the name make it safer.
- The field it goes out in says whose words it holds: `said:"platform"`, or `said:"mixed"` where people, agents or apps write too. There a text changes only if all of it is the platform's. A test names the fields that say nothing.
- A failure whose headline has no German stays English as a whole. The three parts of a message (what happened, why, what to do) are three sentences here.

## How it sounds

As the console does: [`console/i18n/README.md`](../../../console/i18n/README.md). Du, short sentences, what one would say across a desk. The words for things are the same as there: Sicherheitslücke, Wächter, Manifest, Server.
