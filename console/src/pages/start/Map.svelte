<script lang="ts">
  // Map (E-530, E-552): how the apps hang together. The world on top, the
  // sign-in everyone comes through, the apps, and the services they share;
  // which app uses which, and in "Data flow" how much the cell measured on
  // each line. A tap lights what belongs together and says it in words.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { amount, cellMap } from "../../lib/cellmap";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { Word } from "../../lib/soul";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import CellMap from "../../ds/viz/CellMap.svelte";
  import { appBadge } from "../start";
  import type { PageProps } from "../page";

  type S = components["schemas"];
  let { onnavigate }: PageProps = $props();

  let apps = $state<S["App"][] | null>(null);
  let wiring = $state<S["Wiring"]>();
  let boundary = $state<S["Boundary"]>();
  let graph = $state<S["ContextGraph"]>();
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  type Part = [string, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  async function load() {
    try {
      const a = must(await api.GET("/v0/apps"));
      const parts: Part[] = [
        ["the measured wiring", () => api.GET("/v0/wiring", { params: { query: { range: "24h" } } })],
        ["who gets in and what leaves", () => api.GET("/v0/boundary")],
        ["the knowledge", () => api.GET("/v0/context/graph")],
      ];
      const got = await Promise.allSettled(parts.map(([, p]) => p().then(must)));
      const lost: string[] = [];
      got.forEach((r, i) => {
        if (r.status === "rejected" && !(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(parts[i]![0]);
      });
      const v = <T,>(i: number) => (got[i]!.status === "fulfilled" ? ((got[i] as PromiseFulfilledResult<unknown>).value as T) : undefined);
      wiring = v<S["Wiring"]>(0) ?? wiring;
      boundary = v<S["Boundary"]>(1) ?? boundary;
      graph = v<S["ContextGraph"]>(2) ?? graph;
      apps = a;
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, 60000);
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(reload.run, 1000);
      },
      () => {},
    );
    return () => (clearInterval(t), clearTimeout(soon), reload.stop(), stop());
  });

  const knows = $derived.by(() => {
    const n = new Map<string, number>();
    for (const e of graph?.entries ?? []) if (e.app) n.set(e.app, (n.get(e.app) ?? 0) + 1);
    return n;
  });
  const m = $derived(apps ? cellMap(apps, wiring, boundary, knows) : null);
  const byName = $derived(new Map((apps ?? []).map((a) => [a.name, a])));
  const markOf = (app: string) => mark(logoKeys(byName.get(app) ?? { name: app }));
  const stateOf = (app: string) => {
    const a = byName.get(app);
    return a ? appBadge(a) : "";
  };
  const title = (app: string) => byName.get(app)?.title || app;

  let mode = $state<"wire" | "flow">("wire");
  let sel = $state("");
  const VIA: Record<S["WiringLink"]["via"], string> = { sharedDatabase: "shares its database with", model: "asks the model", platformApi: "asks the platform for its people", agent: "is worked on by", calls: "calls", tools: "uses the tools of" };

  // What the panel says about what is picked, in words.
  const info = $derived.by(() => {
    if (!m) return null;
    const a = m.apps.find((x) => x.name === sel);
    if (a) {
      const talks = m.links.filter((l) => l.from === a.name || l.to === a.name).map((l) => (l.from === a.name ? `${VIA[l.via][0]!.toUpperCase()}${VIA[l.via].slice(1)} ${title(l.to)}` : `${title(l.from)} ${VIA[l.via]} it`) + (l.used ? `: ${amount(l.used)}` : ""));
      return {
        title: a.title,
        lines: [
          !a.web ? "Has no web page" : a.signIn ? "People sign in through the cell" : "Open without the cell's sign-in",
          ...a.uses.map((k) => {
            const s = m.services.find((x) => x.key === k)!;
            const u = m.measured.get(`${a.name}|${k}`);
            return `${s.title}${u ? `: ${amount(u)} ${span}` : ""}`;
          }),
          ...talks,
          ...a.out.map((k) => `Reaches ${m.world.find((w) => w.key === k)?.title.toLowerCase() ?? k}`),
        ],
        app: a.name,
      };
    }
    const s = m.services.find((x) => x.key === sel);
    if (s) return { title: s.title, lines: [`${s.metric}.`, s.users.length ? `Used by ${s.users.map(title).join(", ")}.` : "No app uses it yet."] };
    const w = m.world.find((x) => x.key === sel);
    if (w) return { title: w.title, lines: [`${w.sub[0]!.toUpperCase()}${w.sub.slice(1)}.`, ...(w.apps.length ? [`Connected: ${w.apps.map(title).join(", ")}.`] : [])] };
    if (sel === "login")
      return { title: "Sign-in", lines: [`One account for ${m.gate.web - m.gate.open} of ${plural(m.gate.web, "app")} with a web page.`, ...(m.gate.open ? [`Open without it: ${m.apps.filter((x) => x.web && !x.signIn).map((x) => x.title).join(", ")}.`] : []), ...(m.gate.people ? [`${plural(m.gate.people, "person", "people")} with an account.`] : [])] };
    return null;
  });
  const span = $derived(wiring ? { "1h": "in the last hour", "24h": "in 24 hours", "7d": "in 7 days", "30d": "in 30 days" }[wiring.range] : "");
  const busiest = $derived.by(() => {
    if (!m) return [];
    const all = [...[...m.measured].map(([k, u]) => ({ text: `${title(k.split("|")[0]!)} to ${m.services.find((s) => s.key === k.split("|")[1])?.title ?? ""}`, u })), ...m.links.flatMap((l) => (l.used ? [{ text: `${title(l.from)} to ${title(l.to)}`, u: l.used }] : []))];
    return all.sort((a, b) => b.u.count - a.u.count).slice(0, 3);
  });
  // Where each part of the map is run.
  const PLACE: Record<string, [string, string]> = {
    login: ["/access", "Access"], db: ["/databases", "Databases"], files: ["/storage", "Storage"], mail: ["/mail", "Mail"], ai: ["/ai", "AI"], know: ["/knowledge", "Knowledge"], tools: ["/agents", "Agents"],
    net: ["/in-and-out", "In and out"], lan: ["/in-and-out", "In and out"], prov: ["/ai", "AI"], mx: ["/mail", "Mail"], bk: ["/backups", "Backups"],
  };
  const place = (k: string): [string, string] | undefined => PLACE[k] ?? (byName.has(k) ? [`/apps/${encodeURIComponent(k)}`, title(k)] : undefined);
  const down = $derived(m ? m.apps.filter((a) => stateOf(a.name) === "need") : []);
  const bare = $derived(m ? m.apps.filter((a) => a.web && !a.signIn) : []);
  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    const x = down[0], o = bare[0];
    const by = x && m ? [...new Set(m.links.filter((l) => l.to === x.name && l.from !== x.name).map((l) => title(l.from)))] : [];
    return [
      !!x && {
        key: `down/${x.name}/${x.app.phase}/${x.app.cutOff}`,
        say: x.app.cutOff ? `${x.title} is cut off from the network.` : `${x.title} does not run right now.`,
        why: by.length ? `${new Intl.ListFormat("en").format(by)} ${by.length === 1 ? "uses" : "use"} it. Its page says what happened and what helps.` : "No other app uses it. Its page says what happened and what helps.",
        yes: "Open it",
        href: place(x.name)![0],
      },
      !!o && {
        key: `bare/${bare.map((a) => a.name).join()}`,
        say: bare.length === 1 ? `${o.title} opens without the sign-in.` : `${bare.length} apps open without the sign-in.`,
        why: `Whoever reaches the address gets in${bare.length > 1 ? `: ${new Intl.ListFormat("en").format(bare.map((a) => a.title))}` : ""}. Fine for a public page; if it is not one, say who may open it.`,
        yes: "Look at it",
        href: place(o.name)![0],
      },
    ];
  });
  const chips = $derived(m ? [["", "Everything"], ["login", "Sign-in"], ...m.services.map((s) => [s.key, s.title])] : []);

  const head = $derived.by(() => {
    if (!m) return { title: "Drawing your cell …", sub: "", dot: "" as const };
    const n = m.apps.length, open = m.gate.open;
    return {
      title: !n ? "No app runs yet." : down.length === 1 ? `${down[0]!.title} needs a look.` : down.length ? `${Word(down.length)} apps need a look.` : "Everything is connected.",
      sub: n ? [down.length ? "Faded on the map, with a red line to what they use." : `${plural(n, "app")}, one sign-in, the services they share, and what they reach outside.`, open && `${plural(open, "app")} ${open === 1 ? "opens" : "open"} without the sign-in.`].filter(Boolean).join(" ") : "Once an app runs, the map shows what it uses and what it reaches.",
      dot: down.length ? ("bad" as const) : open ? ("warn" as const) : ("" as const),
    };
  });
</script>

<Head title={head.title} sub={head.sub} dot={head.dot} about="Map" />

{#if failed}<div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>{/if}

{#if m && m.apps.length}
  <div class="dgrid of"><Offers {offers} about="Map" max={1} /></div>
  <div class="dwrap bd">
    <div class="mbar">
      <div class="fchips" role="group" aria-label="What the lines show">
        {#each [["wire", "Connections"], ["flow", "Data flow"]] as [k, t] (k)}<button type="button" class:on={mode === k} aria-pressed={mode === k} onclick={() => (mode = k as "wire" | "flow")}>{t}</button>{/each}
      </div>
      <div class="fchips" role="group" aria-label="Light up">
        {#each chips as [k, t] (k)}<button type="button" class:on={sel === k} aria-pressed={sel === k} onclick={() => (sel = k!)}>{t}</button>{/each}
      </div>
      <a class="lk jobs" href="/jobs">What your apps do ›</a>
    </div>
    <div class="mapwrap">
      <div class="scroll"><CellMap {m} {sel} flow={mode === "flow"} {markOf} {stateOf} onpick={(k) => (sel = k)} onopen={(k) => place(k) && onnavigate(place(k)![0])} /></div>
      <div class="info" aria-live="polite">
        {#if info}
          <b>{info.title}</b>
          <ul>{#each info.lines as l, i (i)}<li>{l}</li>{/each}</ul>
          <div class="ia">
            {#if place(sel)}<a class="b p" href={place(sel)![0]}>Open {place(sel)![1]}</a>{/if}
            {#if ask.can}<button type="button" class="b" onclick={() => ask.open(`What breaks if ${info.title} is gone, and what does it depend on?`, "Map")}>Ask about it</button>{/if}
          </div>
        {:else if mode === "flow"}
          <b>Data flow {span}</b>
          <div>Thick lines and fast dots carry much; each kind of number is compared only with its own kind.</div>
          {#if busiest.length}<ul>{#each busiest as x, i (i)}<li>{x.text}: {amount(x.u)}</li>{/each}</ul>{:else}<div>Nothing was measured {span}.</div>{/if}
        {:else}
          <b>Your cell</b>
          <div>On top the world, below it the sign-in everyone comes through. In the middle your apps, at the bottom the services they share. Tap something to see what belongs together; a dot is something that really ran {span}.</div>
        {/if}
      </div>
    </div>
    {#if m.problems.length || missed.length}
      <p class="small lg-m">Some parts may be missing: {[...m.problems, ...missed.map((x) => `${x} could not be read`)].join("; ")}. <button class="lk" onclick={load}>Try again</button></p>
    {/if}
  </div>
  <div class="dgrid">
    <AskBand title="Questions about how it fits?" sub="Ask what breaks if something goes, or what talks to what." placeholder="What do you want to know?" about="/map" suggest={["What breaks if I remove the shared database?", "Which app talks to the internet?"]} />
  </div>
{:else if apps}
  <div class="dwrap dtop"><button type="button" class="lk" onclick={() => onnavigate("/catalog")}>Find an app in the catalog ›</button></div>
{/if}

<style>
  .of {
    margin-top: var(--s8);
    padding-bottom: 0;
  }
  .of:empty {
    margin-top: 0;
  }
  .bd {
    margin-top: var(--s4);
  }
  .mbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s4);
    align-items: center;
    margin: 0 0 var(--s3);
  }
  .fchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: var(--s2) 0;
  }
  .jobs {
    margin-left: auto;
    font-size: var(--t-sm);
  }
  .fchips button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--ink);
    background: var(--raised);
    white-space: nowrap;
    cursor: pointer;
  }
  .fchips button:hover {
    color: var(--ink);
  }
  .fchips button.on {
    background: var(--primary);
    color: var(--on-primary);
  }
  .mapwrap {
    background: var(--surface);
    border-radius: var(--r-lg);
    box-shadow: var(--shadow-sm);
    position: relative;
    overflow: hidden;
  }
  .info {
    margin: 0 var(--s3) var(--s3);
    background: color-mix(in oklch, var(--surface) 80%, transparent);
    backdrop-filter: blur(var(--blur, 12px));
    border-radius: var(--r-md);
    padding: var(--s3);
    font-size: var(--t-cap);
    box-shadow: var(--shadow-sm);
    max-width: 520px;
  }
  .info b {
    font-size: var(--t-body);
    display: block;
  }
  .info ul {
    margin: 6px 0 0;
    padding-left: 16px;
  }
  .ia {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s3);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  @media (max-width: 720px) {
    .scroll {
      overflow-x: auto;
      mask-image: linear-gradient(90deg, #000 calc(100% - 28px), transparent);
    }
    .scroll :global(svg.map) {
      min-width: 760px;
    }
  }
</style>
