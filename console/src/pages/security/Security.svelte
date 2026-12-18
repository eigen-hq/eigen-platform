<script lang="ts">
  // Security (E-552, E-577): the one answer to "are we protected?", counted
  // from the layers the API describes and drawn as shells around the house;
  // what only a person decides comes first, and what the agent can close
  // itself it offers. Admins act, auditors read and change nothing.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { said as actionSaid, who } from "../../lib/audit";
  import { edgeToday, first, head, layers, names, signInsSaid, Word, type Key } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { badPackages, MALWARE } from "../../lib/malware";
  import { gaps, GUARDS, isOn, settingsOf, was } from "../../lib/protections";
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
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import CaughtBars from "../../ds/viz/CaughtBars.svelte";
  import Dome from "../../ds/viz/Dome.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import SignInBars from "../../ds/viz/SignInBars.svelte";
  import type { PageProps } from "../page";
  import LayerMore from "./LayerMore.svelte";
  import Protection from "./Protection.svelte";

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
  const acting = $derived.by(() => hd.dot !== "bad" && sorting.length > 0 && !waiting.length && !infected.length);
  $effect(() => dots.set("/security", hd.dot === "bad" ? "bad" : acting ? "warn" : undefined));

  const title = (app: string) => apps?.find((a) => a.name === app)?.title || app;
  const logo = (app: string) => {
    const a = apps?.find((x) => x.name === app);
    return mark(a ? logoKeys(a) : [app]);
  };
  const fullName = (u: string) => users?.find((x) => x.username === u)?.name || u;
  const page = (u: string) => `/team/${encodeURIComponent(u)}`;

  // The picture: what stands in an attacker's way, from the outside in.
  const ORDER: Key[] = ["edge", "second", "files", "packages", "updates", "sensor"];
  const LABEL: Record<Key, string> = { second: "Second factor", edge: "Attacks", sensor: "Apps while they run", files: "Malware in files and mail", packages: "Known malicious packages", updates: "Updates" };
  const shells = $derived(ORDER.flatMap((k) => ls.filter((l) => l.key === k)).map((l) => ({ key: l.key, icon: l.icon, label: l.label, value: l.value, done: l.done, tone: l.tone })));
  let picked = $state<string>();
  const shown = $derived(ls.find((l) => l.key === picked) ?? ls.find((l) => l.tone === "bad") ?? ls.find((l) => !l.done) ?? ls.find((l) => l.key === "edge") ?? ls[0]);

  // What waits for a person: the sensor's alerts and packages known as malicious.
  const waiting = $derived((sensor?.alerts ?? []).filter(needsYou));
  const infected = $derived((malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0));

  // Actions right here, each with its own outcome or failure.
  let busy = $state("");
  let done = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let sure = $state("");
  // The alert whose story is open, and the other sheets of the page.
  let seen = $state<Alert | null>(null);
  let sheet = $state<"" | "guards" | "kept">("");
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
  const setPolicy = async (secondFactorRequired: boolean) => {
    policy = must(await api.PUT("/v0/login-policy", { body: { secondFactorRequired, passwordMinLength: policy?.passwordMinLength ?? 12 } }));
    load();
  };
  const requireSecond = () => act("second", async () => (await setPolicy(true), "Done. Whoever has no second factor sets one up at their next sign-in."));
  const letAll = (app: string, name: string) =>
    act(`check/${app}`, async () => {
      must(await api.PUT("/v0/apps/{name}/under-attack", { params: { path: { name: app } }, body: { on: false, reason: "ended in the console" } }));
      return `${name} lets every visitor in again without a check.`;
    });

  // The edge: what is on, what it caught, whom it keeps out.
  const edge = $derived(protection ? edgeToday(protection) : undefined);
  const guards = $derived(protection ? settingsOf(protection) : undefined);
  const open = $derived(guards ? gaps(guards) : []);
  const attacked = $derived((protection?.underAttack ?? []).map((u) => ({ app: String(u.app ?? ""), title: String(u.title ?? u.app ?? "An app"), why: typeof u.why === "string" && u.why ? u.why : "it was flooded with requests", until: typeof u.until === "string" ? u.until : "" })));
  const most = $derived(Math.max(1, ...(edge?.reasons ?? []).map((r) => r.count)));

  // The sign-ins of the month, and who can change everything.
  const si = $derived(signIns ? signInsSaid(signIns) : undefined);
  const admins = $derived(security?.admins ?? []);
  const dormant = $derived(security?.dormant ?? []);
  const lastLogin = (u: string) => users?.find((x) => x.username === u)?.lastLogin;
  const missing = $derived((security?.noSecondFactor ?? []).filter((n) => users?.some((u) => u.username === n && u.active && !u.machine)));

  // What the agent offers: the protection that is off first, then the weakest way in.
  const offers = $derived.by((): (Offer | false)[] => {
    if (!admin) return [];
    const g = open[0];
    const before = g && guards ? was(guards, g) : {};
    const asleep = dormant.find((u) => !admins.includes(u) && users?.some((x) => x.username === u && x.active));
    return [
      !!g && {
        key: `guard:${g.key}`,
        say: g.gap,
        why: `"${g.label}" is switched off. ${g.risk}`,
        yes: "Switch it on again",
        run: async () => {
          protection = applied(await api.PUT("/v0/protection", { body: g.on }));
          return { said: `"${g.label}" is on again.`, undo: async () => (protection = applied(await api.PUT("/v0/protection", { body: before }))) };
        },
      },
      missing.length > 0 && policy?.secondFactorRequired === false && {
        key: `second:${missing.join(",")}`,
        say: `${names(missing.map((n) => first(users, n)))} ${missing.length === 1 ? "signs" : "sign"} in with a password alone.`,
        why: "If someone steals that password, they are in. I can ask for a second factor at the next sign-in, which takes each person about a minute.",
        yes: "Ask for it",
        run: async () => {
          await setPolicy(true);
          return { said: "Done. They set it up at their next sign-in.", undo: () => setPolicy(false) };
        },
      },
      !!asleep && {
        key: `dormant:${asleep}`,
        say: `Nobody has used ${first(users, asleep)}'s account for over ${security?.dormantAfterDays} days.`,
        why: "An account nobody watches is a good way in for somebody else. Locked, it keeps its mail and files, and you can open it again any time.",
        yes: "Lock it",
        run: async () => {
          must(await api.POST("/v0/users/{name}/lock", { params: { path: { name: asleep } } }));
          load();
          return { said: `${first(users, asleep)}'s account is locked. Nothing of it is lost.`, undo: async () => (must(await api.POST("/v0/users/{name}/unlock", { params: { path: { name: asleep } } })), load()) };
        },
      },
    ];
  });

  // The latest thing that touched security, from the record.
  const SEC = /^(setProtection|liftBan|decideAlert|setLoginPolicy|setMalwareScanner|releaseFind|deleteFind|lockUser|unlockUser|resetAuthenticators|holdMailSender|releaseMailSender|lockMailSender|warnAdmins)$/;
  const secured = $derived((actions ?? []).filter((a) => a.security || SEC.test(a.action)));
  const latest = $derived(secured[0]);
  // What the platform and its agents did here by themselves, as Last counts it.
  const did = $derived(secured.map((a) => ({ createdAt: a.startedAt, requester: { kind: a.actorKind === "person" ? "Human" : "Agent" } })));
</script>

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
          {@render asking(`About the alert ${a.name} of ${a.title}: `, "Security")}
        </div>
      {/if}
    {/each}
    {#each infected as a (a.app)}
      <Row title="{a.title} runs {badPackages(a.malware?.open ?? 0)}" note={a.cutOff ? "It is cut off from the network until someone decides." : "It still runs. Replace the package, or let it through if it is a false alarm."}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
        {#snippet trail()}<a class="lk" href="/apps/{encodeURIComponent(a.app)}">{#if admin}Decide ›{:else}Look ›{/if}</a>{/snippet}
      </Row>
    {/each}
  </Need>
{/if}

{#if loaded}
  <div class="dwrap top">
    <section class="dsec pic">
      <div class="ch"><span class="ct"><Icon name="sec" /><span>{Word(ls.length)} layers of protection</span></span></div>
      {#if shells.length}
        <div class="two">
          <Dome layers={shells} caught={edge?.caught ?? 0} selected={shown?.key} onpick={(k) => (picked = k)} />
          {#if shown}
            <div class="side">
              {#key shown.key}
                <div class="in">
                  <div class="ds-b first"><b>{shown.label}</b><span class="val {shown.done ? '' : shown.tone}"><i></i>{shown.value}</span></div>
                  <LayerMore
                    layer={shown}
                    {admin}
                    {users}
                    {security}
                    {policy}
                    {protection}
                    {sensor}
                    {quarantine}
                    {malware}
                    {lagging}
                    {logo}
                    second={{ busy: busy === "second", done: done.second, failed: tried.second, run: requireSecond }}
                    onguards={() => (sheet = "guards")}
                    onkept={() => (sheet = "kept")}
                    onalert={(a) => (seen = a)}
                  />
                </div>
              {/key}
            </div>
          {/if}
        </div>
      {/if}
      {#each unknown as k (k)}
        {#each FROM[k].filter((p) => lost[p]) as p (p)}<div class="tfail"><Failure error={lost[p]} doing="reading {LABEL[k].toLowerCase()}" onretry={load} /></div>{/each}
      {/each}
    </section>
  </div>

  <div class="dgrid">
    <Offers {offers} about="Security" />

    {#if edge}
      <Section icon="net" title="Kept out" statement={edge.caught ? `${plural(edge.caught, "attacker")} kept out today` : "Nobody tried to break in today"} caption="Bots try every address on the internet, all day. It is nothing personal.">
        {#if edge.days.length}<CaughtBars days={edge.days} />{/if}
        <div class="why">
          {#each edge.reasons as r (r.reason)}<div><span>{r.reason}</span><i style:width="{(r.count / most) * 100}%"></i><b>{r.count}</b></div>{/each}
        </div>
        {#if bans?.bans?.length || attacked.length}<div class="pline0 end"><button type="button" class="lk" onclick={() => (sheet = "kept")}>{bans?.bans?.length ? `${plural(bans.bans.length, "address", "addresses")} kept out now ›` : "Apps that check their visitors ›"}</button></div>{/if}
      </Section>
    {/if}

    {#if guards}
      {@const base = GUARDS.filter((g) => !g.extra)}
      <Section icon="shield" title="Protections" statement={open.length ? `${open.length === 1 ? "One protection is" : `${Word(open.length)} protections are`} off` : "Every protection is on"} caption={open.length ? `${open.length === 1 ? "The one" : "Those"} with the amber edge ${open.length === 1 ? "leaves" : "leave"} a way open.` : "Attackers stay out, and nobody can use your apps or mailboxes against others."}>
        <div class="board">
          {#each base as g, i (g.key)}<button type="button" class:off={!isOn(guards, g.key)} style:--j={i} title={g.label} onclick={() => (sheet = "guards")}><Icon name={g.icon} /><span>{g.label}</span></button>{/each}
        </div>
        <div class="pline0 end"><button type="button" class="lk" onclick={() => (sheet = "guards")}>{admin ? "Switch and tune them ›" : "What each one does ›"}</button></div>
      </Section>
    {/if}

    {#if signIns && si}
      <Section icon="login" title="Sign-ins" statement={si.statement} caption="Sign-ins of the last 30 days, to the console and the apps. Staying signed in counts once.">
        <SignInBars days={signIns.days} />
        {#if signIns.today.length}
          <Folk who={signIns.today.map((t) => ({ key: t.app, name: title(t.app), note: `${plural(t.people, "person", "people")} today`, kind: "app" as const, mark: logo(t.app), href: `/apps/${encodeURIComponent(t.app)}` }))} />
        {:else}<p class="small">Nobody signed in to an app today yet.</p>{/if}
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
      <Section icon="team" title="Accounts" statement="{admins.length === 1 ? 'One person' : `${Word(admins.length)} people`} can change everything" caption="Admins reach every app and every setting. Keep the list short.">
        <Folk who={admins.map((u) => ({ key: u, name: fullName(u), note: lastLogin(u) ? ago(lastLogin(u)) : "never signed in", href: page(u) }))} />
        {#if dormant.length}
          <p class="lbl">Not used for over {security.dormantAfterDays} days</p>
          <Folk who={dormant.map((u) => ({ key: u, name: fullName(u), note: lastLogin(u) ? ago(lastLogin(u)) : "never signed in", tone: "warn" as const, href: page(u) }))} />
        {/if}
      </Section>
    {:else if lost.security}
      <Section icon="team" title="Accounts" statement="I could not read the accounts"><Failure error={lost.security} onretry={load} /></Section>
    {/if}

    <AskBand title="Unsure about something?" sub="Say what happened, or ask what a warning means." placeholder="What happened?" about="Security" suggest={["Someone clicked a bad link", "What was kept out today?", "Are we safe from ransomware?"]} />

    {#if latest}<Last text="Last here: {latest.security ?? `${actionSaid(latest.action)} by ${who(latest)}`}, {ago(latest.startedAt)}" href="/audit" label="security" {did} />{/if}
  </div>
{/if}

{#if sheet === "guards" && protection}
  <Sheet title="How your cell protects itself" icon="shield" wide onclose={() => (sheet = "")}>
    <Protection {protection} {admin} onchanged={(p) => ((protection = p), void load())} />
  </Sheet>
{:else if sheet === "kept"}
  <Sheet title="Who is kept out" icon="lock" mid onclose={() => (sheet = "")}>
    {#each bans?.bans ?? [] as b (b.address)}
      <Row icon="lock" title={b.address ?? "An address"} note="{b.reason ?? 'caught by the detection'} · kept out until {b.until ? clock24(b.until) : 'later'}">
        {#snippet trail()}
          {#if admin}<button type="button" class="b" disabled={busy === `ban/${b.address}`} onclick={() => liftBan(b.address ?? "")}>Let in</button>{/if}
        {/snippet}
      </Row>
      {@render failure(`ban/${b.address}`)}
    {:else}
      {#if !lost.bans}<p class="says">Nobody is kept out right now. An address that attacks is refused for 4 hours and then forgotten.</p>{/if}
    {/each}
    {#each Object.entries(done).filter(([k]) => k.startsWith("ban/") || k.startsWith("check/")) as [k, text] (k)}<p class="said"><Icon name="check" size={14} />{text}</p>{/each}
    {#each attacked as u (u.app)}
      <Row title="{u.title} checks its visitors" note="{u.why}{u.until ? ` · until ${clock24(u.until)}` : ''}" >
        {#snippet lead()}<AppIcon title={u.title} mark={logo(u.app)} size={32} />{/snippet}
        {#snippet trail()}{#if admin}<button type="button" class="b" disabled={busy === `check/${u.app}`} onclick={() => letAll(u.app, u.title)}>Stop checking</button>{/if}{/snippet}
      </Row>
      {@render failure(`check/${u.app}`)}
    {/each}
    {#if lost.bans}<Failure error={lost.bans} doing="reading who is kept out" onretry={load} />{/if}
    {#if admin}<p class="says foot">Somebody of yours is on the list? <button type="button" class="lk" onclick={() => (sheet = "guards")}>Never refuse your office ›</button></p>{/if}
  </Sheet>
{/if}

{#if seen}
  {@const a = seen}
  <Sheet title="What stood out in {a.title}" icon="eye" onclose={() => (seen = null)}>
    <p class="says lead">{alertLine(a)}</p>
    <p class="says"><b>What it did.</b> {a.text.did}</p>
    <p class="says"><b>Why it matters.</b> {a.text.why}</p>
    <p class="says"><b>{verdictLine(a)}.</b>{a.reason ? ` ${a.reason}` : ""}</p>
    <Tech cells={[["Program", a.program], ["Seen", `${plural(a.count, "time")}, last ${ago(a.lastAt)}`], ...(a.connection ? [["Connection", a.connection] as [string, string]] : []), ...(a.file ? [["File", a.file] as [string, string]] : [])]} />
    {#if admin}<p class="says"><a class="lk" href="{MALWARE}/{encodeURIComponent(a.name)}" onclick={() => (seen = null)}>Decide in Malware protection ›</a></p>{/if}
  </Sheet>
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr);
    gap: var(--s5) var(--s8);
    align-items: center;
  }
  .in {
    animation: rise 0.35s var(--ease) both;
  }
  .val {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .val i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .val.warn i {
    background: var(--warn);
  }
  .val.bad i {
    background: var(--bad);
  }
  .why {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .why div {
    display: grid;
    grid-template-columns: minmax(0, 11em) minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
  }
  .why i {
    height: 6px;
    border-radius: 3px;
    background: var(--viz);
    transform-origin: left;
    animation: growx 0.7s 0.3s var(--ease) both;
  }
  .why b {
    font-variant-numeric: tabular-nums;
  }
  .board {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .board button {
    display: grid;
    align-content: space-between;
    gap: 14px;
    min-height: 92px;
    padding: 10px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    text-align: left;
    animation: pop 0.4s calc(0.1s + var(--j) * 50ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  .board button:hover {
    background: var(--tint2);
  }
  .board button :global(svg) {
    width: 20px;
    height: 20px;
  }
  .board .off {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .lbl {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .said {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    margin: 4px 0;
    font-size: var(--t-sm);
    line-height: var(--lh);
    color: var(--t2);
    max-width: 56ch;
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .foot {
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .tfail {
    margin: 8px 0;
  }
  .b.q {
    background: transparent;
    color: var(--link);
  }
  a.b:not(.p) {
    color: inherit;
  }
  .pact {
    flex-wrap: wrap;
    margin: 4px 0 12px 44px;
  }
  @container sheet (max-width: 860px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
    .pact {
      margin-left: 0;
    }
  }
</style>
