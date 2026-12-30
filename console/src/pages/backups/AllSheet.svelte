<script lang="ts">
  // Every backup and setting (E-47, E-174, E-276, E-401, E-403): how long
  // backups stay, backing up now, the apps without a working backup, the
  // mailboxes, each app's last 14 days, the backups kept beyond the
  // retention, and the history day by day. The page's data, one level deeper.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { incomplete } from "../../lib/backup";
  import { logoKeys, mark } from "../../lib/logos";
  import { plainOf, plural, quoted } from "../../lib/text";
  import { ago, byDay, clock24, lastDays } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import DayMark from "../../ds/viz/DayMark.svelte";
  import { backedUp, gapLine, held, running } from "./backups";
  import Notice from "../../lib/ui/Notice.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];
  let {
    apps,
    backups,
    gaps,
    settings,
    configured,
    admin,
    onchanged,
  }: { apps: App[]; backups: Backup[]; gaps?: S["BackupGap"][]; settings?: S["BackupSettings"]; configured: boolean; admin: boolean; onchanged: () => Promise<void> } = $props();

  const at = (b: Backup) => b.completedAt ?? b.createdAt;
  const byName = $derived(new Map(apps.map((a) => [a.name, a])));
  const title = (name: string) => byName.get(name)?.title || name;
  const logo = (name: string) => {
    const a = byName.get(name);
    return a ? mark(logoKeys(a)) : undefined;
  };

  // One error line per action, with its retry.
  let tried = $state<Record<string, { error: unknown; again?: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
      await onchanged();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }

  // How long backups stay (E-174).
  const DAYS = [7, 14, 30, 60, 90, 180, 365];
  let editing = $state(false);
  let days = $state(30);
  let keep = $state(3);
  const near = (v: number, dir: 1 | -1) => (dir > 0 ? (DAYS.find((x) => x > v) ?? v) : (DAYS.findLast((x) => x < v) ?? v));
  function edit() {
    if (!settings) return;
    days = settings.retentionDays;
    keep = settings.keepCopies;
    editing = true;
  }
  const save = () =>
    act("days", async () => {
      must(await api.PUT("/v0/backup-settings", { body: { retentionDays: days, keepCopies: keep } }));
      editing = false;
    });

  // Back up several apps at once (E-401): every app by default.
  const backable = $derived(apps.filter(backedUp));
  let chosen = $state<string[]>([]);
  let started = $state<S["BackupBatch"] | null>(null);
  const pick = (name: string) => (chosen = chosen.includes(name) ? chosen.filter((x) => x !== name) : [...chosen, name]);
  const startBatch = (names: string[]) =>
    act("batch", async () => {
      started = must(await api.POST("/v0/backups", { body: names.length === backable.length ? {} : { apps: names } }));
      chosen = [];
      open = "";
    });
  const again = (app: string) =>
    act(`again:${app}`, async () => {
      must(await api.POST("/v0/backups", { body: { apps: [app] } }));
    });
  // The newest batch while it is fresh: what each app's backup came to.
  const batchName = $derived(backups.find((b) => b.batch)?.batch);
  const batchRows = $derived(batchName ? backups.filter((b) => b.batch === batchName).sort((x, y) => x.app.localeCompare(y.app)) : []);
  const batchFresh = $derived(batchRows.some((b) => running(b) || Date.now() - Date.parse(at(b)) < 864e5));
  const skipped = $derived(started && started.batch === batchName ? started.skipped : []);
  const tally = (k: "ok" | "live" | "bad") => batchRows.filter((b) => (k === "live" ? running(b) : k === "bad" ? b.phase === "Failed" : b.phase === "Completed")).length;

  // The own mail server's mailboxes (E-276), for admins; a cell without one answers 409.
  let mail = $state<S["MailBackup"] | null>(null);
  let mailFailed = $state<unknown>(null);
  async function loadMail() {
    if (!admin) return;
    try {
      const r = await api.GET("/v0/mail/backup");
      if (r.response.status === 409) return;
      mail = must(r);
      mailFailed = null;
    } catch (e) {
      mailFailed = e;
    }
  }
  $effect(() => void loadMail());
  const taken = (t: string) => new Date(t).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  const mailOk = $derived(!!mail?.at && !mail.error && Date.now() - Date.parse(mail.at) < 26 * 3600e3);
  let restoring = $state(false);
  let copyPick = $state("");
  let why = $state("");
  let restored = $state("");
  const restoreMail = () =>
    act("mail", async () => {
      const c = must(await api.POST("/v0/mail/restore", { body: { copy: copyPick, ...(why.trim() ? { reason: why.trim() } : {}) } }));
      restored = c.name;
      restoring = false;
    });

  // Each app's last 14 days: what the newest backup of each day came to.
  const marks = { ok: "backed up", part: "without the app's keys", warn: "failed", wait: "running", none: "no backup" } as const;
  const DAY = { ok: "ok", part: "part", warn: "miss", wait: "none", none: "none" } as const;
  // A new app only waits for its first one: nothing to look at.
  const without = $derived((gaps ?? []).filter((g) => g.state !== "new"));
  // What a press here can back up right away.
  const missing = $derived(without.filter((g) => !g.running && backable.some((a) => a.name === g.app)));
  const gapTag = { none: "No copy", failed: "Failed", late: "Late", incomplete: "Incomplete", new: "New" } as const;
  const markOf = (b?: Backup): keyof typeof marks => (!b ? "none" : running(b) ? "wait" : b.phase === "Failed" ? "warn" : incomplete(b) ? "part" : "ok");
  const perApp = $derived(
    [...apps]
      .sort((x, y) => (x.title || x.name).localeCompare(y.title || y.name))
      .map((a) => {
        const own = backups.filter((b) => b.app === a.name);
        return { app: a, count: own.length, ended: own.find((b) => !running(b)), copy: own.find((b) => b.phase === "Completed"), days: lastDays(own, at, 14).map((d) => ({ day: d.day, mark: markOf(d.items[0]) })) };
      }),
  );
  let open = $state("");
  const failedNow = $derived(batchFresh ? tally("bad") : 0);
  let allApps = $state(false);

  // Backups kept beyond the retention (E-403).
  const kept = $derived(backups.filter((b) => b.keep));
  const setKeep = (b: Backup, on: boolean) =>
    act(`keep:${b.name}`, async () => {
      const p = { params: { path: { name: b.name } } };
      must(on ? await api.PUT("/v0/backups/{name}/keep", p) : await api.DELETE("/v0/backups/{name}/keep", p));
    });
  const keepNote = (b: Backup) =>
    b.formerTarget ? "on the former target, which I no longer prune" : b.keepMessage ? `the target does not hold the mark yet: ${plainOf(b.keepMessage)}` : b.kept ? (b.reason ?? "kept") : "marking it in the target …";

  // The history, a day per line; a day that needs a look opens by itself.
  const HISTORY = 60;
  const history = $derived(byDay(backups.slice(0, HISTORY), at));
  const phases = { "": "waiting", Pending: "waiting", Running: "running", Completed: "done", Failed: "failed" } as const;
</script>

{#snippet appLead(name: string, size = 32)}<AppIcon title={title(name)} mark={logo(name)} {size} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}

{#snippet stay()}
  {#if settings}
    <Row icon="backup" title={`${settings.retentionDays} days`} note={`and each app's newest ${plural(settings.keepCopies, "backup")} however old`}>
      {#snippet trail()}{#if admin && !editing}<button class="b" onclick={edit}>Change</button>{/if}{/snippet}
    </Row>
    {#if editing}
      <div class="pline0 ask">
        <span class="cap2">Days</span>
        <Stepper value={`${days} days`} label="Days" down={() => (days = near(days, -1))} up={() => (days = near(days, 1))} min={days <= 7} max={days >= 365} />
      </div>
      <div class="pline0 ask">
        <span class="cap2">Newest backups kept however old</span>
        <Stepper value={String(keep)} label="Newest backups kept" down={() => (keep = Math.max(1, keep - 1))} up={() => (keep = Math.min(100, keep + 1))} min={keep <= 1} max={keep >= 100} />
      </div>
      <p class="hint ask">Older backups go for good: an app's files with its next backup, its database within 30 minutes.</p>
      <div class="pact ask"><button class="b p" disabled={doing === "days"} onclick={save}>Save</button><button class="b" onclick={() => (editing = false)}>Cancel</button></div>
      {@render failure("days")}
    {/if}
  {:else}
    <p class="hint">I could not read this just now.</p>
  {/if}
{/snippet}

{#snippet go()}
  {#if missing.length}<button class="b p" disabled={doing === "batch"} onclick={() => startBatch(missing.map((g) => g.app))}>{missing.length === 1 ? `Back up ${title(missing[0]!.app)} now` : `Back up these ${missing.length} now`}</button>{/if}
  <button class="b" disabled={doing === "batch"} onclick={() => startBatch(backable.map((a) => a.name))}>Back up every app</button>
{/snippet}

{#snippet now()}
  <div class="chips" role="group" aria-label="Which apps">
    {#each backable as a, i (i)}
      <button type="button" class:on={chosen.includes(a.name)} aria-pressed={chosen.includes(a.name)} onclick={() => pick(a.name)}>{@render appLead(a.name, 20)}{a.title || a.name}</button>
    {/each}
  </div>
  <div class="pact"><button class="b p" disabled={doing === "batch" || !chosen.length} onclick={() => startBatch(chosen)}>{chosen.length ? `Back up ${plural(chosen.length, "app")}` : "Pick an app"}</button></div>
{/snippet}

{#snippet ran()}
  {#if admin && batchName && batchFresh}
    {@const live = tally("live")}
    {@const bad = tally("bad")}
      <Notice kind={live ? "wait" : bad ? "care" : "done"}>
        {live ? `Backing up ${plural(batchRows.length, "app")}: ${tally("ok")} done` : bad ? `${bad} of ${batchRows.length} backups failed` : `${plural(batchRows.length, "app")} backed up`}, started {ago(batchRows[0]!.createdAt)}.
      </Notice>
  {/if}
{/snippet}

{#snippet stuck()}
      {#each batchRows.filter((b) => b.phase === "Failed") as b (b.name)}
        <Row title={title(b.app)} note={plainOf(b.message) || "failed"}>
          {#snippet lead()}{@render appLead(b.app)}{/snippet}
          {#snippet trail()}{#if admin}<button class="b" disabled={doing === `again:${b.app}`} onclick={() => again(b.app)}>Try again</button>{/if}{/snippet}
        </Row>
        {@render failure(`again:${b.app}`)}
      {/each}
      {#each batchRows.filter(held) as b (b.name)}
        <Row title={title(b.app)} note={held(b)}>
          {#snippet lead()}{@render appLead(b.app)}{/snippet}
        </Row>
      {/each}
      {#each skipped as k (k.app)}
        <Row title={title(k.app)} note={`skipped: ${k.reason}`} off>
          {#snippet lead()}{@render appLead(k.app)}{/snippet}
        </Row>
      {/each}
{/snippet}

{#snippet none()}
    {#each without as g (g.app)}
      <Row title={title(g.app)} note={gapLine(g)} href={`/apps/${encodeURIComponent(g.app)}`}>
        {#snippet lead()}{@render appLead(g.app)}{/snippet}
        {#snippet trail()}{#if g.running}<span class="cflag warn"><i></i>Backing up</span>{:else}<span class="bad"><Icon name="warn" size={14} />{gapTag[g.state]}</span>{/if}{/snippet}
      </Row>
    {/each}
  {/snippet}

{#snippet boxes()}
    {#if mailFailed}<Failure error={mailFailed} doing="loading the mail backup" onretry={loadMail} />{/if}
    {#if mail}
      <Row icon="mail" title={mail.at ? `Backed up ${ago(mail.at)}` : "Not backed up yet"} note={mail.error && mail.at === mail.tried ? plainOf(mail.error) : mail.error && mail.tried ? `The last upload failed ${ago(mail.tried)}: ${plainOf(mail.error)}` : mail.copies.length ? `${plural(mail.copies.length, "copy", "copies")}, the oldest from ${taken(mail.copies.at(-1)!.taken)}` : "The first copy goes up the night after the mail server started."}>
        {#snippet trail()}{#if mail?.copies.length && !restoring}<button class="b" onclick={() => ((copyPick = mail!.copies[0]!.name), (why = ""), (restoring = true))}>Restore a copy</button>{:else if mailOk}<Ok text="nightly" />{/if}{/snippet}
      </Row>
      {#if restored}<Notice>The mailboxes go back to the copy. <a class="lk" href={`/changes/${encodeURIComponent(restored)}`}>Follow it ›</a></Notice>{/if}
      {#if restoring}
        <div class="chips plain" role="group" aria-label="Which copy">
          {#each mail.copies as k, i (i)}
            <button type="button" class:on={copyPick === k.name} aria-pressed={copyPick === k.name} onclick={() => (copyPick = k.name)}>{taken(k.taken)}</button>
          {/each}
        </div>
        <label class="ask">Why, optional<input bind:value={why} maxlength="200" autocomplete="off" /></label>
        <p class="hint ask">Every mailbox goes back to this copy; mail that came after it is lost. The mail server stops for a few minutes while other servers hold mail for it. If it does not start, I go back to the mailboxes as they are now.</p>
        <div class="pact ask"><button class="b p" disabled={doing === "mail" || !copyPick} onclick={restoreMail}>Restore this copy</button><button class="b" onclick={() => (restoring = false)}>Cancel</button></div>
        {@render failure("mail")}
      {/if}
    {/if}
  {/snippet}

{#snippet byApp()}
  {#each allApps ? perApp : perApp.slice(0, 8) as p (p.app.name)}
    {@const rt = p.app.restoreTest}
    <Row
      title={p.app.title || p.app.name}
      note={p.count === 0 ? "no backup yet" : [plural(p.count, "backup"), rt && (rt.passed ? `restore tested ${ago(rt.at)}` : `restore test failed ${ago(rt.at)}`)].filter(Boolean).join(" · ")}
      href={`/apps/${encodeURIComponent(p.app.name)}`}
    >
      {#snippet lead()}{@render appLead(p.app.name)}{/snippet}
      {#snippet trail()}
        <span class="days" role="img" aria-label={`The last 14 days: ${p.days.filter((x) => x.mark === "ok").length} backed up, ${p.days.filter((x) => x.mark === "warn").length} failed`}>
          {#each p.days as x, i (x.day)}<DayMark state={DAY[x.mark]} p={i / Math.max(1, p.days.length - 1)} size={14} title="{x.day}: {marks[x.mark]}" />{/each}
        </span>
        <time>{p.ended ? ago(at(p.ended)) : "never"}</time>
      {/snippet}
    </Row>
  {/each}
  {#if perApp.length > 8}<p class="more"><button class="lk" onclick={() => (allApps = !allApps)}>{allApps ? "Fewer" : `All ${perApp.length} apps`} ›</button></p>{/if}
{/snippet}

{#snippet keeps()}
    {#each kept as b (b.name)}
      <Row title={`${title(b.app)}, ${at(b).slice(0, 10)}`} note={keepNote(b)}>
        {#snippet lead()}{@render appLead(b.app)}{/snippet}
        {#snippet trail()}{#if admin}<button class="b" disabled={doing === `keep:${b.name}`} onclick={() => setKeep(b, false)}>Release</button>{/if}{/snippet}
      </Row>
      {@render failure(`keep:${b.name}`)}
    {/each}
  {/snippet}

{#snippet days_()}
  {#each history as g (g.key)}
    {@const bad = g.items.filter((b) => b.phase === "Failed").length}
    {@const live = g.items.filter(running).length}
    {@const part = g.items.filter(incomplete).length}
    <details>
      <summary class="prow">
        <span class="mt neu"><Icon name="backup" /></span>
        <span class="nm">{g.day}<small>{[`${g.items.length - bad - live - part} backed up`, live && `${live} running`, part && `${part} without keys`, bad && `${bad} failed`].filter(Boolean).join(" · ")}</small></span>
        <span class="tr"><span class="stack">{#each [...new Set(g.items.map((b) => b.app))].slice(0, 6) as name, i (i)}{@render appLead(name, 22)}{/each}</span><span class="chev"><Icon name="caret" size={14} /></span></span>
      </summary>
      {#each g.items as b, i (i)}
        {@const hooks = (b.hooks ?? []).filter((h) => h.phase === "Skipped" || h.phase === "Waiting" || (h.phase === "Failed" && b.phase !== "Failed"))}
        <Row title={title(b.app)} note={[clock24(at(b)), held(b) || b.reason, incomplete(b) && "without its keys", ...hooks.map((h) => h.phase === "Waiting" ? `after it, ${h.name} follows once the app runs` : `${h.when === "before" ? "before" : "after"} it, ${h.name} ${h.phase === "Failed" ? "failed" : "was skipped"}`)].filter(Boolean).join(" · ")}>
          {#snippet lead()}{@render appLead(b.app)}{/snippet}
          {#snippet trail()}
            {#if b.keep}<Ok text="kept" />{:else if admin && b.phase === "Completed" && !b.formerTarget}<button class="b" disabled={doing === `keep:${b.name}`} onclick={() => setKeep(b, true)}>Keep</button>{/if}
            {#if b.phase === "Failed"}<span class="bad"><Icon name="warn" size={14} />failed</span>{:else if b.phase !== "Completed"}<span class="okm">{phases[b.phase]}</span>{/if}
          {/snippet}
        </Row>
        {#if b.phase === "Failed" && b.message}<div class="tf"><Failure error={quoted(`The backup of ${title(b.app)} failed.`, b.message)} doing={`the backup of ${title(b.app)}`} onretry={admin ? () => again(b.app) : undefined} /></div>{/if}
        {@render failure(`keep:${b.name}`)}
      {/each}
    </details>
  {:else}
    <p class="hint">No backup ran yet.</p>
  {/each}
{/snippet}

<Glance says={without.length ? `${without.length === 1 ? `${title(without[0]!.app)} has` : `${without.length} apps have`} no working backup.` : "Every app has a working backup."} acts={admin && configured && backable.length ? go : undefined}>
  {@render failure("batch")}
  {@render ran()}
  <Opens
    bind:open
    lines={[
      admin && batchFresh && batchRows.some((b) => b.phase === "Failed" || held(b)) && { key: "stuck", icon: "warn", name: "What did not work", is: failedNow ? plural(failedNow, "backup") : "waiting", tone: "warn", body: stuck },
      without.length > 0 && { key: "none", icon: "warn", name: "Without a working backup", is: plural(without.length, "app"), tone: "warn", body: none },
      { key: "byApp", icon: "apps", name: "By app, the last 14 days", is: plural(perApp.length, "app"), body: byApp },
      { key: "days", icon: "calendar", name: "Day by day", is: history.length ? plural(history.length, "day") : "none yet", body: days_ },
      admin && configured && backable.length > 0 && { key: "now", icon: "backup", name: "Back up some apps", is: "you pick them", body: now },
      (!!mail || !!mailFailed) && { key: "boxes", icon: "mail", name: "Mailboxes", is: mailFailed ? "not read" : mail?.at ? ago(mail.at) : "none yet", tone: mail && !mailOk && mail.at ? "warn" : undefined, body: boxes },
      { key: "stay", icon: "clock", name: "How long they stay", is: settings ? plural(settings.retentionDays, "day") : "not known", body: stay },
      kept.length > 0 && { key: "keeps", icon: "lock", name: "Kept beyond the retention", is: plural(kept.length, "backup"), body: keeps },
    ]}
  />
</Glance>

<style>
  .hint,
  .more {
    margin: 4px 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
  }
  .ask {
    padding-left: 44px;
  }
  .tf {
    padding: 0 0 8px 44px;
  }
  label.ask {
    display: grid;
    gap: 4px;
    margin: 4px 0 8px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  input {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
  }
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--warn-ink);
    white-space: nowrap;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 4px 0 8px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 6px;
    border: 1px solid var(--line);
    border-radius: var(--r-pill);
    background: var(--surface);
    font: inherit;
    font-size: var(--t-cap);
    color: var(--t2);
    cursor: pointer;
  }
  .chips.plain button {
    padding: 0 12px;
  }
  .chips button.on {
    border-color: var(--ink);
    color: var(--ink);
    font-weight: 600;
  }
  .days {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  time {
    min-width: 72px;
    text-align: right;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  details summary {
    list-style: none;
    cursor: pointer;
  }
  details summary::-webkit-details-marker {
    display: none;
  }
  details + details summary,
  details[open] + details summary {
    border-top: 1px solid var(--hl);
  }
  .stack {
    display: inline-flex;
  }
  .stack > :global(*) {
    margin-left: -6px;
  }
  .chev {
    display: inline-grid;
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  details[open] .chev {
    rotate: 180deg;
  }
  details :global(.prow) {
    padding-left: 0;
  }
  @media (max-width: 720px) {
    .ask,
    .tf {
      padding-left: 0;
    }
    .chips {
      margin-left: 0;
    }
    .days {
      display: none;
    }
  }
</style>
