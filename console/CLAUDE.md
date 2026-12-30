# The console

Read [docs/ui-rules.md](../docs/ui-rules.md) before you build or change a page, a window or a form: its rules, "The frame of a page", and "Look at it before you show it". Its texts follow docs/voice.md (below; not there? read it first). What follows is what is only true here.

- The visual system is in E-552 and the entries that amend it: alive, not calm (E-584: the map and the knowledge move, motion springs and answers the pointer, nothing linear; E-587: bars and lines are pictures of light); healthy states stay cool, red is only for what is down or under attack now, orange for what is tight or failed in part, and what waits for a person is neutral (E-1780); everything stands still with motion off. Both tones, a phone at 390 px (E-592), keyboard and screen reader basics (`make a11y`, E-594).
- Take what is there before you build: the kit `@cell/ui`, the frame and the windows in `src/ds/page` (`Front`, `Need`, `Offers`, `More`, `Glance`, `Opens`, `Details`), the pictures in `src/ds/viz`.
- **It looks like our product, not like a framework.** Messages come from the console's one family: `Failure.svelte` for what did not work (the agent's face with the fitting mood, a headline to read at a glance, the way out as the main button, an agent who fixes it with the person right there) and `Notice.svelte` for a line of news (done, under way, good to know). Need more? Extend them. No yellow box with a warning triangle, no second message style beside it, no bare red line of text. Color says how serious it is and nothing else: most messages stay neutral.
- Every word has its German in `i18n/`, and a new label or page its line in `docs/guide`.

**Look:** `make look RUN=Backups` takes every page and window with that in its name, `PAGE=/apps/nextcloud` any address: dark, light and on a phone, into `.look/`. `CELL_LANG=de` for German, `MOCK_ROLE=auditor` or `MOCK_NEW=1` for another person or a new cell (`mock/server.ts`). A new window gets its line in `a11y/places.ts`; then `make look`, `make a11y` and the word count know it.

@../docs/voice.md
