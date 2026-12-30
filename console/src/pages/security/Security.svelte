<script lang="ts">
  // Security (E-552, E-577): the one answer to "are we protected?", counted
  // from the layers the API describes and drawn as shells around the house;
  // what only a person decides comes first, and what the agent can close
  // itself it offers. Admins act, auditors read and change nothing.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import { joining } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { incident, Who, who } from "../../lib/audit";
  import { targetWord } from "../../lib/auditview";
  import { deed, deedLine } from "../../lib/deed";
  import { ROLES } from "../../lib/team";
  import { edgeToday, first, head, layers, names, signInsSaid, Word, type Key } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { MALWARE } from "../../lib/malware";
  import { gaps, settingsOf, was } from "../../lib/protections";
  import { headline as alertLine, needsYou, verdictLine, type Alert } from "../../lib/sensor";
  import { changedSaid, setRules } from "../../lib/signinrule";
  import { plural } from "../../lib/text";
  import { plain } from "../../lib/prose";
  import { ago, clock24, day } from "../../lib/time";
  import { behind } from "../../lib/updates";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Piles from "../../ds/viz/Piles.svelte";
  import Dome from "../../ds/viz/Dome.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import type { PageProps } from "../page";
  import Holes from "./Holes.svelte";
  import LayerMore from "./LayerMore.svelte";
  import Protection from "./Protection.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { admin }: PageProps = $props();
  type S = components["schemas"];

  // Every part on its own: a part the person may not read is left out, any
  // other failure is said where the part would be.
  let security = $state<S["Security"]>();
  let users = $state<S["User"][]>();
  let policy = $state<S["LoginPolicyNow"]>();
  let protection = $state<S["Protection"]>();
  let bans = $state<S["Bans"]>();
  let sensor = $state<S["Sensor"]>();
  let quarantine = $state<S["Quarantine"]>();
  let malware = $state<S["Malware"]>();
  let vulns = $state<S["Vulnerabilities"]>();
  let signIns = $state<S["SignIns"]>();
  let apps = $state<S["App"][]>();
  let changes = $state<S["ChangeRequest"][]>();
  let actions = $state<S["Action"][]>();
  let lost = $state<Record<string, unknown>>({});
  let loaded = $state(false);

  const part = joining(lost);
  // A cell on one computer has no detection at its edge, so nobody is kept out there.
  const noEdge = (e: unknown) => {
    if (e instanceof ApiError && e.problem.code === "detection-none") return undefined;
    throw e;
  };
  async function load(from = api) {
    await Promise.all([
      part("security", from.GET("/v0/security").then(must), (v) => (security = v)),
      part("users", from.GET("/v0/users").then(must), (v) => (users = v)),
      part("policy", from.GET("/v0/login-policy").then(must), (v) => (policy = v)),
      part("protection", from.GET("/v0/protection").then(must), (v) => (protection = v)),
      part("bans", from.GET("/v0/protection/bans").then(must).catch(noEdge), (v) => (bans = v)),
      part("sensor", from.GET("/v0/alerts").then(must), (v) => (sensor = v)),
      part("quarantine", from.GET("/v0/quarantine").then(must), (v) => (quarantine = v)),
      part("malware", from.GET("/v0/malware").then(must), (v) => (malware = v)),
      part("vulns", from.GET("/v0/vulnerabilities").then(must), (v) => (vulns = v)),
      part("signIns", from.GET("/v0/sign-ins").then(must), (v) => (signIns = v)),
      part("apps", from.GET("/v0/apps").then(must), (v) => (apps = v)),
      part("changes", from.GET("/v0/changes").then(must), (v) => (changes = v)),
      part("actions", from.GET("/v0/actions", { params: { query: { limit: 200 } } }).then(must), (v) => (actions = v?.actions)),
    ]);
    loaded = true;
  }
  upToDate(load, { every: 30000 });

  const lagging = $derived(apps && changes ? behind(apps, changes) : undefined);
  const ls = $derived(
    layers({ security, users, policy, protection, sensor: sensor && { machines: sensor.machines, watched: sensor.watched, alerts: sensor.alerts }, quarantine, malware, vulns, behind: lagging, admin }),
  );
  // The layers whose source did not answer: unknown, never "protected".
  const FROM: Record<Key, string[]> = { second: ["security", "users"], edge: ["protection"], sensor: ["sensor"], files: ["quarantine"], packages: ["malware"], holes: ["vulns"], updates: ["apps", "changes"] };
  const unknown = $derived((Object.keys(FROM) as Key[]).filter((k) => FROM[k].some((p) => lost[p])));
  // The head counts what the red card below it holds.
  const asks = $derived((sensor?.alerts ?? []).filter(needsYou).length + (malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0).length);
  const hd = $derived.by(() => {
    const h = head(ls, unknown.length, admin, admin && ask.can && missing.length > 0 && policy?.secondFactorRequired === false);
    return h.dot === "bad" && asks > 1 ? { ...h, sub: `${Word(asks)} things wait for you.` } : h;
  });
  const sorting = $derived((sensor?.alerts ?? []).filter((a) => a.state === "sorting"));
  const acting = $derived.by(() => hd.dot !== "bad" && sorting.length > 0 && !waiting.length && !infected.length);
  $effect(() => dots.set("/security", hd.dot === "bad" ? "bad" : acting ? "warn" : undefined));

  const title = (app: string) => apps?.find((a) => a.name === app)?.title || app;
  const logo = (app: string) => {
    const a = apps?.find((x) => x.name === app);
    return mark(a ? logoKeys(a) : [app]);
  };
  const inWords = (t: string) => targetWord(t, (k, n) => (k === "app" ? title(n) : k === "user" ? fullName(n) : k === "group" ? ROLES.find((r) => r.group === n)?.all : undefined));
  const fullName = (u: string) => users?.find((x) => x.username === u)?.name || u;
  const page = (u: string) => `/team/${encodeURIComponent(u)}`;

  // The picture: what stands in an attacker's way, from the outside in.
  const ORDER: Key[] = ["edge", "second", "files", "packages", "holes", "updates", "sensor"];
  const LABEL: Record<Key, string> = { second: "Two-factor sign-in", edge: "Attacks", sensor: "Running apps", files: "Files and mail", packages: "Packages", holes: "Known vulnerabilities", updates: "Updates" };
  const shells = $derived(ORDER.flatMap((k) => ls.filter((l) => l.key === k)).map((l) => ({ key: l.key, icon: l.icon, label: l.label, value: l.value, done: l.done, tone: l.tone })));
  let picked = $state<string>();

  // What waits for a person: the sensor's alerts and packages known as malicious.
  const waiting = $derived((sensor?.alerts ?? []).filter(needsYou));
  const infected = $derived((malware?.apps ?? []).filter((a) => (a.malware?.open ?? 0) > 0));
  // With something waiting beside the picture, a layer opens once one picks it.
  const beside = $derived(waiting.length > 0 || infected.length > 0);
  const shown = $derived(ls.find((l) => l.key === picked) ?? (beside ? undefined : ls.find((l) => !l.done) ?? ls.find((l) => l.key === "edge") ?? ls[0]));

  // Actions right here, each with its own outcome or failure.
  let busy = $state("");
  let done = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let sure = $state("");
  // The alert whose story is open, and the other sheets of the page.
  let seen = $state<Alert | null>(null);
  let sheet = $state<"" | "kept">("");
  // The app whose known holes are open.
  let holes = $state<S["Vulnerabilities"]["apps"][number] | null>(null);
  const toGates = () => void (location.hash = "gates");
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
    policy = await setRules({ secondFactorRequired, passwordMinLength: policy?.passwordMinLength ?? 12 });
    load();
  };
  const requireSecond = () => act("second", async () => (await setPolicy(true), "Done. Whoever signs in with a password alone connects their phone at the next sign-in."));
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

  // The sign-ins of the month, and who can change everything.
  const si = $derived(signIns ? signInsSaid(signIns) : undefined);
  const admins = $derived(security?.admins ?? []);
  const scripts = $derived(security?.adminScripts ?? []);
  const dormant = $derived(security?.dormant ?? []);
  const lastLogin = (u: string) => users?.find((x) => x.username === u)?.lastLogin;
  const missing = $derived((security?.noSecondFactor ?? []).filter((n) => users?.some((u) => u.username === n && u.active && !u.machine)));

  // What the agent offers: the protection that is off first, then the weakest way in.
  const offers = $derived.by((): (Offer | false)[] => {
    if (!admin) return [];
    const g = open[0];
    const before = g && guards ? was(guards, g) : {};
    const moved = changedSaid(policy, users);
    const asleep = dormant.find((u) => !admins.includes(u) && users?.some((x) => x.username === u && x.active));
    return [
      !!g && {
        key: `guard:${g.key}`,
        say: g.gap,
        why: g.risk,
        yes: "Turn on the protection",
        run: async () => {
          protection = applied(await api.PUT("/v0/protection", { body: g.on }));
          return { said: "The protection is on.", undo: async () => (protection = applied(await api.PUT("/v0/protection", { body: before }))) };
        },
      },
      !!moved && {
        ...moved,
        run: async () => {
          const was = policy!.changed!.was, now = policy!;
          policy = await setRules(was);
          load();
          return { said: moved.said, undo: moved.settable ? async () => ((policy = await setRules(now)), load()) : undefined };
        },
      },
      !moved && missing.length > 0 && policy?.secondFactorRequired === false && {
        key: `second:${missing.join(",")}`,
        say: `${names(missing.map((n) => first(users, n)))} ${missing.length === 1 ? "signs" : "sign"} in with a password alone.`,
        why: "A stolen password is enough to get in.",
        yes: "Require two-factor sign-in",
        run: async () => {
          await setPolicy(true);
          return { said: "Done. They set it up at their next sign-in.", undo: () => setPolicy(false) };
        },
      },
      !!asleep && {
        key: `dormant:${asleep}`,
        say: `${first(users, asleep)}'s account sleeps.`,
        why: "Locked, it keeps its mail and files.",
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
  const SEC = /^(setProtection|liftBan|decideAlert|setLoginPolicy|setMalwareScanner|releaseFind|deleteFind|lockUser|unlockUser|setLeave|cancelLeave|leave|resetAuthenticators|holdMailSender|releaseMailSender|lockMailSender|warnAdmins|noticeAttack)$/;
  const secured = $derived((actions ?? []).filter((a) => a.security || SEC.test(a.action)));
  const latest = $derived(secured[0]);
  // What the platform and its agents did here by themselves, as Last counts it.
  const did = $derived(secured.filter((a) => !incident(a)).map((a) => ({ createdAt: a.startedAt, requester: { kind: a.actorKind === "person" ? "Human" : "Agent" } })));
</script>

{#snippet gates()}
  {#if protection}
    <section class="dsec wide" id="gates"><Fence>
      <div class="ch"><span class="ct"><Icon name="shield" /><h2>Protections</h2></span></div>
      <div class="ds-b"><b>{open.length ? `${Word(open.length)} ${open.length === 1 ? "protection" : "protections"} should be on` : "Every protection is on"}</b></div>
      <Protection {protection} {admin} onchanged={(p) => ((protection = p), void load())} />
    </Fence></section>
  {/if}
{/snippet}
{#snippet blocked()}
  {#if edge}
    <Section icon="net" title="Blocked" statement={edge.caught ? `${plural(edge.caught, "attacker")} today` : "Nobody tried today"} >
      {#if edge.days.length}<Piles foes days={edge.days.map((n, i) => ({ when: i === edge.days.length - 1 ? "Today" : day(new Date(Date.now() - (edge.days.length - 1 - i) * 864e5).toISOString()), note: `${n} caught`, up: n }))} label="Caught in the last {edge.days.length} days: {edge.days.reduce((n, v) => n + v, 0)}, {edge.days.at(-1)} today" />{/if}
      <div class="why">
        {#each edge.reasons as r}<div><b>{r.count}</b><span>{r.reason}</span></div>{/each}
      </div>
      {#if bans?.bans?.length || attacked.length}<div class="pline0 end"><button type="button" class="lk" onclick={() => (sheet = "kept")}>{bans?.bans?.length ? `${plural(bans.bans.length, "address", "addresses")} blocked now ›` : "Apps that check their visitors ›"}</button></div>{/if}
    </Section>
  {/if}
{/snippet}
{#snippet comings()}
  {#if signIns && si}
    <Section icon="login" title="Sign-ins" statement={si.statement}>
      <Piles days={signIns.days.map((d, i) => ({ when: i === signIns!.days.length - 1 ? "Today" : day(d.day), note: `${d.signIns} signed in, ${d.failed} failed`, up: d.signIns, down: d.failed }))} legend={["signed in", "failed"]} label="Sign-ins of the last {signIns.days.length} days: {signIns.days.reduce((n, d) => n + d.signIns, 0)} sign-ins, {si.failed} failed tries" />
      {#if signIns.today.length}
        <Folk who={signIns.today.map((t) => ({ key: t.app, name: title(t.app), note: plural(t.people, "person", "people"), kind: "app" as const, mark: logo(t.app), href: `/apps/${encodeURIComponent(t.app)}` }))} />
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
    <Section icon="login" title="Sign-ins" statement="I could not read the sign-ins"><Failure error={lost.signIns} onretry={() => load()} /></Section>
  {/if}
{/snippet}
{#snippet accounts()}
  {#if security}
    <Section icon="team" title="Accounts" statement="{admins.length === 1 ? 'One person' : `${Word(admins.length)} people`}{scripts.length ? ` and ${Word(scripts.length).toLowerCase()} ${scripts.length === 1 ? 'script' : 'scripts'}` : ''} can change everything" wide>
      <div class="acc">
        <Folk who={admins.map((u) => ({ key: u, name: fullName(u), href: page(u) }))} />
        {#if scripts.length}
          <div>
            <p class="lbl"><Icon name="tools" size={14} />Scripts</p>
            <Folk who={scripts.map((u) => ({ key: u, name: fullName(u), note: "full rights", href: page(u) }))} />
          </div>
        {/if}
        {#if dormant.length}
          <div>
            <p class="lbl"><Icon name="moon" size={14} />Asleep</p>
            <Folk who={dormant.map((u) => ({ key: u, name: fullName(u), note: lastLogin(u) ? `since ${ago(lastLogin(u))}` : "never here", tone: "warn" as const, href: page(u) }))} />
          </div>
        {/if}
      </div>
    </Section>
  {:else if lost.security}
    <Section icon="team" title="Accounts" statement="I could not read the accounts"><Failure error={lost.security} onretry={() => load()} /></Section>
  {/if}
{/snippet}

{#snippet failure(key: string)}{#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet asking(about: string, hello: string)}{#if ask.can}<button type="button" class="b q askq" aria-label="Ask" onclick={() => ask.open("", about, false, hello)}><Icon name="chat" size={14} /><span>Ask</span></button>{/if}{/snippet}

{#if !loaded}
  <Waiting title="Looking at your protection" />
{:else}
  <Head title={hd.title} sub={acting ? `Ops is looking at ${sorting[0]!.title}.` : hd.sub} dot={hd.dot} {acting} about="Security" />
{/if}

{#if loaded}
  <Front>
    {#snippet side()}
{#if waiting.length || infected.length}
  <Need title={admin ? "Waits for you" : "Waits for an admin"}>
    {#each waiting as a (a.name)}
      <Row title={alertLine(a)} note="{verdictLine(a)} · {ago(a.lastAt)}">
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
      </Row>
      {#if done[a.name]}
        <Notice>{done[a.name]}</Notice>
      {:else}
        {@render failure(a.name)}
        {#if sure === a.name}
          <p class="said">Nobody opens {a.title}, and it reaches nothing outside its own data, until you put it back. A backup is taken when it has backups.</p>
        {/if}
        <div class="pact" role="group" aria-label={alertLine(a)}>
          {#if admin && a.state === "unsure"}
            {#if sure === a.name}
              <button type="button" class="b p" disabled={busy === a.name} onclick={() => decide(a, "malicious")}>Yes, disconnect it</button>
              <button type="button" class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}
              <button type="button" class="b p" onclick={() => (sure = a.name)}>Disconnect it</button>
              <button type="button" class="b" disabled={busy === a.name} onclick={() => decide(a, "harmless")}>It's harmless</button>
            {/if}
          {:else if admin}
            <a class="b p" href="{MALWARE}/{encodeURIComponent(a.name)}">{a.state === "left" ? "Decide about its data" : "Decide how it comes back"}</a>
          {/if}
          <button type="button" class="b" onclick={() => (seen = a)}>What it did</button>
          {@render asking(`the alert ${a.name} of the app ${a.app}`, `${alertLine(a)}. What do you want to know about it?`)}
        </div>
      {/if}
    {/each}
    {#each infected as a (a.app)}
      <Row title="{a.title} brought malware along" note={a.cutOff ? "disconnected" : "still runs"}>
        {#snippet lead()}<AppIcon title={a.title} mark={logo(a.app)} state="need" size={32} />{/snippet}
        {#snippet trail()}<a class="lk" href="/apps/{encodeURIComponent(a.app)}">{#if admin}Decide ›{:else}Look ›{/if}</a>{/snippet}
      </Row>
    {/each}
  </Need>
{/if}
    <Offers {offers} about="Security" />
    {/snippet}
    {#snippet asks()}
    <AskBand
      title="Unsure about something?"
      placeholder="Someone clicked a bad link"
      about="Security"
      deeds={[
        { icon: "warn", label: "Data got out", href: "/privacy#tell" },
        { icon: "desktop", label: "A computer is gone", href: "/devices" },
        !!edge && { icon: "lock", label: "Someone is blocked", go: () => (sheet = "kept") },
      ]}
      suggest={["What was blocked today?", "Are we safe from ransomware?"]}
    />
    {/snippet}
    <section class="dsec pic"><Fence>
      <div class="ch"><span class="ct"><Icon name="sec" /><h2>{Word(ls.length)} layers of protection</h2></span></div>
      {#if shells.length}
        <div class="two">
          <Dome layers={shells} caught={edge?.caught ?? 0} selected={shown?.key} onpick={(k) => (picked = k)} />
          {#if shown && !phone.current}
            <div class="side">{@render layerPart()}</div>
          {/if}
        </div>
      {/if}
      {#if unknown.length}
        <div class="ds-b"><b>{unknown.length === ORDER.length ? "I could not check any layer" : `I could not check ${unknown.length === 1 ? "one layer" : `${Word(unknown.length).toLowerCase()} layers`}`}</b><span>{names(unknown.map((k) => LABEL[k]))}</span></div>
        <div class="tfail"><Failure error={lost[FROM[unknown[0]!].find((p) => lost[p])!]} doing="reading {unknown.map((k) => LABEL[k].toLowerCase()).join(', ')}" onretry={() => load()} /></div>
      {/if}
    </Fence></section>
  </Front>

  <div class="dgrid">
    <More
      title="More"
      wide
      lines={[
        !!protection && { key: "gates", icon: "shield", name: "Protections", is: open.length ? `${open.length} should be on` : "all on", tone: open.length ? "warn" : undefined, body: gates, wide: true },
        !!edge && { key: "blocked", icon: "net", name: "Blocked", is: edge.caught ? `${plural(edge.caught, "attacker")} today` : "nobody today", body: blocked },
        ((!!signIns && !!si) || !!lost.signIns) && { key: "sign-ins", icon: "login", name: "Sign-ins", is: lost.signIns ? "could not be read" : `${signIns!.days.at(-1)?.signIns ?? 0} today`, body: comings },
        (!!security || !!lost.security) && { key: "accounts", icon: "team", name: "Accounts", is: lost.security ? "could not be read" : plural(admins.length, "admin"), body: accounts },
      ]}
    />

    {#if latest}<Last text="Last here: {latest.security ?? `${deedLine(latest, inWords)}, by ${latest.actorKind === "person" ? fullName(latest.actor) : who(latest)}`}, {ago(latest.startedAt)}" href="/audit" label="security" {did} />{/if}
  </div>
{/if}

{#if sheet === "kept"}
  <Sheet title="Who is blocked" icon="lock" mid onclose={() => (sheet = "")}>
    {#each bans?.bans ?? [] as b (b.address)}
      <Row icon="lock" title={b.address ?? "An address"} note="{b.reason ?? 'caught by the detection'} · {b.until ? `blocked until ${clock24(b.until)}` : 'blocked for now'}">
        {#snippet trail()}
          {#if admin}<button type="button" class="b" disabled={busy === `ban/${b.address}`} onclick={() => liftBan(b.address ?? "")}>Give access</button>{/if}
        {/snippet}
      </Row>
      {@render failure(`ban/${b.address}`)}
    {:else}
      {#if !lost.bans}<p class="says">Nobody is blocked right now. An address that attacks is refused for 4 hours and then forgotten.</p>{/if}
    {/each}
    {#each Object.entries(done).filter(([k]) => k.startsWith("ban/") || k.startsWith("check/")) as [k, text] (k)}<Notice>{text}</Notice>{/each}
    {#each attacked as u (u.app)}
      <Row title="{u.title} checks its visitors" note="{u.why}{u.until ? ` · until ${clock24(u.until)}` : ''}" >
        {#snippet lead()}<AppIcon title={u.title} mark={logo(u.app)} size={32} />{/snippet}
        {#snippet trail()}{#if admin}<button type="button" class="b" disabled={busy === `check/${u.app}`} onclick={() => letAll(u.app, u.title)}>Stop checking</button>{/if}{/snippet}
      </Row>
      {@render failure(`check/${u.app}`)}
    {/each}
    {#if lost.bans}<Failure error={lost.bans} doing="loading who is blocked" onretry={() => load()} />{/if}
    {#if admin}<p class="says foot">Somebody of yours is on the list? <button type="button" class="lk" onclick={() => ((sheet = ""), toGates())}>Never refuse your office ›</button></p>{/if}
  </Sheet>
{/if}

{#if holes}
  {@const h = holes}
  <Sheet title="Known vulnerabilities in {h.title}" icon="bug" mid onclose={() => (holes = null)}>
    <Holes app={h.app} title={h.title} check={h.check} takesUpdates={h.takesUpdates} {admin} />
  </Sheet>
{/if}

{#if seen}
  {@const a = seen}
  <Sheet title="What stood out in {a.title}" icon="eye" onclose={() => (seen = null)}>
    <p class="says lead">{alertLine(a)}</p>
    <p class="says"><b>What it did.</b> {a.text.did}</p>
    <p class="says"><b>Why it matters.</b> {a.text.why}</p>
    <p class="says"><b>{verdictLine(a)}.</b>{a.reason ? ` ${plain(a.reason)}` : ""}</p>
    <Tech cells={[["Program", a.program], ["Seen", `${plural(a.count, "time")}, last ${ago(a.lastAt)}`], ...(a.connection ? [["Connection", a.connection] as [string, string]] : []), ...(a.file ? [["File", a.file] as [string, string]] : [])]} />
    {#if admin}<p class="says"><a class="lk" href="{MALWARE}/{encodeURIComponent(a.name)}" onclick={() => (seen = null)}>Decide in Malware protection ›</a></p>{/if}
  </Sheet>
{/if}

{#snippet layerPart()}{#if shown}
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
                    {vulns}
                    {lagging}
                    {logo}
                    second={{ busy: busy === "second", done: done.second, failed: tried.second, run: requireSecond }}
                    onguards={toGates}
                    onkept={() => (sheet = "kept")}
                    onalert={(a) => (seen = a)}
                    onholes={(a) => (holes = a)}
                  />
                </div>
              {/key}
{/if}{/snippet}
{#if phone.current && picked && shown}
  <Sheet title={shown.label} icon="sec" onclose={() => (picked = undefined)}>{@render layerPart()}</Sheet>
{/if}

<style>
  .pic {
    display: flex;
    flex-direction: column;
  }
  .two {
    flex: 1;
    margin-top: 30px;
    display: grid;
    grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr);
    gap: var(--s5) var(--s8);
  }
  .two:not(:has(.side)) {
    grid-template-columns: minmax(0, 1fr);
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
    display: flex;
    flex-wrap: wrap;
    gap: 6px 22px;
    margin-top: var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .why div {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .why b {
    font-size: var(--t-title);
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  #gates {
    scroll-margin-top: 76px;
  }
  .acc {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--s4) var(--s8);
  }
  .lbl {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 var(--s2);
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
  @container sec (max-width: 760px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @container sheet (max-width: 860px) {
    .pact {
      margin-left: 0;
    }
  }
</style>
