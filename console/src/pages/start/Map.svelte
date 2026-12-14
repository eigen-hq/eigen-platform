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
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Seg from "../../ds/page/Seg.svelte";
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
  const chips = $derived(m ? [["", "Everything"], ["login", "Sign-in"], ...m.services.map((s) => [s.key, s.title]), ...m.world.map((w) => [w.key, w.title])] : []);

  const head = $derived.by(() => {
    if (!m) return { title: "Drawing your cell …", sub: "", dot: "" as const };
    const n = m.apps.length, web = m.gate.web, open = m.gate.open, talk = new Set(m.links.flatMap((l) => [l.from, l.to])).size;
    return {
      title: n ? "How your apps fit together." : "No app runs yet.",
      sub: n ? [`${plural(n, "app")}, ${open ? `${web - open} behind the cell's sign-in, ${open} open without it` : web === n ? "all behind the cell's sign-in" : `every one with a web page behind the cell's sign-in`}.`, talk && `${talk} of them use each other.`].filter(Boolean).join(" ") : "Once an app runs, the map shows what it uses and what it reaches.",
      dot: open ? ("warn" as const) : ("" as const),
    };
  });
</script>

<Head title={head.title} sub={head.sub} dot={head.dot} />

{#if failed}<div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>{/if}

{#if m && m.apps.length}
  <div class="dh">
    <span class="ct"><Icon name="map" /><span>{mode === "flow" ? `Measured ${span}` : "What is wired to what"}</span></span>
    <span class="dh-r"><a class="lk" href="/jobs">What your apps do ›</a><Seg bind:value={mode} options={[["wire", "Connections"], ["flow", "Data flow"]]} label="What the lines show" /></span>
  </div>
  <div class="dwrap">
    <div class="fchips" role="group" aria-label="Light up">
      {#each chips as [k, t] (k)}<button type="button" class:on={sel === k} aria-pressed={sel === k} onclick={() => (sel = k!)}>{t}</button>{/each}
    </div>
    <div class="mapwrap">
      <div class="scroll"><CellMap {m} {sel} flow={mode === "flow"} {markOf} {stateOf} onpick={(k) => (sel = k)} /></div>
      <div class="info" aria-live="polite">
        {#if info}
          <b>{info.title}</b>
          <ul>{#each info.lines as l, i (i)}<li>{l}</li>{/each}</ul>
          <div class="ia">
            {#if info.app}<a class="lk" href="/apps/{encodeURIComponent(info.app)}">Open {info.title} ›</a>{/if}
            {#if ask.can}<button type="button" class="lk" onclick={() => ask.open(`What breaks if ${info.title} is gone, and what does it depend on?`, "Map")}>Ask about it</button>{/if}
          </div>
        {:else if mode === "flow"}
          <b>Data flow {span}</b>
          <div>Thick lines carry much; each kind of number is compared only with its own kind.</div>
          {#if busiest.length}<ul>{#each busiest as x, i (i)}<li>{x.text}: {amount(x.u)}</li>{/each}</ul>{:else}<div>Nothing was measured {span}.</div>{/if}
        {:else}
          <b>Your cell</b>
          <div>On top the world, below it the sign-in everyone comes through. In the middle your apps, at the bottom the services they share. Tap something to see what belongs together.</div>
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
  .fchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 var(--s3);
  }
  .fchips button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    background: var(--surface);
    white-space: nowrap;
    cursor: pointer;
  }
  .fchips button:hover {
    color: var(--ink);
  }
  .fchips button.on {
    background: var(--ink);
    color: var(--bg-page);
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
    gap: var(--s4);
    margin-top: var(--s2);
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
    }
    .scroll :global(svg.map) {
      min-width: 760px;
    }
  }
</style>
