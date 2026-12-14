<script lang="ts">
  // Security (E-552): the one answer to "are we protected?", counted from
  // the layers the API describes, each layer one tap deeper with what
  // stands behind it; what only a person decides comes first. Admins act,
  // auditors read everything and change nothing.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { said as actionSaid, who } from "../../lib/audit";
  import { edgeToday, first, head, layers, signInsSaid, Word, type Key, type Layer } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { initials } from "../../lib/mailview";
  import { badPackages, MALWARE, scannerSaid } from "../../lib/malware";
  import { headline as alertLine, needsYou, verdictLine, type Alert } from "../../lib/sensor";
  import { plural } from "../../lib/text";
  import { ago, clock24, day } from "../../lib/time";
  import { behind } from "../../lib/updates";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Arcs from "../../ds/viz/Arcs.svelte";
  import CaughtBars from "../../ds/viz/CaughtBars.svelte";
  import SignInBars from "../../ds/viz/SignInBars.svelte";
  import type { PageProps } from "../page";

  let { admin }: PageProps = $props();
  type S = components["schemas"];

  // Every part on its own: a part the person may not read is left out, any
  // other failure is said where the part would be.
  let security = $state<S["Security"]>();
  let users = $state<S["User"][]>();
  let policy = $state<S["LoginPolicy"]>();
  let protection = $state<S["Protection"]>();
  let bans = $state<S["Bans"]>();
  let sensor = $state<S["Sensor"]>();
  let quarantine = $state<S["Quarantine"]>();
  let malware = $state<S["Malware"]>();
  let signIns = $state<S["SignIns"]>();
  let apps = $state<S["App"][]>();
  let catalog = $state<S["CatalogEntry"][]>();
  let changes = $state<S["ChangeRequest"][]>();
  let actions = $state<S["Action"][]>();
  let lost = $state<Record<string, unknown>>({});
  let loaded = $state(false);

  const absent = (e: unknown) => e instanceof ApiError && (e.problem.code === "forbidden" || e.problem.code === "detection-none");
  async function part<T>(name: string, p: Promise<T>, set: (v: T | undefined) => void) {
    try {
      set(await p);
      delete lost[name];
    } catch (e) {
      set(undefined);
      if (absent(e)) delete lost[name];
      else lost[name] = e;
    }
  }
  async function load() {
    await Promise.all([
      part("security", api.GET("/v0/security").then(must), (v) => (security = v)),
      part("users", api.GET("/v0/users").then(must), (v) => (users = v)),
      part("policy", api.GET("/v0/login-policy").then(must), (v) => (policy = v)),
      part("protection", api.GET("/v0/protection").then(must), (v) => (protection = v)),
      part("bans", api.GET("/v0/protection/bans").then(must), (v) => (bans = v)),
      part("sensor", api.GET("/v0/alerts").then(must), (v) => (sensor = v)),
      part("quarantine", api.GET("/v0/quarantine").then(must), (v) => (quarantine = v)),
      part("malware", api.GET("/v0/malware").then(must), (v) => (malware = v)),
      part("signIns", api.GET("/v0/sign-ins").then(must), (v) => (signIns = v)),
      part("apps", api.GET("/v0/apps").then(must), (v) => (apps = v)),
      part("catalog", api.GET("/v0/catalog").then(must), (v) => (catalog = v)),
      part("changes", api.GET("/v0/changes").then(must), (v) => (changes = v)),
      part("actions", api.GET("/v0/actions", { params: { query: { limit: 200 } } }).then(must), (v) => (actions = v?.actions)),
    ]);
    loaded = true;
  }
  $effect(() => {
    load();
    const t = setInterval(load, 30000);
    return () => clearInterval(t);
  });

  const lagging = $derived(apps && catalog && changes ? behind(apps, catalog, changes) : undefined);
  const ls = $derived(
    layers({ security, users, policy, protection, sensor: sensor && { machines: sensor.machines, watched: sensor.watched, alerts: sensor.alerts }, quarantine, malware, behind: lagging, admin }),
  );
  // The layers whose source did not answer: unknown, never "protected".
  const FROM: Record<Key, string[]> = { second: ["security", "users"], edge: ["protection"], sensor: ["sensor"], files: ["quarantine"], packages: ["malware"], updates: ["apps", "catalog", "changes"] };
  const unknown = $derived((Object.keys(FROM) as Key[]).filter((k) => FROM[k].some((p) => lost[p])));
  const hd = $derived(head(ls, unknown.length, admin));
  const sorting = $derived((sensor?.alerts ?? []).filter((a) => a.state === "sorting"));
  const acting = $derived(hd.dot !== "bad" && sorting.length > 0);
  $effect(() => dots.set("/security", hd.dot === "bad" ? "bad" : acting ? "warn" : undefined));

  const title = (app: string) => apps?.find((a) => a.name === app)?.title || app;
  const logo = (app: string) => {
    const a = apps?.find((x) => x.name === app);
    return mark(a ? logoKeys(a) : [app]);
  };
  const fullName = (u: string) => users?.find((x) => x.username === u)?.name || u;

  // The layer that is open: the first one not complete, until the person picks.
  let picked = $state<Key | "" | undefined>();
  const shown = $derived(picked ?? ls.find((l) => !l.done)?.key ?? "");

  // What waits for a person: the sensor's alerts and packages known as malicious.
  const waiting = $derived((sensor?.alerts ?? []).filter(needsYou));
  const infected = $derived((malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0));

  // Actions right here, each with its own outcome or failure.
  let busy = $state("");
  let done = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let sure = $state("");
  // The alert whose story is open in the sheet.
  let seen = $state<Alert | null>(null);
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    delete tried[key];
    try {
      done[key] = await run();
      sure = "";
      load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  const decide = (a: Alert, verdict: "harmless" | "malicious") =>
    act(a.name, async () => {
      must(await api.POST("/v0/alerts/{name}/decide", { params: { path: { name: a.name } }, body: { verdict } }));
      return verdict === "malicious" ? `${a.title} goes off the network within a minute. Its data stays as it is.` : "Sorted out as harmless. It stays in the record with your name.";
    });
  const liftBan = (address: string) =>
    act(`ban/${address}`, async () => {
      must(await api.DELETE("/v0/protection/bans/{address}", { params: { path: { address } } }));
      return `${address} gets in again. The detection only counts what it does from now on.`;
    });
  const requireSecond = () =>
    act("second", async () => {
      must(await api.PUT("/v0/login-policy", { body: { secondFactorRequired: true, passwordMinLength: policy?.passwordMinLength ?? 12 } }));
      return "Done. Whoever has no second factor sets one up at their next sign-in.";
    });

  // The sign-ins of the month.
  const si = $derived(signIns ? signInsSaid(signIns) : undefined);
  // People who can change everything, and accounts nobody uses.
  const admins = $derived(security?.admins ?? []);
  const dormant = $derived(security?.dormant ?? []);
  const lastLogin = (u: string) => users?.find((x) => x.username === u)?.lastLogin;

  // The latest thing that touched security, from the record.
  const SEC = /^(setProtection|liftBan|decideAlert|setLoginPolicy|setMalwareScanner|releaseFind|deleteFind|lockUser|unlockUser|resetAuthenticators|holdMailSender|releaseMailSender|lockMailSender|warnAdmins)$/;
  const latest = $derived((actions ?? []).find((a) => a.security || SEC.test(a.action)));

  const ARC: Record<Key, string> = { second: "Second factor", edge: "Attacks", sensor: "Apps while they run", files: "Malware in files and mail", packages: "Known malicious packages", updates: "Updates" };
</script>

{#snippet face(name: string)}<span class="fa">{initials(name)}</span>{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet asking(text: string, about: string)}{#if ask.can}<button type="button" class="b q" onclick={() => ask.open(text, about)}><Icon name="chat" size={14} />Ask</button>{/if}{/snippet}

{#if !loaded}
  <Head title="Looking at your protection …" />
{:else}
  <Head title={hd.title} sub={acting ? `Ops is looking at what ${sorting[0]!.title} did. You need not do anything yet.` : hd.sub} dot={hd.dot} {acting} about="Security" />
{/if}

{#if loaded && (waiting.length || infected.length)}
  <Need title={admin ? "Waits for you" : "Waits for an admin"}>
    {#each waiting as a (a.name)}
      <Row title={alertLine(a)} note="{verdictLine(a)} · {ago(a.lastAt)}">
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
      </Row>
      {#if done[a.name]}
        <p class="said"><Icon name="check" size={14} />{done[a.name]}</p>
      {:else}
        {@render failure(a.name)}
        {#if sure === a.name}
          <p class="said">Nobody opens {a.title}, and it reaches nothing outside its own data, until you put it back. A backup is taken when it has backups.</p>
        {/if}
        <div class="pact">
          {#if admin && a.state === "unsure"}
            {#if sure === a.name}
              <button type="button" class="b p" disabled={busy === a.name} onclick={() => decide(a, "malicious")}>Yes, cut it off</button>
              <button type="button" class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}
              <button type="button" class="b p" onclick={() => (sure = a.name)}>Cut it off</button>
              <button type="button" class="b" disabled={busy === a.name} onclick={() => decide(a, "harmless")}>It's harmless</button>
            {/if}
          {:else if admin}
            <a class="b p" href="{MALWARE}/{encodeURIComponent(a.name)}">Decide how it comes back</a>
          {/if}
          <button type="button" class="b" onclick={() => (seen = a)}>What it did</button>
          {@render asking(`About "${alertLine(a)}": `, "Security")}
        </div>
      {/if}
    {/each}
    {#each infected as a (a.app)}
      <Row title="{a.title} runs {badPackages(a.malware?.open ?? 0)}" note={a.cutOff ? "It is cut off from the network until someone decides." : "It still runs. Replace the package, or let it through if it is a false alarm."}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
        {#snippet trail()}<a class="lk" href="/apps/{encodeURIComponent(a.app)}">Decide ›</a>{/snippet}
      </Row>
    {/each}
  </Need>
{/if}

{#if loaded}
  <div class="dh"><span class="ct"><Icon name="sec" /><span>{Word(ls.length)} layers of protection</span></span></div>
  <div class="dwrap">
    <section class="dsec sc-top">
      <div class="sc-l">
        {#if ls.length}<div class="arcs"><Arcs layers={ls.map((l) => ({ label: ARC[l.key], done: l.done, note: l.value }))} /></div>{/if}
        <div class="ds-b"><b>Each layer protects on its own</b><span>If one fails, the others hold. Open a layer to see what stands behind it.</span></div>
      </div>
      <div class="sc-r">
        {#each ls as l (l.key)}
          <div class="xr" class:open={shown === l.key}>
            <button type="button" class="prow xh" aria-expanded={shown === l.key} onclick={() => (picked = shown === l.key ? "" : l.key)}>
              <span class="mt neu"><Icon name={l.icon} /></span>
              <span class="nm">{l.label}<small>{l.note}</small></span>
              <span class="tr">{#if l.done}<Ok text={l.value} />{:else}<span class="zs {l.tone}"><i></i>{l.value}</span>{/if}<i class="chev"></i></span>
            </button>
            {#if shown === l.key}<div class="xb">{@render more(l)}</div>{/if}
          </div>
        {/each}
        {#each unknown as k (k)}
          {#each FROM[k].filter((p) => lost[p]) as p (p)}<div class="xr"><Failure error={lost[p]} doing="reading {ARC[k].toLowerCase()}" onretry={load} /></div>{/each}
        {/each}
      </div>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Unsure about something?" sub="Say what happened, or ask what a warning means." placeholder="What happened?" about="Security" suggest={["Someone clicked a bad link", "What was kept out today?", "Are we safe from ransomware?"]} />

    {#if signIns && si}
      <Section icon="login" title="Sign-ins" statement={si.statement} caption="Sign-ins to the console and the apps. A person who stays signed in makes no new sign-in, so this counts sign-ins, not use.">
        <SignInBars days={signIns.days} />
        {#each signIns.today as t (t.app)}
          <Row title={title(t.app)} note="{plural(t.people, 'person', 'people')} signed in today" href="/apps/{encodeURIComponent(t.app)}">
            {#snippet lead()}<AppIcon title={title(t.app)} mark={logo(t.app)} size={32} />{/snippet}
          </Row>
        {/each}
        {#if !signIns.today.length}<p class="small">Nobody signed in to an app today yet.</p>{/if}
        <Tech
          cells={[
            ["Sign-ins in 30 days", String(signIns.days.reduce((n, d) => n + d.signIns, 0))],
            ["Failed tries in 30 days", String(si.failed)],
            ["Failed tries today", String(si.today?.failed ?? 0)],
            ["Since", day(signIns.since)],
          ]}
        />
      </Section>
    {:else if lost.signIns}
      <Section icon="login" title="Sign-ins" statement="I could not read the sign-ins"><Failure error={lost.signIns} onretry={load} /></Section>
    {/if}

    {#if security}
      <Section icon="team" title="Accounts" statement="{admins.length === 1 ? 'One person' : `${Word(admins.length)} people`} can change everything" caption="Admins reach every app's data and every setting. Keep this list short, and lock accounts nobody uses.">
        {#each admins as u (u)}
          <Row title={fullName(u)} note={lastLogin(u) ? `admin · signed in ${ago(lastLogin(u))}` : "admin · never signed in"} href="/team/{encodeURIComponent(u)}">
            {#snippet lead()}{@render face(fullName(u))}{/snippet}
          </Row>
        {/each}
        {#each dormant as u (u)}
          <Row title={fullName(u)} note="not used for over {security.dormantAfterDays} days{lastLogin(u) ? `, last sign-in ${ago(lastLogin(u))}` : ''}" href="/team/{encodeURIComponent(u)}">
            {#snippet lead()}{@render face(fullName(u))}{/snippet}
            {#snippet trail()}<span class="zs warn"><i></i>unused</span>{/snippet}
          </Row>
        {/each}
      </Section>
    {:else if lost.security}
      <Section icon="team" title="Accounts" statement="I could not read the accounts"><Failure error={lost.security} onretry={load} /></Section>
    {/if}

    {#if latest}<Last text="Latest here: {latest.security ?? `${actionSaid(latest.action)} by ${who(latest)}`}, {ago(latest.startedAt)}" href="/audit" label="security" />{/if}
  </div>
{/if}

{#snippet more(l: Layer)}
  {#if l.key === "second" && security}
    {#each security.noSecondFactor.filter((u) => users?.some((x) => x.username === u && x.active && !x.machine)) as u (u)}
      <Row title={fullName(u)} note="signs in with a password alone" href="/team/{encodeURIComponent(u)}">
        {#snippet lead()}{@render face(fullName(u))}{/snippet}
      </Row>
    {/each}
    <p>With a second factor, a stolen password alone gets nobody in.</p>
    {#if policy?.secondFactorRequired}
      <Ok text="Required for everyone: who has none sets it up at their next sign-in" />
    {:else if admin && policy}
      {#if done.second}<p class="said"><Icon name="check" size={14} />{done.second}</p>{:else}
        {@render failure("second")}
        <div class="pact"><button type="button" class="b p" disabled={busy === "second"} onclick={requireSecond}>Ask everyone for it at their next sign-in</button></div>
      {/if}
    {/if}
  {:else if l.key === "edge" && protection}
    {@const t = edgeToday(protection)}
    {#if protection.says}<p>{protection.says}</p>{/if}
    {#if t.days.length}<CaughtBars days={t.days} />{/if}
    {#each t.reasons as r (r.reason)}
      <Row icon="net" title={r.reason} note="caught in the last day">{#snippet trail()}<b class="num">{r.count}</b>{/snippet}</Row>
    {/each}
    {#each protection.off ?? [] as o (o)}
      <Row icon="warn" title="Switched off" note={o}>{#snippet trail()}{@render asking(`${o} Should it be on again?`, "Security")}{/snippet}</Row>
    {/each}
    {#each bans?.bans ?? [] as b (b.address)}
      <Row icon="lock" title={b.address ?? "An address"} note="{b.reason ?? 'caught by the detection'} · kept out until {b.until ? clock24(b.until) : 'later'}">
        {#snippet trail()}
          {#if done[`ban/${b.address}`]}<Ok text="let in" />{:else if admin}<button type="button" class="b" disabled={busy === `ban/${b.address}`} onclick={() => liftBan(b.address ?? "")}>Let in</button>{/if}
        {/snippet}
      </Row>
      {@render failure(`ban/${b.address}`)}
    {/each}
    {#each protection.underAttack ?? [] as u, i (i)}
      <Row icon="shield" title="{String(u.title ?? u.app)} checks its visitors" note={typeof u.why === "string" ? u.why : "it was flooded with requests"} />
    {/each}
    {#each t.unknown as w (w)}<p>{w}</p>{/each}
    {#if lost.bans}<Failure error={lost.bans} doing="reading who is kept out" onretry={load} />{/if}
    <a class="lk" href="/in-and-out">Who gets in and what leaves ›</a>
  {:else if l.key === "sensor" && sensor}
    <p>The sensor watches what each app starts and opens while it runs. When an app does what only an attacker does, it is cut off at once and Ops looks at it.</p>
    {#each sensor.alerts.filter((a) => a.state === "sorting" || needsYou(a)) as a (a.name)}
      <Row title={alertLine(a)} note={verdictLine(a)}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state={needsYou(a) ? "need" : "work"} size={32} />{/snippet}
        {#snippet trail()}<button type="button" class="b" onclick={() => (seen = a)}>What it did</button>{/snippet}
      </Row>
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>All alerts ›</a>{/if}
  {:else if l.key === "files" && quarantine}
    {@const s = scannerSaid(quarantine.scanner, (iso) => ago(iso))}
    <p><b>{s.title}.</b> {s.text}</p>
    {#each quarantine.finds.filter((f) => f.state === "held").slice(0, 3) as f (f.id)}
      <Row icon={f.kind === "mail" ? "mail" : "files"} title={f.kind === "mail" ? (f.subject ?? "A mail") : (f.path ?? f.files[0]?.name ?? "A file")} note="{f.files[0]?.threat ?? 'malware'} · {f.title ?? f.app ?? (f.kind === 'mail' ? 'mail' : 'a file')} · held {ago(f.at)}" href={admin ? MALWARE : undefined} />
    {/each}
    {#if admin}<a class="lk" href={MALWARE}>Held files and mail ›</a>{/if}
  {:else if l.key === "packages" && malware}
    {#each infected as a (a.app)}
      <Row title={a.title} note={badPackages(a.malware?.open ?? 0)} href="/apps/{encodeURIComponent(a.app)}">
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
      </Row>
    {/each}
    <p>Every app's packages are compared with the list of packages known as malicious{malware.index.refreshed ? `, last refreshed ${ago(malware.index.refreshed)}` : ""}. Only packages someone reported are on it.</p>
    {#if admin}<a class="lk" href={MALWARE}>Malware protection ›</a>{/if}
  {:else if l.key === "updates" && lagging}
    {#each lagging as b (b.app)}
      <Row title={b.title} note="{b.from} → {b.to} · {b.tried ? 'went back once, waits for a person' : b.auto ? 'takes it in the next update window' : 'holds its version'}" href="/apps/{encodeURIComponent(b.app)}">
        {#snippet lead()}<AppIcon title={b.title} mark={logo(b.app)} size={32} />{/snippet}
      </Row>
    {/each}
    <p>Updates run in the update window, with a backup right before. If an app is not healthy afterwards, it goes back by itself.</p>
    <a class="lk" href="/updates">Updates ›</a>
  {/if}
{/snippet}

{#if seen}
  {@const a = seen}
  <Sheet title={alertLine(a)} icon="eye" onclose={() => (seen = null)}>
    <p class="says"><b>What it did.</b> {a.text.did}</p>
    <p class="says"><b>Why it matters.</b> {a.text.why}</p>
    <p class="says"><b>{verdictLine(a)}.</b>{a.reason ? ` ${a.reason}` : ""}</p>
    <Tech cells={[["Program", a.program], ["Seen", `${plural(a.count, "time")}, last ${ago(a.lastAt)}`], ...(a.connection ? [["Connection", a.connection] as [string, string]] : []), ...(a.file ? [["File", a.file] as [string, string]] : [])]} />
    {#if admin}<p class="says"><a class="lk" href="{MALWARE}/{encodeURIComponent(a.name)}" onclick={() => (seen = null)}>Decide in Malware protection ›</a></p>{/if}
  </Sheet>
{/if}

<style>
  .sc-top {
    display: grid;
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr);
    gap: var(--s5) var(--s8);
    align-items: center;
  }
  .arcs :global(.va) {
    width: 208px;
    height: 104px;
  }
  .sc-l .ds-b {
    margin-bottom: 0;
  }
  .xr + .xr {
    border-top: 1px solid var(--hl);
  }
  .xh {
    width: calc(100% + 16px);
    margin: 0 -8px;
    padding: 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .xh:hover,
  .xh:focus-visible {
    background: var(--tint);
  }
  .chev {
    width: 7px;
    height: 7px;
    border-right: 1.5px solid var(--mute);
    border-bottom: 1.5px solid var(--mute);
    transform: rotate(45deg);
    margin: 0 4px 4px 6px;
    transition: transform var(--d2) var(--ease);
    flex: none;
  }
  .open .chev {
    transform: rotate(225deg);
    margin-bottom: -4px;
  }
  .xb {
    padding: 2px 0 16px 44px;
    display: grid;
    gap: 4px;
  }
  .xb p,
  .said {
    margin: 4px 0;
    font-size: var(--t-sm);
    line-height: var(--lh);
    color: var(--mute);
    max-width: 56ch;
  }
  .xb .lk {
    font-size: var(--t-sm);
    font-weight: 500;
    justify-self: start;
  }
  .said {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    color: var(--t2);
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    white-space: nowrap;
    color: var(--ink);
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
    flex: none;
  }
  .zs.bad i {
    background: var(--bad);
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
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .num {
    font-variant-numeric: tabular-nums;
    font-size: var(--t-sm);
  }
  .tfail {
    margin: 4px 0;
  }
  .b.q {
    background: transparent;
    color: var(--link);
    gap: 6px;
  }
  a.b {
    text-decoration: none;
    color: inherit;
  }
  a.b.p {
    color: var(--on-primary);
  }
  .pact {
    flex-wrap: wrap;
    margin: 4px 0 12px 44px;
  }
  @container sheet (max-width: 750px) {
    .sc-top {
      grid-template-columns: minmax(0, 1fr);
    }
    .xb,
    .pact {
      padding-left: 0;
      margin-left: 0;
    }
  }
</style>
