<script lang="ts">
  // Settings (E-552, E-554 to E-558): the agents adapt to the person. How
  // they talk to them (with the same example message beside it), what they
  // remember about them, when they leave them alone, whom they bring in
  // when stuck, what they learned from the admins and what they promised.
  // For everyone signed in; what only admins may do shows only to them.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { prefs, type Preferences } from "../../lib/prefs.svelte";
  import { hh, hourIn, quiet, Word } from "../../lib/soul";
  import type { Task } from "../../lib/task";
  import { theme, type Mode } from "../../lib/theme/theme.svelte";
  import { ago, byDay, clock24, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { look } from "../../shell/look.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Memory from "../../views/Memory.svelte";
  import OrgChannels from "../../views/OrgChannels.svelte";
  import OrgSupport from "../../views/OrgSupport.svelte";
  import { parts } from "../backups/shared";
  import type { PageProps } from "../page";
  import Learn from "./Learn.svelte";
  import { learning } from "./learning.svelte";

  type S = components["schemas"];
  type Note = S["Note"];
  type Pledge = S["Promise"];

  let { role, admin, me, plan, onsignout }: PageProps & { onsignout: () => void } = $props();
  const oversees = $derived(admin || role === "auditor");

  // Each of the person's own parts fails on its own, in its section: the
  // account and signing out stay reachable whatever the platform answers.
  type Data = { notes?: Note[]; promises?: Pledge[]; cell?: Note[]; offers?: S["LearningOffer"][]; users?: S["User"][]; hosting?: S["Hosting"]; lost: { prefs?: unknown; notes?: unknown; promises?: unknown } };
  let d = $state<Data | null>(null);
  let missed = $state<string[]>([]);
  // What the person chose, saved on every change; shown at once.
  let draft = $state<Preferences | null>(null);

  function got<T>(r: PromiseSettledResult<T>): T | undefined {
    return r.status === "fulfilled" ? r.value : undefined;
  }
  function why(r: PromiseSettledResult<unknown>): unknown {
    return r.status === "rejected" ? r.reason : undefined;
  }
  async function load() {
    const [p, notes, promises] = await Promise.allSettled([prefs.load(), api.GET("/v0/me/notes").then(must), api.GET("/v0/me/promises").then(must)]);
    const r = await parts({
      cell: admin ? api.GET("/v0/notes").then(must) : undefined,
      offers: admin ? learning.load() : undefined,
      users: oversees ? api.GET("/v0/users").then(must) : undefined,
      // Admins and auditors get the plan from the frame; viewers and managers ask.
      hosting: !oversees && role !== "none" ? api.GET("/v0/hosting").then(must) : undefined,
    });
    const mine = got(p);
    if (mine) draft ??= { length: mine.length, words: mine.words, quietFrom: mine.quietFrom, quietUntil: mine.quietUntil, emergency: mine.emergency };
    d = { notes: got(notes), promises: got(promises), ...r.got, lost: { prefs: why(p), notes: why(notes), promises: why(promises) } };
    missed = r.missed;
  }
  $effect(() => {
    load();
  });

  const mine = $derived(prefs.mine);
  const self = $derived(d?.users?.find((u) => u.username === me.username));
  const host = $derived(plan ?? d?.hosting?.plan);

  // Saving: the newest choice wins; a failure says so and tries the same again.
  let saved = $state(false);
  let saveFailed = $state<unknown>(null);
  async function save(change: Partial<Preferences>) {
    if (!draft) return;
    draft = { ...draft, ...change };
    if (change.words) prefs.tech = change.words === "technical";
    saved = false;
    saveFailed = null;
    try {
      await prefs.save(draft);
      saved = true;
    } catch (e) {
      saveFailed = e;
    }
  }

  // The example beside the switches: one made-up outage, as each setting says it.
  const SAY: Record<Preferences["words"], Record<Preferences["length"], string>> = {
    plain: {
      short: "Passwords was down briefly. It runs again.",
      normal: "Passwords could not be reached for two minutes. I restarted it, and it runs again. You need not do anything.",
      long: "Passwords could not be reached today from 9:12 to 9:14: the app had run out of memory. I gave it more, restarted it and then checked that signing in works. You need not do anything.",
    },
    technical: {
      short: "Vaultwarden: OOM, limit raised to 512 MB, restarted.",
      normal: "Vaultwarden was killed twice (OOM at 256 MB). Limit set to 512 MB, restarted, sign-in checked.",
      long: "Vaultwarden was killed by the kernel at 9:12 and 9:13 (OOM, limit 256 MB). Since the update to 1.32.5 it holds more in memory. I set the limit to 512 MB, restarted the container and checked the sign-in.",
    },
  };
  const LENGTH: Record<Preferences["length"], string> = { short: "Short", normal: "Normal length", long: "In detail" };

  // What I remember, in the person's three groups; an admin also sees the company's words and rules.
  const GROUPS = [
    ["fact", "About you"],
    ["word", "Your words"],
    ["rule", "Your rules"],
  ] as const;
  const shown = $derived([...(d?.notes ?? []), ...(d?.cell ?? []).filter((n) => n.scope.kind === "cell" && n.kind !== "fact")]);
  const live = $derived(shown.filter((n) => !n.retiredAt).length);
  const writer = (n: Note) => (n.writerKind === "agent" ? `Noted by ${n.writer[0]!.toUpperCase()}${n.writer.slice(1)}` : n.writer === me.username ? "From you" : `From ${n.writer}`);
  let noteBusy = $state("");
  let noteFailed = $state<{ id: string; error: unknown; again: () => void }>();
  async function forget(n: Note, back: boolean) {
    noteBusy = n.id;
    noteFailed = undefined;
    try {
      const path = { params: { path: { id: n.id } } };
      const out =
        n.scope.kind === "person"
          ? must(back ? await api.POST("/v0/me/notes/{id}/restore", path) : await api.DELETE("/v0/me/notes/{id}", path))
          : back
            ? must(await api.POST("/v0/notes/{id}/restore", path))
            : // Forgetting a note of the cell answers 204, without the note.
              (must(await api.DELETE("/v0/notes/{id}", path)), { ...n, retiredAt: new Date().toISOString(), retiredBy: me.username });
      if (d) {
        const list = (n.scope.kind === "person" ? d.notes : d.cell) ?? [];
        const i = list.findIndex((x) => x.id === n.id);
        if (i >= 0) list[i] = out;
      }
    } catch (e) {
      noteFailed = { id: n.id, error: e, again: () => forget(n, back) };
    } finally {
      noteBusy = "";
    }
  }

  // "Remember something?": kept as the person says it, no agent needed.
  type Kind = "me" | "word" | "rule";
  let kind = $state<Kind>("me");
  let text = $state("");
  let keeping = $state(false);
  let kept = $state("");
  let keepFailed = $state<unknown>(null);
  async function keep() {
    // "Remember that ..." is how people say it; the note is what follows.
    const said = text.trim().replace(/^remember( that)?[,:]?\s*/i, "");
    if (!said || keeping) return;
    const t = said[0]!.toUpperCase() + said.slice(1);
    keeping = true;
    keepFailed = null;
    try {
      const n = must(await api.POST("/v0/notes", { body: kind === "me" ? { text: t, kind: "fact", person: true } : { text: t, kind } }));
      if (d) {
        if (n.scope.kind === "person") d.notes = [...(d.notes ?? []), n];
        else d.cell = [...(d.cell ?? []), n];
      }
      kept = t;
      text = "";
    } catch (e) {
      keepFailed = e;
    } finally {
      keeping = false;
    }
  }

  // Quiet hours as a day, in the cell's time zone.
  const from = $derived(draft?.quietFrom ?? 0);
  const until = $derived(draft?.quietUntil ?? 0);
  const calm = $derived(quiet(from, until));
  const now = $derived(mine ? hourIn(mine.timeZone) : 12);
  const pc = (h: number) => `${((h / 24) * 100).toFixed(2)}%`;
  const step = (h: number, by: number) => Math.min(23, Math.max(0, h + by));

  // Whom I bring in: the cell's admins, then the host's support.
  const admins = $derived((d?.users ?? []).filter((u) => u.active && !u.machine && u.groups.includes("cell-admins") && u.username !== me.username));
  const reachable = $derived(admins.filter((u) => u.email));
  const names = (list: S["User"][]) => {
    const n = list.map((u) => u.name || u.username);
    return n.length > 2 ? `${n.slice(0, -1).join(", ")} and ${n.at(-1)}` : n.join(" and ");
  };
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";

  // Promises by the day they are due; the day after today is "Tomorrow".
  const dueDay = (iso: string) => {
    const t = new Date();
    t.setDate(t.getDate() + 1);
    return new Date(iso).toDateString() === t.toDateString() ? "Tomorrow" : day(iso);
  };
  const promised = $derived(byDay([...(d?.promises ?? [])].sort((x, y) => x.due.localeCompare(y.due)), (p) => p.due).map((g) => ({ ...g, day: dueDay(g.items[0]!.due) })));
  const open = $derived((d?.promises ?? []).filter((p) => p.state === "open").length);
  let promiseBusy = $state("");
  let promiseFailed = $state<{ id: string; error: unknown; again: () => void }>();
  async function letOff(p: Pledge, back: boolean) {
    promiseBusy = p.id;
    promiseFailed = undefined;
    try {
      const path = { params: { path: { id: p.id } } };
      const out = must(back ? await api.POST("/v0/me/promises/{id}/restore", path) : await api.POST("/v0/me/promises/{id}/release", path));
      if (d?.promises) d.promises = d.promises.map((x) => (x.id === p.id ? out : x));
    } catch (e) {
      promiseFailed = { id: p.id, error: e, again: () => letOff(p, back) };
    } finally {
      promiseBusy = "";
    }
  }
  const agentName = (a: string) => a[0]!.toUpperCase() + a.slice(1);

  // One click deeper: where warnings go, letting support in, every note of the cell.
  let sheet = $state<"" | "channels" | "support" | "notes">("");
  let memory = $state<{ tasks: Task[]; apps: S["App"][] } | null>(null);
  let memoryFailed = $state<unknown>(null);
  async function openNotes() {
    sheet = "notes";
    memoryFailed = null;
    try {
      const [tasks, apps] = await Promise.all([api.GET("/v0/tasks").then(must), api.GET("/v0/apps").then(must)]);
      memory = { tasks, apps };
    } catch (e) {
      memoryFailed = e;
    }
  }
  const appTitle = (app: string) => memory?.apps.find((a) => a.name === app)?.title || app;

  const ROLE: Record<string, string> = {
    admin: "You run the cell and may change everything in it.",
    manager: "You decide on updates, restarts and restores of your departments' apps.",
    auditor: "You read the whole cell and its record, and change nothing.",
    viewer: "You see how the cell is doing, and change nothing.",
  };
  const forbidden = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";
</script>

{#snippet face(n: string)}<span class="fa">{initials(n)}</span>{/snippet}

{#if !d}
  <Head title="Looking at your settings …" />
{:else}
  <Head title="I adapt to you." sub="How I talk to you, when I get in touch and what I remember. All of it is yours to set.">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  <div class="dh"><span class="ct"><Icon name="chat" /><span>How I talk to you</span></span></div>
  <div class="dwrap">
    {#if !draft}
      <div class="dsec"><Failure error={d.lost.prefs} doing="reading how I talk to you" onretry={load} /></div>
    {:else}
    <div class="dsec st-top me-top">
      <div>
        <div class="ds-b first">
          <b>{LENGTH[draft.length]} and {draft.words === "technical" ? "with technical words" : "in plain words"}</b>
          <span>This is how the agents answer you, from your next conversation on. Beside it is the same message as you would get it.</span>
        </div>
        <div class="pline0"><span class="cap2">Length</span><Seg label="Length" options={[["short", "Short"], ["normal", "Normal"], ["long", "In detail"]]} bind:value={() => draft!.length, (v) => save({ length: v })} /></div>
        <div class="pline0"><span class="cap2">Words</span><Seg label="Words" options={[["plain", "Plain"], ["technical", "Technical"]]} bind:value={() => draft!.words, (v) => save({ words: v })} /></div>
        <p class="small me-n">{draft.words === "technical" ? "With technical words I show versions, limits and logs everywhere, and no longer explain terms." : "In plain words I explain technical terms: a word underlined with dots can be tapped."}</p>
        {#if saveFailed}<div class="tf"><Failure error={saveFailed} doing="saving how I talk to you" onretry={() => save({})} /></div>{:else if saved}<div class="tf"><Ok text="Saved" /></div>{/if}
      </div>
      <div class="st-ch">
        <div class="sayb">
          <span class="cap2">Example: how I would tell you about a short outage</span>
          <div class="say-r"><Mascot mood="neutral" size={28} /><p>{SAY[draft.words][draft.length]}</p></div>
        </div>
      </div>
    </div>
    {/if}
  </div>

  <div class="dh"><span class="ct"><Icon name="know" /><span>What I remember</span></span>{#if admin}<button class="lk" onclick={openNotes}>Every note of the cell ›</button>{/if}</div>
  <div class="dwrap">
    {#if !d.notes}
      <div class="dsec"><Failure error={d.lost.notes} doing="reading what I remember about you" onretry={load} /></div>
    {:else}
    <div class="dsec">
      <div class="ds-b first">
        <b>{live === 1 ? "One thing" : live ? `${Word(live)} things` : "Nothing yet"} I remember{admin ? " about you and the company" : " about you"}</b>
        <span>Only what has to do with your IT. Each says where I have it from, and you can have any of it forgotten. Only your own conversations read what is about you.</span>
      </div>
      <div class="mzs">
        {#each GROUPS as [k, title] (k)}
          {@const list = shown.filter((n) => n.kind === k).sort((x, y) => Number(!!x.retiredAt) - Number(!!y.retiredAt))}
          <div class="mz-g">
            <div class="mz-h">{title}</div>
            {#each list as n (n.id)}
              <div class="mz" class:gone={!!n.retiredAt}>
                <p class="mz-t">{n.text}</p>
                {#if !n.retiredAt}<button type="button" class="mz-x" aria-label="Forget: {n.text}" title="Forget" disabled={noteBusy === n.id} onclick={() => forget(n, false)}><Icon name="x" size={12} /></button>{/if}
                <div class="mz-f">
                  <small>
                    {#if n.retiredAt}Forgotten {ago(n.retiredAt)}{:else}{writer(n)}{#if n.scope.kind === "cell"}, for everyone{/if}, {ago(n.createdAt)}{#if n.task && admin}, <a class="lk" href="/agents/{encodeURIComponent(n.task)}">in this conversation</a>{/if}{/if}
                  </small>
                  {#if n.retiredAt}<button type="button" class="b sm" disabled={noteBusy === n.id} onclick={() => forget(n, true)}>Bring back</button>{/if}
                </div>
                {#if noteFailed?.id === n.id}<Failure error={noteFailed.error} doing="forgetting a note" onretry={noteFailed.again} />{/if}
              </div>
            {:else}
              <p class="small none">{k === "fact" ? "Nothing about you yet." : k === "word" ? "No words of your own yet." : "No rules yet."}</p>
            {/each}
          </div>
        {/each}
      </div>
    </div>
    {/if}
  </div>

  <div class="dgrid">
    {#if admin}
      <section class="dsec dask keep">
        <div class="da-h"><b>Shall I remember something?</b><small>Say it the way you would tell a new colleague. It shows above with the rest, and you can have it forgotten any time.</small></div>
        <div class="tk">
          <Seg label="What it is" options={[["me", "About me"], ["word", "A word of ours"], ["rule", "A rule"]]} bind:value={kind} />
          <form class="in" onsubmit={(e) => (e.preventDefault(), keep())}>
            <Mascot mood={keeping ? "think" : text ? "listen" : "neutral"} size={24} />
            <input bind:value={text} type="text" autocomplete="off" enterkeyhint="send" maxlength={500} placeholder={kind === "me" ? "Remember: I decide on costs …" : kind === "word" ? "Remember: the cloud means Files …" : "Remember: invoices always go to Lea …"} aria-label="What I should remember" />
            <button type="submit" class="send" aria-label="Remember it" disabled={!text.trim() || keeping}><Icon name="up" /></button>
          </form>
          {#if keepFailed}<Failure error={keepFailed} doing="keeping a note" onretry={keep} />{:else if kept}<p class="small">Remembered: "{kept}". It is above now; every later conversation {kind === "me" ? "of yours " : ""}reads it.</p>{/if}
        </div>
      </section>
    {/if}

    {#if !mine || !draft}
      <Section icon="moon" title="When I get in touch" statement="Your quiet hours did not load"><Failure error={d.lost.prefs} doing="reading your quiet hours" onretry={load} /></Section>
    {:else}
    <Section
      icon="moon"
      title="When I get in touch"
      statement={calm.length ? `Quiet from ${hh(from)} until ${hh(until)}` : "No quiet hours"}
      caption={!calm.length ? "I may write you at any hour. Pick quiet hours and what can wait is ready for you in the console in the morning." : mine.warned ? "What can wait in that time is ready for you in the console in the morning. Only an emergency comes through: when data is at risk or nobody can work." : "Today only admins get warnings by mail, so your quiet hours change nothing yet."}
    >
      <div class="qd" role="img" aria-label="A day from 0 to 24 hours. {calm.length ? `Quiet from ${hh(from)} until ${hh(until)}` : 'No quiet hours'}.">
        <i class="qd-a" style:left="0" style:right="0"></i>
        {#each calm as [a, b] (a)}<i class="qd-q" style:left={pc(a)} style:width={pc(b - a)}></i>{/each}
        <i class="qd-n" style:left={pc(now)} title="Now"></i>
      </div>
      <div class="qd-x" aria-hidden="true">{#each [0, 6, 12, 18, 24] as h (h)}<span style:left={pc(h)}>{h}</span>{/each}</div>
      <div class="pline0"><span class="cap2">Quiet from</span><Stepper label="Quiet from" value={hh(from)} min={from <= 0} max={from >= 23} down={() => save({ quietFrom: step(from, -1) })} up={() => save({ quietFrom: step(from, 1) })} /></div>
      <div class="pline0"><span class="cap2">Until</span><Stepper label="Until" value={hh(until)} min={until <= 0} max={until >= 23} down={() => save({ quietUntil: step(until, -1) })} up={() => save({ quietUntil: step(until, 1) })} /></div>
      {#if !calm.length}<div class="pline0"><button class="lk" onclick={() => save({ quietFrom: 18, quietUntil: 8 })}>Quiet evenings, 18:00 until 08:00 ›</button></div>{/if}
      <p class="small">Hours in {mine.timeZone}, the cell's time zone.</p>
      {#if mine.warned}
        <div class="pline0"><span class="cap2">An emergency reaches me</span><Seg label="An emergency reaches me" options={[["mail", "By mail"], ["channels", "By the cell's channels"]]} bind:value={() => draft!.emergency, (v) => save({ emergency: v })} /></div>
        <p class="small">{draft.emergency === "channels" ? "No mail from me for an emergency while the cell has a channel. For a call or a text, connect an incident service under Chat and other channels: it rings your phone, and the cell speaks no phone standard itself." : "An emergency also goes to the cell's channels, if it has any. For a call or a text, connect an incident service under Chat and other channels."} It comes at any hour when data is at risk (a backup fails, a disk fills) or nobody can work.</p>
        <div class="pline0 end">
          <span class="cap2">Warnings and emergencies go to</span><b class="to">{mine.mail || "nowhere yet: your account has no mail address"}</b>
          {#if admin}<button class="lk" onclick={() => (sheet = "channels")}>Chat and other channels ›</button>{/if}
        </div>
      {/if}
    </Section>
    {/if}

    <Section icon="team" title="When I get stuck" statement="Then I bring in a person" caption={`First ${host ? "your admins, then the support of " + host.name : "your admins"}. Each gets what we already found out, so nobody tells it twice.`}>
      {#snippet link()}{#if oversees}<button class="lk" onclick={() => (sheet = "support")}>{admin ? "Let someone in ›" : "Support from outside ›"}</button>{/if}{/snippet}
      <div class="rail pth">
        <Row title="Me" note="I try myself first, and say openly when I am stuck.">{#snippet lead()}<span class="ms"><Mascot mood="neutral" size={28} /></span>{/snippet}</Row>
        {#if d.users}
          <Row title={admins.length ? names(admins) : "Your admins"} note={!admins.length ? "No other admin yet: give a second person admin rights under Team." : reachable.length ? "Your admins. They get a mail with our conversation." : "No other admin has a mail address yet."}>
            {#snippet lead()}{@render face(admins[0] ? admins[0].name || admins[0].username : "?")}{/snippet}
          </Row>
        {:else}
          <Row icon="team" title="Your admins" note="They get a mail with our conversation." />
        {/if}
        {#if host}<Row icon="user" title="Support of {host.name}" note="People at your host. They read our conversation once an admin lets them in." />{/if}
      </div>
    </Section>

    {#if admin && learning.offers}
      {@const n = learning.waiting.length}
      <Section icon="ai" title="Learned from you" statement={n ? `${Word(n)} ${n === 1 ? "thing" : "things"} I noticed` : "Nothing new right now"} caption="I never change by myself what I may do alone. I suggest it, you decide, and it can be taken back.">
        <div class="lrns">{#each learning.offers as o (o.agent + o.kind)}<Learn offer={o} />{/each}</div>
      </Section>
    {/if}

    <Section icon="todo" title="Promised" statement={open ? `${Word(open)} ${open === 1 ? "thing is" : "things are"} still to come` : "Nothing open right now"} caption={'Every "I\'ll get back to you" lands here. I keep it, or tell you beforehand why not.'}>
      {#if !d.promises}
        <Failure error={d.lost.promises} doing="reading what I promised you" onretry={load} />
      {:else if promised.length}
        <div class="rail prm">
          {#each promised as g (g.key)}
            <div class="lg-d">{g.day}</div>
            {#each g.items as p (p.id)}
              <div class="prow two">
                <span class="pr-o" class:done={p.state !== "open"}><i></i></span>
                <span class="nm">{p.what || "Something private"}<small>{agentName(p.agent)} promised it {ago(p.at)}{p.person ? "" : ", to the admins"}{#if admin}, <a class="lk" href="/agents/{encodeURIComponent(p.task)}">in this conversation</a>{/if}{#if p.state === "missed"}. Missed: {p.why || "the conversation could not go on"}{/if}</small></span>
                <span class="tr">
                  <time>{clock24(p.due)}</time>
                  {#if p.state === "open"}<button type="button" class="b sm" disabled={promiseBusy === p.id} onclick={() => letOff(p, false)}>Not needed</button>
                  {:else if p.state === "released"}<span class="okm">Not needed</span><button type="button" class="b sm" disabled={promiseBusy === p.id} onclick={() => letOff(p, true)}><Icon name="undo" size={12} />Undo</button>
                  {:else if p.state === "kept"}<Ok text="Kept" />{/if}
                </span>
              </div>
              {#if promiseFailed?.id === p.id}<Failure error={promiseFailed.error} doing="changing a promise" onretry={promiseFailed.again} />{/if}
            {/each}
          {/each}
        </div>
      {/if}
    </Section>

    <Section icon="user" title="Your account" statement={self?.name || me.username} caption={ROLE[role] ?? "You use the company's apps and share what you know."}>
      <Row icon="palette" title="Appearance" note="Colors, fonts and how lively the console is">{#snippet trail()}<button type="button" class="b sm" onclick={() => (look.open = true)}>Adjust</button>{/snippet}</Row>
      <Row icon={theme.mode === "light" ? "sun" : "moon"} title="Light or dark">{#snippet trail()}<Seg label="Light or dark" options={[["light", "Light"], ["dark", "Dark"], ["system", "Auto"]]} bind:value={() => theme.mode, (v: Mode) => theme.setMode(v)} />{/snippet}</Row>
      <Row icon="ai" title="Your assistant" note="Your own AI, with your account and your rights">{#snippet trail()}<a class="lk" href="/assistant">Open ›</a>{/snippet}</Row>
      <Row icon="apps" title="Your own apps" note="Apps you run just for yourself">{#snippet trail()}<a class="lk" href="/own">Open ›</a>{/snippet}</Row>
      {#if admin && plan}<Row icon="card" title="Plan and bills" note="Managed by {plan.name}">{#snippet trail()}<a class="lk" href={plan.url} target="_blank" rel="noopener">Open ›</a>{/snippet}</Row>{/if}
      <Row icon="out" title="Sign out" note={`Signed in as ${me.username}`}>{#snippet trail()}<button type="button" class="b sm" onclick={onsignout}>Sign out</button>{/snippet}</Row>
    </Section>

    <div class="dlast">
      <span>What the agents may do alone, and where they ask first, {oversees ? "is under Access." : "your admins set."}</span>
      {#if oversees}<a class="lk" href="/access">Access ›</a>{/if}
    </div>
  </div>
{/if}

{#if sheet === "channels"}
  <Sheet title="Where warnings go" icon="bell" wide onclose={() => (sheet = "")}><OrgChannels {admin} /></Sheet>
{:else if sheet === "support"}
  <Sheet title="Support from outside" icon="team" wide onclose={() => (sheet = "")}><OrgSupport {admin} /></Sheet>
{:else if sheet === "notes"}
  <Sheet title="Every note of the cell" icon="know" wide onclose={() => (sheet = "")}>
    {#if memoryFailed && !forbidden(memoryFailed)}<Failure error={memoryFailed} doing="reading the notes" onretry={openNotes} />
    {:else if memory}<Memory tasks={memory.tasks} apps={memory.apps} title={appTitle} />
    {:else}<p class="small">Reading the notes …</p>{/if}
  </Sheet>
{/if}

<style>
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .dh .lk {
    font-size: var(--t-sm);
  }
  .tf {
    margin-top: var(--s3);
  }
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    margin: 0;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    flex: none;
  }
  .ms {
    width: 32px;
    display: grid;
    place-items: center;
  }

  /* How I talk to you: the switches, and the same message beside them. */
  .me-top {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    align-items: center;
  }
  .me-top .pline0 {
    display: grid;
    justify-items: start;
    gap: 8px;
    padding: 0;
    margin-top: 16px;
  }
  .me-top .pline0 .cap2 {
    margin: 0;
  }
  .me-n {
    margin-top: 16px;
    max-width: 52ch;
  }
  .sayb {
    display: grid;
    gap: 12px;
    padding: 20px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .sayb .cap2 {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
  }
  .say-r {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  .say-r p {
    margin: 0;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: var(--lh);
    letter-spacing: var(--tr-s);
    text-wrap: pretty;
  }

  /* What I remember: a notepad in three groups. */
  .mzs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px 16px;
    margin-top: 16px;
  }
  .mz-g {
    display: grid;
    gap: 8px;
    align-content: start;
  }
  .mz-h {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    padding: 0 0 4px;
  }
  .mz {
    position: relative;
    display: grid;
    gap: 6px;
    padding: 12px 44px 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .mz-t {
    margin: 0;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.35;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .mz-f {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .mz-f small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .mz-f .lk {
    font-size: inherit;
  }
  .mz-x {
    position: absolute;
    right: 8px;
    top: 8px;
    width: var(--h-s);
    height: var(--h-s);
    padding: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: none;
    color: var(--mute);
    opacity: 0;
    transition: opacity var(--d1) var(--ease), background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .mz:hover .mz-x,
  .mz-x:focus-visible {
    opacity: 1;
  }
  .mz-x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  @media (hover: none) {
    .mz-x {
      opacity: 1;
    }
  }
  .mz.gone {
    padding-right: 16px;
  }
  .mz.gone .mz-t {
    color: var(--mute);
    text-decoration: line-through;
    text-decoration-color: var(--hl3);
  }
  .mz .b:not(.p) {
    background: var(--surface);
  }
  .none {
    padding: 4px 0;
  }

  /* Remember something: a field like the agent's band, kept without an agent. */
  .keep .tk {
    display: grid;
    gap: 12px;
    min-width: 0;
    justify-items: start;
  }
  .keep .in {
    justify-self: stretch;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 6px 6px 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .keep .in input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--ink);
    outline: 0;
  }
  .keep .send {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--primary);
    color: var(--on-primary);
  }
  .keep .send:disabled {
    opacity: 0.35;
    cursor: default;
  }

  /* Quiet hours: the day as a bar, quiet hatched. */
  .qd {
    position: relative;
    height: 28px;
    margin: 0;
  }
  .qd i {
    position: absolute;
    top: 0;
    bottom: 0;
  }
  .qd-a {
    background: var(--ink);
    border-radius: var(--r-xs);
  }
  .qd-q {
    background: repeating-linear-gradient(135deg, var(--hl3) 0 1.5px, transparent 1.5px 7px), var(--bg-page);
  }
  .qd i.qd-n {
    top: -4px;
    bottom: -4px;
    width: 3px;
    margin-left: -1.5px;
    border-radius: var(--r-2);
    background: var(--bg-page);
    box-shadow: 0 0 0 1.5px var(--ink);
  }
  .qd-x {
    position: relative;
    height: 16px;
    margin: 6px 0 12px;
    font-size: var(--t-micro);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .qd-x span {
    position: absolute;
    top: 0;
    transform: translateX(-50%);
  }
  .qd-x span:first-child {
    transform: none;
  }
  .qd-x span:last-child {
    transform: translateX(-100%);
  }
  .to {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .pline0.end .lk {
    font-size: var(--t-sm);
  }

  /* Whom I bring in: a chain. */
  .rail.pth::before {
    top: 28px;
    bottom: 28px;
  }
  .rail.pth :global(.prow) {
    padding: 10px 0;
  }
  .rail.pth .fa,
  .rail.pth .ms {
    box-shadow: 0 0 0 4px var(--surface);
    background-color: var(--bg-page);
    border-radius: 50%;
  }

  .lrns {
    display: grid;
    gap: 8px;
  }

  /* Promised: a timeline by day. */
  .pr-o {
    width: 32px;
    height: 20px;
    display: grid;
    place-items: center;
  }
  .pr-o i {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink), 0 0 0 4px var(--surface);
  }
  .pr-o.done i {
    background: var(--ink);
  }
  .rail.prm::before {
    display: none;
  }
  .rail.prm .prow {
    position: relative;
    align-items: start;
    grid-template-columns: 32px minmax(0, 1fr);
  }
  .rail.prm :is(.prow, .lg-d)::after {
    content: "";
    position: absolute;
    left: 15.25px;
    top: 0;
    bottom: 0;
    border-left: 1.5px solid var(--line);
  }
  .rail.prm .lg-d:first-child {
    padding-top: 0;
  }
  .rail.prm .lg-d:first-child::after {
    top: 8px;
  }
  .rail.prm .lg-d::before {
    z-index: 1;
  }
  .rail.prm .prow:last-child::after {
    bottom: auto;
    height: 16px;
  }
  .rail.prm .prow > :first-child {
    position: relative;
    z-index: 1;
  }
  .rail.prm .tr {
    grid-column: 2;
    justify-self: start;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .prow .nm small .lk {
    font-size: inherit;
  }

  @container sec (max-width: 619px) {
    .mzs {
      grid-template-columns: minmax(0, 1fr);
    }
    .mz-g {
      grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    }
    .mz-h {
      grid-column: 1 / -1;
    }
    .mz-g + .mz-g {
      margin-top: 8px;
    }
  }
  @container sheet (max-width: 999px) {
    .me-top {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
