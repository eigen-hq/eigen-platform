<script lang="ts">
  // Where the backups go (E-47) and what was backed up: the target and its
  // last check, how long copies stay (E-174), each app's last copy, and the
  // copies newest first. Admins
  // set an S3 bucket, a Storage Box or SFTP server, a WebDAV folder or an
  // SMB share; the cell checks a new target before it uses it.
  // Shows only what the API delivers.
  import Failure from "../lib/ui/Failure.svelte";
  import { onMount } from "svelte";
  import { api, applied, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { checking, emptyForm, hetznerEndpoint, hetznerRegions, incomplete, kindTitle, plainHttp, protocols, requestOf, shown, storageBoxHost } from "../lib/backup";
  import { andList } from "../lib/deploy";
  import { lastBackup } from "../lib/home";
  import { follow } from "../lib/live";
  import { newest, STALE } from "../lib/newest";
  import { itemPath } from "../lib/route";
  import { ago, byDay, clock24, lastDays } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import GuideHelp from "./GuideHelp.svelte";
  import MoveOut from "./MoveOut.svelte";

  type App = components["schemas"]["App"];
  type Backup = components["schemas"]["Backup"];
  type Target = components["schemas"]["BackupTarget"];
  type Settings = components["schemas"]["BackupSettings"];
  type Gap = components["schemas"]["BackupGap"];
  type MailBackup = components["schemas"]["MailBackup"];
  type Batch = components["schemas"]["BackupBatch"];

  let { admin }: { admin: boolean } = $props();
  let polled = $state<Target | null>(null);
  // The answer to the admin's request, until a poll shows that check or a later one.
  let asked = $state<Target | null>(null);
  let apps = $state<App[] | null>(null);
  let backups = $state<Backup[]>([]);
  // The apps without a working backup, by the rule of the health warnings (E-263).
  let gaps = $state<Gap[] | null>(null);
  let failed = $state<unknown>("");
  let failedCopies = $state<unknown>("");

  // Two loaders, each with its own guard, so one never drops the other's answer.
  const guardTarget = newest();
  async function loadTarget() {
    try {
      const answer = await guardTarget(api.GET("/v0/backup-target"));
      if (answer === STALE) return;
      polled = must(answer);
      failed = "";
    } catch (e) {
      failed = e;
    }
  }
  const guardCopies = newest();
  async function loadCopies() {
    try {
      const answer = await guardCopies(
        (async () => {
          const [listed, all, gapped] = await Promise.all([api.GET("/v0/apps"), api.GET("/v0/backups"), api.GET("/v0/backup-gaps")]);
          return { list: must(listed), b: must(all), gaps: must(gapped) };
        })(),
      );
      if (answer === STALE) return;
      apps = answer.list.sort((x, y) => (x.title || x.name).localeCompare(y.title || y.name));
      backups = answer.b.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      gaps = answer.gaps;
      failedCopies = "";
    } catch (e) {
      failedCopies = e;
    }
  }

  // How long copies stay (E-174); only an admin changes it, here.
  let settings = $state<Settings | null>(null);
  let failedSettings = $state<unknown>("");
  async function loadSettings() {
    try {
      settings = must(await api.GET("/v0/backup-settings"));
      failedSettings = "";
    } catch (e) {
      failedSettings = e;
    }
  }
  let days = $state(30);
  let copies = $state(3);
  let editingDays = $state(false);
  let savingDays = $state(false);
  let daysError = $state<unknown>("");
  function editDays() {
    if (!settings) return;
    days = settings.retentionDays;
    copies = settings.keepCopies;
    daysError = "";
    editingDays = true;
  }
  async function saveDays(e: SubmitEvent) {
    e.preventDefault();
    if (savingDays) return;
    savingDays = true;
    daysError = "";
    try {
      settings = must(await api.PUT("/v0/backup-settings", { body: { retentionDays: days, keepCopies: copies } }));
      editingDays = false;
    } catch (err) {
      daysError = err;
    } finally {
      savingDays = false;
    }
  }

  // The own mail server's mailboxes (E-276), for admins: the nightly upload
  // and the copies an admin restores from. A cell without one has none (409).
  let mail = $state<MailBackup | null>(null);
  let failedMail = $state<unknown>("");
  async function loadMail() {
    if (!admin) return;
    try {
      const r = await api.GET("/v0/mail/backup");
      if (r.response.status === 409) return;
      mail = must(r);
      failedMail = "";
    } catch (e) {
      failedMail = e;
    }
  }
  let restoring = $state(false);
  let pick = $state("");
  let restoreWhy = $state("");
  let restoreBusy = $state(false);
  let restoreError = $state<unknown>("");
  let restored = $state("");
  function openRestore() {
    pick = mail?.copies[0]?.name ?? "";
    restoreWhy = restoreError = "";
    restoring = true;
  }
  // Records the change and approves it: the confirmed form is the admin's decision.
  async function restore(e: SubmitEvent) {
    e.preventDefault();
    if (restoreBusy || !pick) return;
    restoreBusy = true;
    restoreError = "";
    try {
      const change = must(await api.POST("/v0/mail/restore", { body: { copy: pick, ...(restoreWhy.trim() ? { reason: restoreWhy.trim() } : {}) } }));
      must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: change.name } }, body: { revision: change.revision ?? "" } }));
      restored = change.name;
      restoring = false;
    } catch (err) {
      restoreError = err;
    } finally {
      restoreBusy = false;
    }
  }
  const taken = (t: string) => new Date(t).toLocaleString(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  let mailOk = $derived(!!mail?.at && !mail.error && Date.now() - Date.parse(mail.at) < 26 * 3600 * 1000);

  let target = $derived(shown(polled, asked));
  let busy = $derived(checking(target));
  const running = (b: Backup) => b.phase === "" || b.phase === "Pending" || b.phase === "Running";
  let copying = $derived(backups.some(running));
  onMount(() => {
    void loadTarget();
    void loadCopies();
    void loadSettings();
    void loadMail();
  });
  // Quick while a check or a backup runs, slow otherwise.
  $effect(() => {
    const t = setInterval(loadTarget, busy ? 2500 : 15000);
    return () => clearInterval(t);
  });
  $effect(() => {
    const t = setInterval(loadCopies, copying ? 5000 : 15000);
    return () => clearInterval(t);
  });
  // A backup or restore that changes reloads the copies at once.
  $effect(() => {
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(loadCopies, 300);
      },
      () => {},
    );
    return () => {
      clearTimeout(soon);
      stop();
    };
  });

  // Back up several apps at once (E-401), for admins: every app by default.
  // The result per app is each backup's own, found by the batch's name.
  let choosing = $state(false);
  let chosen = $state<string[]>([]);
  let batchBusy = $state(false);
  let batchError = $state<unknown>("");
  let started = $state<Batch | null>(null);
  let backable = $derived((apps ?? []).filter((a) => !a.owner && !a.copyOf));
  function openBatch() {
    chosen = backable.map((a) => a.name);
    batchError = "";
    choosing = true;
  }
  async function startBatch(e: SubmitEvent) {
    e.preventDefault();
    if (batchBusy || !chosen.length) return;
    batchBusy = true;
    batchError = "";
    try {
      started = must(await api.POST("/v0/backups", { body: chosen.length === backable.length ? {} : { apps: chosen } }));
      choosing = false;
      void loadCopies();
    } catch (err) {
      batchError = err;
    } finally {
      batchBusy = false;
    }
  }
  // "Try again" under a failed backup: a new backup of that app (E-520).
  async function again(app: string) {
    failedCopies = "";
    try {
      must(await api.POST("/v0/backups", { body: { apps: [app] } }));
      void loadCopies();
    } catch (e) {
      failedCopies = e instanceof Error ? e.message : String(e);
    }
  }
  // The newest batch, for a day: what each app's backup came to.
  let batchName = $derived(backups.find((b) => b.batch)?.batch);
  let batchRows = $derived(batchName ? backups.filter((b) => b.batch === batchName).sort((x, y) => x.app.localeCompare(y.app)) : []);
  let batchFresh = $derived(batchRows.some((b) => running(b) || Date.now() - Date.parse(at(b)) < 24 * 3600 * 1000));
  let skipped = $derived(started && started.batch === batchName ? started.skipped : []);
  const tally = (phase: "ok" | "live" | "bad") =>
    batchRows.filter((b) => (phase === "live" ? running(b) : phase === "bad" ? b.phase === "Failed" : b.phase === "Completed")).length;

  let form = $state(emptyForm());
  let editing = $state(false);
  let sending = $state(false);
  let formError = $state<unknown>("");

  function close() {
    editing = false;
    form.secretKey = form.password = form.privateKey = "";
    formError = "";
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (sending) return;
    sending = true;
    formError = "";
    try {
      asked = applied(await api.PUT("/v0/backup-target", { body: requestOf(form) }));
      close();
    } catch (err) {
      formError = err;
    } finally {
      sending = false;
    }
  }

  const phases = { "": "Waiting to start", Pending: "Waiting to start", Running: "Running", Completed: "Done", Failed: "Failed" } as const;
  const word = (b: Backup) => (incomplete(b) ? "Incomplete" : phases[b.phase]);
  const tone = (b: Backup) => (b.phase === "Failed" || incomplete(b) ? "warn" : b.phase === "Completed" ? "ok" : "neutral");
  const at = (b: Backup) => b.completedAt ?? b.createdAt;
  let check = $derived(target?.check);
  // The cell's own hourly check of the target in use (E-262).
  let recheck = $derived(target?.configured && target.recheck?.target === target.where ? target.recheck : undefined);
  let failing = $derived(recheck?.state === "failed");
  let last = $derived(lastBackup(backups));
  let titles = $derived(new Map((apps ?? []).map((a) => [a.name, a.title || a.name])));
  let byName = $derived(new Map((apps ?? []).map((a) => [a.name, a])));
  const title = (name: string) => titles.get(name) ?? name;

  // Per app: the newest backup (it may still run) and the newest that ended.
  let perApp = $derived(
    (apps ?? []).map((a) => {
      const own = backups.filter((b) => b.app === a.name);
      return { app: a, count: own.length, now: own.find(running), ended: own.find((b) => !running(b)), copy: own.find((b) => b.phase === "Completed"), days: lastDays(own, at, DAYS).map((d) => ({ day: d.day, mark: mark(d.items[0]) })) };
    }),
  );
  // One mark per day: what the newest backup of that day came to.
  const DAYS = 14;
  const marks = { ok: "backed up", part: "incomplete, without the app's keys", warn: "failed", wait: "running", none: "no backup" } as const;
  const mark = (b: Backup | undefined): keyof typeof marks => (!b ? "none" : running(b) ? "wait" : b.phase === "Failed" ? "warn" : incomplete(b) ? "part" : "ok");
  const count = (list: { mark: string }[], m: string) => list.filter((d) => d.mark === m).length;

  let lede = $derived.by(() => {
    if (!target) return "";
    const copy = last ? (last.ok ? `Last copy ${ago(last.at)}.` : `The last backup failed, ${ago(last.at)}.`) : apps ? "No copy yet." : "";
    const where = target.configured ? (target.where ? `Copies go to ${target.where}.` : "") : "Without a target nothing leaves the cell.";
    return [copy, where].filter(Boolean).join(" ");
  });
  const HISTORY = 60;

  // Backups kept beyond the retention (E-403): an admin keeps one before a
  // risky step or for good, and releases it here. The cell keeps it at
  // once; the target holds the mark for a cell after this one.
  let kept = $derived(backups.filter((b) => b.keep));
  let keeping = $state("");
  let keepError = $state<unknown>("");
  async function setKeep(b: Backup, keep: boolean) {
    keeping = b.name;
    keepError = "";
    try {
      const at = { params: { path: { name: b.name } } };
      const answer = must(keep ? await api.PUT("/v0/backups/{name}/keep", at) : await api.DELETE("/v0/backups/{name}/keep", at));
      backups = backups.map((x) => (x.name === answer.name ? answer : x));
    } catch (e) {
      keepError = e;
    } finally {
      keeping = "";
    }
  }
  const keepNote = (b: Backup) =>
    b.formerTarget
      ? "On the former backup target, which the cell no longer prunes"
      : b.keepMessage
        ? `The backup target does not hold the mark yet: ${b.keepMessage}`
        : b.kept
          ? ""
          : "Marking it in the backup target";

  const gapTag = { none: "No copy", failed: "Failed", late: "Late", incomplete: "Incomplete" } as const;
  const every = { hourly: "every hour", daily: "every day", weekly: "every week", none: "" } as const;
  function why(g: Gap): string {
    const copy = g.lastCopy ? `the newest copy is from ${ago(g.lastCopy)}` : "there is no copy yet";
    if (g.state === "failed") return `The last backup failed ${g.failedAt ? ago(g.failedAt) : ""}; ${copy}.`;
    if (g.state === "incomplete") return `The newest copy${g.lastCopy ? `, from ${ago(g.lastCopy)},` : ""} holds the app's data but not its keys, so a new cell may not open it. The next backup takes them along.`;
    if (g.state === "late") return `The newest copy is from ${g.lastCopy ? ago(g.lastCopy) : "long ago"}; the schedule wants one ${every[g.schedule]}.`;
    return g.schedule === "none" ? "No copy yet, and no schedule: backups start only by hand." : "No copy since the install.";
  }
</script>

<header class="page-head">
  <div>
    <h1>Backups</h1>
    {#if lede}<p>{lede}</p>{/if}
  </div>
  <GuideHelp slug="backups" here="/backups" {admin} />
  {#if admin && target}
    <Button kind="outline" size="lg" onclick={() => (editing = true)}>{target.configured ? "Move the backups" : "Set a target"}</Button>
  {/if}
</header>

{#if failed}<Failure error={failed} onretry={loadTarget} />{/if}
{#if failedCopies}<div class="failbox"><Failure error={failedCopies} /></div>{/if}
{#if failedSettings}<div class="failbox"><Failure error={failedSettings} /></div>{/if}
{#if failedMail}<div class="failbox"><Failure error={failedMail} /></div>{/if}
{#if keepError}<div class="failbox"><Failure error={keepError} /></div>{/if}

{#if target}
  <section class="sec" aria-labelledby="h-target">
    <div class="sec-head">
      <h2 id="h-target">Where the copies go</h2>
      <span>One target for the files and databases of every app.</span>
    </div>
    <div class="target">
      <div class="where">
        <Tile icon="backups" tone={target.configured && !failing ? "ok" : "warn"} size={40} />
        <span class="wn">
          <strong>{target.configured ? kindTitle(target) : "No target yet"}</strong>
          <small>{target.configured ? target.where : "Backups have nowhere to go, so no app is backed up."}</small>
          {#each target.hostKeys ?? [] as k (k)}<small class="key">Trusts host key <code class="mono">{k}</code></small>{/each}
          {#if recheck}
            <small class="hourly" class:why={failing}>
              {failing ? `The hourly check failed ${ago(recheck.at)}${recheck.message ? `: ${recheck.message}` : ""}. The cell tries again within 10 minutes.` : `The hourly check passed ${ago(recheck.at)}: it wrote, read and deleted a test file.`}
            </small>
          {/if}
        </span>
        {#if !target.configured}<Tag tone="warn">not set</Tag>{:else if failing}<Tag tone="warn">check failed</Tag>{:else}<Tag tone="ok">in use</Tag>{/if}
      </div>

      <div class="check">
        <span class="cl">Last target asked for</span>
        {#if !check}
          <p>{target.configured ? "This target was set at the install; nobody checked another one here yet." : "Set one, and the cell checks it before it uses it."}</p>
        {:else}
          <div class="ch">
            {#if check.state === "passed"}
              <Tag tone="ok">{check.target === target.where ? "Passed, in use" : "Passed"}</Tag>
            {:else if check.state === "failed"}
              <Tag tone="warn">Failed, nothing changed</Tag>
            {:else}
              <Tag>Checking</Tag>
            {/if}
            <span class="tried mono">{check.target}</span>
          </div>
          {#if check.state === "checking"}
            <p>{check.message || "Writing a small test file and deleting it again. This takes a few seconds, at most two minutes."}</p>
          {:else if check.message}
            <p class:why={check.state === "failed"}>{check.message}</p>
          {/if}
          <small>Asked by {check.by}, {ago(check.at)}</small>
        {/if}
      </div>
    </div>
    {#if settings}
      <div class="keep">
        <Icon name="clock" size={16} />
        <span>Each copy stays <strong>{settings.retentionDays} days</strong>, and the <strong>{settings.keepCopies === 1 ? "newest copy" : `${settings.keepCopies} newest copies`}</strong> of each app however old. An app may keep more.</span>
        {#if admin}<Button kind="outline" size="sm" onclick={editDays}>Change</Button>{/if}
      </div>
    {/if}
    {#if !admin}
      <p class="note">Admins (cell-admins) set the target and how long copies stay. The cell checks a target before it uses it.</p>
    {/if}
  </section>
{/if}

{#if admin && target}<MoveOut />{/if}

{#if mail}
  <section class="sec" aria-labelledby="h-mail">
    <div class="sec-head">
      <h2 id="h-mail">Mailboxes</h2>
      <span>The cell's own mail server writes a copy each night; the cell uploads it an hour later.</span>
    </div>
    <div class="target mailbox">
      <div class="where">
        <Tile icon="mail" tone={mailOk ? "ok" : "warn"} size={40} />
        <span class="wn">
          <strong>{mail.at ? `Mail last backed up ${ago(mail.at)}` : "Mail not backed up yet"}</strong>
          {#if mail.error && mail.tried}
            <small class="why">The last upload failed {ago(mail.tried)}: {mail.error}</small>
          {:else if mail.copies.length}
            <small>{mail.copies.length === 1 ? "1 copy" : `${mail.copies.length} copies`} in the backup target, the oldest from {taken(mail.copies[mail.copies.length - 1]!.taken)}.</small>
          {:else}
            <small>The first copy goes up the night after the mail server started.</small>
          {/if}
          {#if restored}<small>Restore started: <a href={itemPath("/changes", restored)}>follow it in Changes</a>.</small>{/if}
        </span>
        {#if mail.copies.length}<Button kind="outline" size="sm" onclick={openRestore}>Restore a copy</Button>{/if}
      </div>
    </div>
  </section>
{/if}

{#if apps}
  {#if gaps}
    <section class="sec" aria-labelledby="h-gaps">
      <div class="sec-head">
        <h2 id="h-gaps">Without a working backup</h2>
        <span>{gaps.length}</span>
      </div>
      {#if gaps.length}
        <ul class="list">
          {#each gaps as g (g.app)}
            <li>
              <a class="app row" href={itemPath("/apps", g.app)}>
                <Logo app={byName.get(g.app) ?? { name: g.app }} title={title(g.app)} size={32} />
                <span class="an">
                  <strong>{title(g.app)}</strong>
                  <small>{why(g)}</small>
                  {#if g.message}<small class="msg">{g.message.split(" Details: ")[0]}</small>{/if}
                </span>
                {#if g.running}<Tag>Backing up now</Tag>{/if}
                <Tag tone="warn">{gapTag[g.state]}</Tag>
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="covered"><Icon name="check" size={14} stroke={2.4} /> Every app with data has a copy within its schedule, with the keys a new cell needs to open it.</p>
      {/if}
    </section>
  {/if}

  <section class="sec" aria-labelledby="h-apps">
    <div class="sec-head">
      <h2 id="h-apps">By app</h2>
      <span>{apps.length}</span>
      {#if apps.length}<span class="end">One bar per day, the last {DAYS}, today on the right</span>{/if}
      {#if admin && target?.configured && backable.length}<Button kind="outline" size="sm" onclick={openBatch}>Back up now</Button>{/if}
    </div>
    {#if batchName && batchFresh}
      {@const live = tally("live")}
      {@const bad = tally("bad")}
      <div class="batch" role="status">
        <div class="where">
          <Tile icon="backups" tone={bad ? "warn" : live ? "neutral" : "ok"} pulse={live > 0} size={40} />
          <span class="wn">
            <strong>{live ? `Backing up ${batchRows.length} ${batchRows.length === 1 ? "app" : "apps"}` : bad ? `${bad} of ${batchRows.length} backups failed` : `${batchRows.length} ${batchRows.length === 1 ? "app" : "apps"} backed up`}</strong>
            <small>Started {ago(batchRows[0]!.createdAt)}{#if batchRows[0]!.reason}, {batchRows[0]!.reason}{/if}: {tally("ok")} done, {live} running, {bad} failed.</small>
          </span>
        </div>
        <ul class="per">
          {#each batchRows as b (b.name)}
            <li>
              <Logo app={byName.get(b.app) ?? { name: b.app }} title={title(b.app)} size={22} />
              <span class="pn">{title(b.app)}</span>
              <Tag tone={tone(b)}>{phases[b.phase]}</Tag>
              {#if b.message && b.phase === "Failed"}<div class="failbox wide"><Failure error={b.message} doing={`the backup ${b.name} of ${title(b.app)}`} onretry={admin ? () => again(b.app) : undefined} /></div>{/if}
            </li>
          {/each}
          {#each skipped as k (k.app)}
            <li>
              <Logo app={byName.get(k.app) ?? { name: k.app }} title={title(k.app)} size={22} />
              <span class="pn">{title(k.app)}<small>{k.reason}</small></span>
              <Tag>Skipped</Tag>
            </li>
          {/each}
        </ul>
      </div>
    {/if}
    <ul class="list">
      {#each perApp as p (p.app.name)}
        <li>
          <a class="app row" href={itemPath("/apps", p.app.name)}>
            <Logo app={p.app} title={title(p.app.name)} size={32} />
            <span class="an">
              <strong>{title(p.app.name)}</strong>
              <small>{p.count === 0 ? "No copy yet" : `${p.count} ${p.count === 1 ? "backup" : "backups"}`}{#if p.copy?.holds?.length}, the newest copy with {andList(p.copy.holds)}{/if}{#if p.app.restoreTest}{@const rt = p.app.restoreTest}<span class="rtest" class:failed={!rt.passed}>{rt.passed ? `, restore tested ${ago(rt.at)}` : `, restore test failed ${ago(rt.at)}`}</span>{/if}</small>
              {#if p.app.restoreTest && !p.app.restoreTest.passed && p.app.restoreTest.message}<small class="msg">{p.app.restoreTest.message[0]?.toUpperCase()}{p.app.restoreTest.message.slice(1)}. The cell tests the newest backup again within a day.</small>{/if}
              {#if p.app.restoreTestHeld}<small class="held">The last restore test could not run: {p.app.restoreTestHeld.message}. This says nothing about the backup; the cell tries again within a day.</small>{/if}
            </span>
            <span class="days" role="img" aria-label="The last {DAYS} days: {count(p.days, 'ok')} backed up, {count(p.days, 'warn')} failed{count(p.days, 'part') ? `, ${count(p.days, 'part')} incomplete` : ''}">
              {#each p.days as d (d.day)}<span class={d.mark} title="{d.day}: {marks[d.mark]}"></span>{/each}
            </span>
            {#if p.now}
              <Tag>{phases[p.now.phase]}</Tag>
            {/if}
            {#if p.ended}
              <Tag tone={tone(p.ended)}>{p.ended.phase === "Failed" ? "Failed" : incomplete(p.ended) ? "Incomplete" : "Backed up"}</Tag>
              <time class="mono" datetime={at(p.ended)}>{ago(at(p.ended))}</time>
            {:else if !p.now}
              <span class="never">never</span>
            {/if}
          </a>
        </li>
      {:else}
        <li class="empty">No app is installed yet, so there is nothing to back up.</li>
      {/each}
    </ul>
  </section>

  {#if kept.length}
    <section class="sec" aria-labelledby="h-kept">
      <div class="sec-head">
        <h2 id="h-kept">Kept beyond the retention</h2>
        <span>{kept.length}</span>
      </div>
      <ul class="list">
        {#each kept as b (b.name)}
          {@const note = keepNote(b)}
          <li class="hist">
            <time class="mono" datetime={at(b)} title={ago(at(b))}>{at(b).slice(0, 10)}</time>
            <Logo app={byName.get(b.app) ?? { name: b.app }} title={title(b.app)} size={24} />
            <span class="ht">
              <span>{title(b.app)}{#if b.reason}<small>, {b.reason}</small>{/if}</span>
              {#if note}<small class:msg={!!b.keepMessage}>{note}</small>{/if}
            </span>
            {#if admin}<Button kind="plain" size="sm" disabled={keeping === b.name} onclick={() => setKeep(b, false)}>Release</Button>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <section class="sec" aria-labelledby="h-history">
    <div class="sec-head">
      <h2 id="h-history">History</h2>
      <span>{backups.length > HISTORY ? `newest ${HISTORY} of ${backups.length}` : backups.length}</span>
    </div>
    {#if backups.length}
      <!-- A day folds to one line; one that needs a look opens by itself. -->
      <div class="list nights">
        {#each byDay(backups.slice(0, HISTORY), at) as g (g.key)}
          {@const bad = g.items.filter((b) => b.phase === "Failed").length}
          {@const live = g.items.filter(running).length}
          {@const part = g.items.filter(incomplete).length}
          <details open={bad + live > 0}>
            <summary class="row">
              <span class="turn"><Icon name="right" size={13} stroke={2} /></span>
              <strong>{g.day}</strong>
              <span class="stack">
                {#each [...new Set(g.items.map((b) => b.app))].slice(0, 10) as name (name)}<Logo app={byName.get(name) ?? { name }} title={title(name)} size={22} />{/each}
              </span>
              <span class="sum">{g.items.length - bad - live - part} backed up</span>
              {#if live}<Tag>{live} running</Tag>{/if}
              {#if part}<Tag tone="warn">{part} incomplete</Tag>{/if}
              {#if bad}<Tag tone="warn">{bad} failed</Tag>{:else if !live && !part}<span class="fine" aria-hidden="true"><Icon name="check" size={13} stroke={2.4} /></span>{/if}
            </summary>
            <ul>
              {#each g.items as b (`${b.app}/${b.name}`)}
                <li class="hist">
                  <time class="mono" datetime={at(b)} title={ago(at(b))}>{clock24(at(b))}</time>
                  <Logo app={byName.get(b.app) ?? { name: b.app }} title={title(b.app)} size={24} />
                  <span class="ht">
                    <span>{title(b.app)}{#if b.reason}<small>, {b.reason}</small>{/if}</span>
                    {#each (b.hooks ?? []).filter((h) => h.phase === "Skipped" || (h.phase === "Failed" && b.phase !== "Failed")) as h (`${h.when}/${h.name}`)}
                      <small class:msg={h.phase === "Failed"}>{h.when === "before" ? "Before" : "After"} the backup, {h.name} {h.phase === "Failed" ? "failed" : "was skipped"}{h.message ? `: ${h.message}` : ""}</small>
                    {/each}
                  </span>
                  {#if b.keep}<Tag>Kept</Tag>{:else if admin && b.phase === "Completed" && !b.formerTarget}<Button
                      kind="plain"
                      size="sm"
                      disabled={keeping === b.name}
                      onclick={() => setKeep(b, true)}>Keep</Button
                    >{/if}
                  <Tag tone={tone(b)}>{word(b)}</Tag>
                  {#if b.message && b.phase === "Failed"}<div class="failbox wide"><Failure error={b.message} doing={`the backup ${b.name} of ${title(b.app)}`} onretry={admin ? () => again(b.app) : undefined} /></div>{/if}
                </li>
              {/each}
            </ul>
          </details>
        {/each}
      </div>
    {:else}
      <p class="empty plain">No backup ran yet.</p>
    {/if}
  </section>
{/if}

{#if !target && !apps && !failed && !failedCopies}
  <p class="empty plain">Reading the backups</p>
{/if}

{#if editing && target}
  <Drawer
    title={target.configured ? "Move the backups" : "Set a target"}
    subtitle="Where the copies go. The cell checks it first: only if that works does the target change."
    onclose={close}
  >
    <form onsubmit={submit}>
      <fieldset class="choice two">
        <legend>Kind</legend>
        {#each protocols as p (p.id)}
          <label class:on={form.protocol === p.id}>
            <input type="radio" bind:group={form.protocol} value={p.id} />
            <strong>{p.title}</strong><small>{p.hint}</small>
          </label>
        {/each}
      </fieldset>
      {#if form.protocol === "s3"}
        <fieldset class="choice pills">
          <legend>Provider</legend>
          <label class:on={form.provider === "hetzner"}><input type="radio" bind:group={form.provider} value="hetzner" />Hetzner Object Storage</label>
          <label class:on={form.provider === "other"}><input type="radio" bind:group={form.provider} value="other" />Another S3 service</label>
        </fieldset>
        {#if form.provider === "hetzner"}
          <fieldset class="choice pills">
            <legend>Location</legend>
            {#each hetznerRegions as r (r.id)}
              <label class:on={form.region === r.id}><input type="radio" bind:group={form.region} value={r.id} />{r.city} <small>{r.id}</small></label>
            {/each}
            <code class="endpoint mono">{hetznerEndpoint(form.region)}</code>
          </fieldset>
        {:else}
          <label class="field">Endpoint<input type="url" bind:value={form.endpoint} required placeholder="https://s3.example.com" autocomplete="off" spellcheck="false" /></label>
          <label class="field">Region, optional<input bind:value={form.otherRegion} placeholder="us-east-1" autocomplete="off" spellcheck="false" /></label>
        {/if}
        <label class="field">Bucket<input bind:value={form.bucket} required placeholder="cell-backups" autocomplete="off" spellcheck="false" /></label>
        <label class="field">Access key<input bind:value={form.accessKey} required autocomplete="off" spellcheck="false" /></label>
        <label class="field">Secret key<input type="password" bind:value={form.secretKey} required autocomplete="new-password" /></label>
      {:else if form.protocol === "sftp"}
        <fieldset class="choice pills">
          <legend>Server</legend>
          <label class:on={form.server === "storagebox"}><input type="radio" bind:group={form.server} value="storagebox" />Hetzner Storage Box</label>
          <label class:on={form.server === "other"}><input type="radio" bind:group={form.server} value="other" />Another SFTP server</label>
        </fieldset>
        {#if form.server === "storagebox"}
          <label class="field"
            >Storage Box user<input bind:value={form.user} required pattern={"u[0-9]+(-sub[0-9]+)?"} placeholder="u123456" autocomplete="off" spellcheck="false" />
            <code class="endpoint mono">sftp://{storageBoxHost(form.user.trim() || "u123456")}:{form.boxPort}</code>
          </label>
          <fieldset class="choice pills">
            <legend>Port</legend>
            <label class:on={form.boxPort === "22"}><input type="radio" bind:group={form.boxPort} value="22" />22, as delivered</label>
            <label class:on={form.boxPort === "23"}><input type="radio" bind:group={form.boxPort} value="23" />23, with SSH support on</label>
          </fieldset>
        {:else}
          <div class="pair">
            <label class="field">Host<input bind:value={form.host} required placeholder="backup.example.com" autocomplete="off" spellcheck="false" /></label>
            <label class="field">Port<input bind:value={form.port} placeholder="22" inputmode="numeric" pattern={"[0-9]{1,5}"} autocomplete="off" /></label>
          </div>
          <label class="field">User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        {/if}
        <fieldset class="choice pills">
          <legend>Sign in with</legend>
          <label class:on={form.auth === "password"}><input type="radio" bind:group={form.auth} value="password" />Password</label>
          <label class:on={form.auth === "key"}><input type="radio" bind:group={form.auth} value="key" />SSH key</label>
        </fieldset>
        {#if form.auth === "password"}
          <label class="field">Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
        {:else}
          <label class="field"
            >Private key, without a passphrase<textarea bind:value={form.privateKey} required rows="5" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" autocomplete="off" spellcheck="false"></textarea>
            <small
              >Its public key must be on the server first{form.server === "storagebox"
                ? `, in the Storage Box's authorized keys in ${form.boxPort === "22" ? "RFC4716" : "OpenSSH"} format; install-ssh-key writes both`
                : ""}.</small
            >
          </label>
        {/if}
        <p class="note">At the check the cell reads the server's host key and from then on trusts only that one. Compare its fingerprint with the one your provider shows.</p>
      {:else if form.protocol === "webdav"}
        <label class="field">URL<input type="url" bind:value={form.url} required placeholder="https://cloud.example.com/remote.php/dav/files/backup/" autocomplete="off" spellcheck="false" /></label>
        <fieldset class="choice pills">
          <legend>Server</legend>
          <label class:on={form.vendor === "nextcloud"}><input type="radio" bind:group={form.vendor} value="nextcloud" />Nextcloud</label>
          <label class:on={form.vendor === "owncloud"}><input type="radio" bind:group={form.vendor} value="owncloud" />ownCloud</label>
          <label class:on={form.vendor === "other"}><input type="radio" bind:group={form.vendor} value="other" />Another</label>
        </fieldset>
        <label class="field">User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        <label class="field">Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
      {:else}
        <div class="pair">
          <label class="field">Address<input bind:value={form.host} required placeholder="192.168.1.20" autocomplete="off" spellcheck="false" /></label>
          <label class="field">Port<input bind:value={form.port} placeholder="445" inputmode="numeric" pattern={"[0-9]{1,5}"} autocomplete="off" /></label>
        </div>
        <label class="field">Share<input bind:value={form.share} required placeholder="backups" autocomplete="off" spellcheck="false" /></label>
        <label class="field">User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        <label class="field">Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
        <label class="field">Domain, optional<input bind:value={form.domain} placeholder="WORKGROUP" autocomplete="off" spellcheck="false" /></label>
        <p class="note">SMB is not safe over the internet, so the cell reaches a share only at an IP address of its private network.</p>
      {/if}
      {#if plainHttp(form)}
        <label class="tick"><input type="checkbox" bind:checked={form.privateNetwork} />Plain http on a private network, on purpose <small>only to a private IP address</small></label>
      {/if}
      <label class="field">{form.protocol === "s3" ? "Folder in the bucket" : form.protocol === "smb" ? "Folder in the share" : "Folder"}, optional<input bind:value={form.prefix} placeholder={target.prefix || "the cell's domain"} autocomplete="off" spellcheck="false" /></label>
      {#if target.configured}
        <p class="note">Backups made so far stay in the old target, and the cell restores only from the new one. Once the check passed, the next backups go to the new target.</p>
      {/if}
      {#if formError}<div class="failbox"><Failure error={formError} /></div>{/if}
      <div><Button type="submit" size="lg" disabled={sending || busy}>{busy ? "Checking..." : "Check and use"}</Button></div>
    </form>
  </Drawer>
{/if}

{#if restoring && mail}
  <Drawer title="Restore the mailboxes" subtitle="Every mailbox goes back to the copy you pick; mail that arrived after it is lost." onclose={() => (restoring = false)}>
    <form onsubmit={restore}>
      <fieldset class="choice two">
        <legend>Copy</legend>
        {#each mail.copies as k (k.name)}
          <label class:on={pick === k.name}>
            <input type="radio" bind:group={pick} value={k.name} />
            <strong>{taken(k.taken)}</strong><small>{ago(k.taken)}</small>
          </label>
        {/each}
      </fieldset>
      <label class="field">Why, optional<input bind:value={restoreWhy} maxlength="200" autocomplete="off" /></label>
      <p class="note">
        The mail server stops for a few minutes; other servers hold mail for it meanwhile. Mail passwords made after the copy stop working, and those removed since, or of people locked or removed
        since, are revoked again. Until the server runs on the copy, the cell keeps the mailboxes as they are now and goes back to them if it does not start.
      </p>
      {#if restoreError}<div class="failbox"><Failure error={restoreError} /></div>{/if}
      <div><Button type="submit" size="lg" kind="warn" disabled={restoreBusy || !pick}>{restoreBusy ? "Starting..." : "Restore this copy"}</Button></div>
    </form>
  </Drawer>
{/if}

{#if choosing}
  <Drawer title="Back up now" subtitle="A copy of each app you pick, at once, as with a backup by hand. The apps keep running." onclose={() => (choosing = false)}>
    <form onsubmit={startBatch}>
      <fieldset class="picks">
        <legend>Apps <button type="button" class="all" onclick={() => (chosen = chosen.length === backable.length ? [] : backable.map((a) => a.name))}>{chosen.length === backable.length ? "None" : "All"}</button></legend>
        {#each backable as a (a.name)}
          <label class="tick"><input type="checkbox" bind:group={chosen} value={a.name} /><Logo app={a} title={title(a.name)} size={22} />{title(a.name)}</label>
        {/each}
      </fieldset>
      <p class="note">Personal apps and copies keep no backups. Mailboxes and the platform's own records keep their own schedule.</p>
      {#if batchError}<div class="failbox"><Failure error={batchError} /></div>{/if}
      <div><Button type="submit" size="lg" disabled={batchBusy || !chosen.length}>{batchBusy ? "Starting..." : chosen.length === backable.length ? "Back up every app" : `Back up ${chosen.length} ${chosen.length === 1 ? "app" : "apps"}`}</Button></div>
    </form>
  </Drawer>
{/if}

{#if editingDays}
  <Drawer title="How long copies stay" subtitle="For every app that keeps none of its own. Older copies are deleted for good: an app's files with its next backups, its database within 30 minutes." onclose={() => (editingDays = false)}>
    <form onsubmit={saveDays}>
      <label class="field">Days<input type="number" min="7" max="365" step="1" required bind:value={days} /><small>7 to 365. Database copies from before a restore stay.</small></label>
      <label class="field">Newest copies kept however old<input type="number" min="1" max="100" step="1" required bind:value={copies} /><small>1 to 100. An app backed up weekly, or whose backups fail, still has these.</small></label>
      {#if daysError}<div class="failbox"><Failure error={daysError} /></div>{/if}
      <div><Button type="submit" size="lg" disabled={savingDays}>Save</Button></div>
    </form>
  </Drawer>
{/if}

<style>
  .batch {
    margin-bottom: 12px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
    overflow: hidden;
  }
  .per {
    margin: 0;
    padding: 6px 24px 10px;
    list-style: none;
  }
  .per li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
    border-top: 1px solid var(--color-hairline);
    font-size: 13px;
  }
  .per li:first-child {
    border-top: 0;
  }
  .pn {
    flex: 1;
    min-width: 0;
  }
  .picks {
    display: grid;
    gap: 10px;
  }
  .picks .tick {
    align-items: center;
  }
  .all {
    margin-left: 8px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-ink);
    font: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
  .rtest.failed {
    color: var(--color-warn-text);
    font-weight: 600;
  }
  .keep {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 12px;
    padding: 12px 24px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
    font-size: 13px;
    color: var(--color-text);
  }
  .keep span {
    flex: 1;
  }
  .keep strong {
    font-weight: 500;
  }
  .target {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
    overflow: hidden;
  }
  .target.mailbox {
    grid-template-columns: minmax(0, 1fr);
  }
  .where {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 22px 24px;
    background: var(--color-surface-2);
  }
  .wn {
    flex: 1;
    min-width: 0;
  }
  .wn strong,
  .wn small {
    display: block;
  }
  .wn strong {
    font-size: 16px;
    font-weight: 500;
  }
  .wn small {
    margin-top: 2px;
    font-size: 13px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .wn small.hourly {
    margin-top: 6px;
    color: var(--color-muted);
  }
  .wn small.why {
    width: fit-content;
    padding: 6px 10px;
    border-radius: var(--radius-control);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .check {
    display: grid;
    align-content: start;
    gap: 8px;
    padding: 22px 24px;
    border-left: 1px solid var(--color-hairline);
  }
  .cl {
    font-size: 13px;
    font-weight: 500;
    color: var(--color-text);
  }
  .ch {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .tried {
    font-size: 12.5px;
    overflow-wrap: anywhere;
  }
  .check p {
    margin: 0;
    color: var(--color-text);
  }
  .check p.why {
    padding: 8px 12px;
    border-radius: var(--radius-control);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
    overflow-wrap: anywhere;
  }
  .check small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .note {
    margin: 12px 0 0;
    color: var(--color-text);
    font-size: 13px;
  }
  .app {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 14px 22px;
  }
  .an {
    flex: 1;
    min-width: 0;
  }
  .an strong,
  .an small {
    display: block;
  }
  .an strong {
    font-weight: 500;
  }
  .an small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .an .held {
    margin-top: 4px;
    overflow-wrap: anywhere;
  }
  .an .msg {
    margin-top: 4px;
    color: var(--color-warn-text);
    overflow-wrap: anywhere;
  }
  .covered {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .covered :global(svg) {
    color: var(--color-ok);
  }
  .app time,
  .never {
    flex: none;
    min-width: 88px;
    text-align: right;
    font-size: 12px;
    color: var(--color-muted);
  }
  /* The days as a strip: green backed up, sonne failed, its outline
     incomplete, a plain outline still running, the track where there was none. */
  .days {
    flex: none;
    display: flex;
    gap: 4px;
    margin-right: 10px;
  }
  .days span {
    width: 9px;
    height: 24px;
    border-radius: 3px;
    background: var(--color-track);
  }
  .days .ok {
    background: var(--color-ok-dot);
  }
  .days .warn {
    background: var(--color-warn);
  }
  .days .part {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--color-warn);
  }
  .days .wait {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--color-line-strong);
  }
  .nights details + details {
    border-top: 1px solid var(--color-hairline);
  }
  summary {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding: 10px 22px;
    cursor: pointer;
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary strong {
    width: 104px;
    font-weight: 500;
  }
  .turn {
    display: flex;
    color: var(--color-muted);
    transition: transform 0.16s ease;
  }
  details[open] .turn {
    transform: rotate(90deg);
  }
  .stack {
    display: flex;
    gap: 5px;
  }
  .sum {
    flex: 1;
    font-size: 13px;
    color: var(--color-text);
  }
  .fine {
    display: flex;
    color: var(--color-ok);
  }
  details ul {
    margin: 0;
    padding: 0 0 8px;
    list-style: none;
  }
  .hist {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    min-height: 40px;
    padding: 6px 22px 6px 47px;
    font-size: 13px;
  }
  .hist time {
    flex: none;
    width: 104px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .ht {
    flex: 1;
    min-width: 0;
  }
  .ht small {
    color: var(--color-muted);
  }
  .ht .msg {
    display: block;
    color: var(--color-warn-text);
    overflow-wrap: anywhere;
  }
  .empty.plain {
    padding: 0;
    margin-top: 24px;
  }
  form {
    display: grid;
    gap: 16px;
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    margin-bottom: 8px;
    font-size: 13px;
    color: var(--color-text);
  }
  .choice label {
    position: relative;
    cursor: pointer;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .choice label.on {
    box-shadow: 0 0 0 2px var(--color-ink);
  }
  .choice input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .choice label:has(input:focus-visible) {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .two legend {
    grid-column: 1 / -1;
  }
  .two label {
    display: grid;
    gap: 2px;
    padding: 14px 16px;
  }
  .two strong {
    font-weight: 500;
  }
  .two small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .pills {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .pills legend {
    width: 100%;
  }
  .pills label {
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
    padding: 6px 12px;
    border-radius: var(--radius-control);
  }
  .pills small {
    color: var(--color-muted);
  }
  .key {
    margin-top: 6px;
    font-size: 12px;
  }
  .key code {
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .pair {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 96px;
    gap: 10px;
  }
  .field small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .endpoint {
    flex-basis: 100%;
    margin-top: 4px;
    font-size: 12px;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .tick {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 13px;
  }
  .tick small {
    color: var(--color-muted);
  }
  form .note {
    margin: 0;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  form .failbox {
    margin: 0;
  }
  @media (max-width: 860px) {
    .target,
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
    .check {
      border-left: 0;
      border-top: 1px solid var(--color-hairline);
    }
    .app,
    .hist {
      flex-wrap: wrap;
      padding: 12px 16px;
    }
    .hist time {
      width: auto;
    }
    /* A night on a phone: the day and the count; the logos wait inside. */
    summary {
      padding: 10px 16px;
    }
    summary strong {
      width: auto;
      flex: 1;
      white-space: nowrap;
    }
    .stack {
      display: none;
    }
    .sum {
      white-space: nowrap;
    }
  }
  @media (max-width: 720px) {
    /* By app: logo, name and chips on top, the strip of days full width below. */
    .an {
      flex: 1 1 120px;
    }
    .days {
      order: 9;
      flex: 1 1 100%;
      margin: 2px 0 0;
    }
    .days span {
      flex: 1 1 0;
      min-width: 0;
      width: auto;
    }
    .app time,
    .never {
      min-width: 0;
    }
  }
  .wide {
    flex: 1 0 100%;
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
