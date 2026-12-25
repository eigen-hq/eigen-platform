<script lang="ts">
  // Every install at once (E-410): one line from where apps come from to
  // where they run, and each app standing at the station it is at. What
  // waits for a person carries the red mark. Under it what did not work,
  // each with its way on, and what arrived lately.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { ended, failure, focus, made, outside, PHASES, phases, startable, type Deploy, type PhaseKey } from "../../lib/deploy";
  import { imageKey, logoKeys, mark } from "../../lib/logos";
  import { visit } from "../../lib/visit";
  import { itemPath } from "../../lib/route";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { lower } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon, { type AppState } from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Wires from "../../ds/viz/Wires.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { titled, WORDS } from "./words";
  import Fence from "../../ds/page/Fence.svelte";

  let { onnavigate }: { onnavigate: (href: string) => void } = $props();
  let all = $state<Deploy[] | null>(null);
  let failed = $state<unknown>(null);
  async function load(from = api) {
    try {
      all = must(await from.GET("/v0/deploys"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const moving = $derived((all ?? []).filter((d) => !ended(d)));
  const quick = $derived(!all || moving.length > 0);
  const reload = visit(load);
  $effect(() => {
    untrack(reload.run);
    return reload.stop;
  });
  $effect(() => {
    const t = setInterval(reload.run, quick ? 4000 : 20_000);
    return () => clearInterval(t);
  });

  const nameOf = (d: Deploy) => d.start?.name ?? d.proposedName ?? d.name;
  const logoOf = (d: Deploy) => mark([...logoKeys({ name: nameOf(d) }), d.input.kind === "image" && d.input.url ? imageKey(d.input.url) : "", d.input.catalog ?? ""].filter(Boolean));
  const waits = (d: Deploy) => !ended(d) && (!!d.malware?.open || startable(d) || d.stage === "WaitingForYou" || d.stage === "WaitingForApproval");
  const says = (d: Deploy) => (d.malware?.open ? "Stopped" : startable(d) ? "Name it" : d.waitsFor === "no-room" ? "Waits for memory" : d.asks?.length ? "Asks to reach out" : d.stage === "WaitingForApproval" ? "Install?" : d.stage === "WaitingForYou" ? (d.credentials.some((c) => !c.set && !c.optional) ? "Needs a value" : "Asks you") : (WORDS[d.stage] ?? d.stage));

  const STATIONS: { key: PhaseKey; icon: IconName }[] = [
    { key: "read", icon: "cloud" },
    { key: "understand", icon: "search" },
    { key: "prepare", icon: "tools" },
    { key: "install", icon: "lock" },
    { key: "check", icon: "eye" },
  ];
  const line = $derived(
    STATIONS.map((st) => ({ ...st, title: PHASES.find((p) => p.key === st.key)!.title, apps: moving.filter((d) => { const k = focus(phases(d)).key; return k === st.key || (k === "try" && st.key === "prepare"); }).sort((a, b) => Number(waits(b)) - Number(waits(a)) || b.createdAt.localeCompare(a.createdAt)) })),
  );
  const need = $derived(moving.filter(waits));
  const broke = $derived((all ?? []).filter((d, i) => d.stage === "Failed" && !(all ?? []).slice(0, i).some((x) => nameOf(x) === nameOf(d))));
  const there = $derived((all ?? []).filter((d, i) => d.stage === "Ready" && (all ?? []).findIndex((x) => x.stage === "Ready" && nameOf(x) === nameOf(d)) === i));
  let more = $state(false);

  const DAY = 864e5;
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    const out = broke.find(outside);
    const old = need.filter((d) => Date.now() - Date.parse(d.history.at(-1)?.at ?? d.createdAt) > 3 * DAY).at(-1);
    return [
      out && {
        key: `company/${out.name}`,
        say: `Run ${titled(nameOf(out))} for the company?`,
        why: "The sandbox cannot run it.",
        yes: "Prepare it",
        run: async () => {
          const d = made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: nameOf(out) } })));
          onnavigate(itemPath("/deploys", d.name));
          return { said: "It is on its way." };
        },
      },
      old && {
        key: `old/${old.name}`,
        say: `Let ${titled(nameOf(old))} go?`,
        why: `It still waits; its last step was ${ago(old.history.at(-1)?.at ?? old.createdAt)}.`,
        yes: "Cancel it",
        run: async () => {
          must(await api.POST("/v0/deploys/{name}/cancel", { params: { path: { name: old.name } } }));
          await load();
          return { said: "Gone. Nothing of it stays." };
        },
      },
    ];
  });
  const head = $derived(need.length ? `${plural(need.length, "install")} ${need.length === 1 ? "needs" : "need"} you.` : moving.length ? `${plural(moving.length, "app is", "apps are")} on the way.` : all && !all.length ? "No app was set up yet." : "Nothing is on its way.");
  const tile = (d: Deploy): AppState => (waits(d) ? "need" : "upd");
</script>

{#if failed && !all}
  <Head title="Installs" />
  <div class="dwrap dtop"><Failure error={failed} doing="reading the installs" onretry={() => load()} /></div>
{:else if !all}
  <Waiting title="Looking at the installs" />
{:else}
  <Head title={head} sub={all.length ? undefined : "Here you watch each one come in."} />
  <div class="dgrid top" class:first={!all.length}>
    {#if moving.length}
      <section class="dsec wide" aria-label="Where each install is"><Fence>
        <div class="pic">
        <Wires wires={line.map((st, i) => ({ from: st.key, to: line[i + 1]?.key ?? "end", state: line.slice(i + 1).some((x) => x.apps.length) ? "works" : "rest" }))} />
        <ol class="line">
          {#each line as st (st.key)}
            <li class:empty={!st.apps.length}>
              <ul>
                {#each st.apps as d (d.name)}
                  <li class:go={!waits(d)}>
                    <a href={itemPath("/deploys", d.name)} aria-label="{titled(nameOf(d))}: {says(d)}"><AppIcon title={titled(nameOf(d))} mark={logoOf(d)} state={tile(d)} size={52} /><span><b>{titled(nameOf(d))}</b>{" "}<small class:need={waits(d)}>{says(d)}</small></span></a>
                  </li>
                {/each}
              </ul>
              <span class="st" data-at={st.key} class:on={st.apps.length} class:live={st.apps.some((d) => !waits(d))}><Icon name={st.icon} size={18} /></span><em>{st.title}</em>
            </li>
          {/each}
          <li class="end"><ul></ul><span class="st" data-at="end"><Icon name="globe" size={18} /></span><em>Running</em></li>
        </ol>
        </div>
      </Fence></section>
    {:else if !all.length}
      <First
        stops={[
          { key: "say", title: "You say what", note: "an app, or what you need it for", icon: "chat" },
          { key: "try", title: "I try it out", note: "closed off, where it can break nothing", icon: "eye", empty: true },
          { key: "set", title: "I set it up", note: "sign-in, address, backup", icon: "tools", empty: true },
          { key: "run", title: "Your people use it", note: "with the account they have", icon: "team", empty: true },
        ]}
        label="You say which app, I try it out, I set it up, and your people use it."
        title="Which app shall I set up?"
        why="You see each step here while I work. I only come to you when something is yours to decide."
      ><a class="b p" href="/catalog">Find an app</a></First>
    {:else}
      <section class="dsec wide calm"><Fence><Mascot mood="happy" size={64} ring /><b>Shall I set something up?</b><a class="b p" href="/catalog">New app</a></Fence></section>
    {/if}
    <Offers {offers} about="Installs" />
    {#if broke.length}
      <Section icon="warn" title="Did not work" statement={plural(broke.length, "install")}>
        <div class="bad">
          {#each broke.slice(0, more ? undefined : 4) as d (d.name)}
            <a href={itemPath("/deploys", d.name)}><AppIcon title={titled(nameOf(d))} mark={logoOf(d)} size={40} /><span><b>{titled(nameOf(d))}</b><small>{failure(d, phases(d).find((p) => p.state === "failed"))}</small></span><time datetime={d.createdAt}>{ago(d.createdAt)}</time></a>
          {/each}
          {#if broke.length > 4 && !more}<button type="button" class="lk" onclick={() => (more = true)}>{broke.length - 4} more ›</button>{/if}
        </div>
      </Section>
    {/if}
    {#if there.length}
      <Section icon="check" title="Arrived" statement={plural(there.length, "app runs", "apps run")} wide={!broke.length}>
        <div class="ok">
          {#each there.slice(0, 12) as d (d.name)}
            <a href={itemPath("/deploys", d.name)}><AppIcon title={titled(nameOf(d))} mark={logoOf(d)} size={52} /><b>{titled(nameOf(d))}</b><small>{ago(d.history.at(-1)?.at ?? d.createdAt)}</small></a>
          {/each}
        </div>
      </Section>
    {/if}
    {#if all.length}<AskBand title="Something stuck?" sub="" placeholder="Which install?" about="Installs" suggest={["Why does an install take so long?", "What did not work this week?"]} />
    {:else}<AskBand title="Not sure what you need?" sub="" placeholder="What does your company do?" about="Installs" suggest={["We need shared files and calendars", "Can you run an app we built?"]} />{/if}
    {#if all[0]}<Last text="{titled(nameOf(all[0]))}: {lower(WORDS[all[0].stage] ?? all[0].stage)}, {ago(all[0].createdAt)}" label="your apps" />{/if}
  </div>
{/if}

<style>
  .top {
    margin-top: var(--s5);
  }
  .first {
    margin-top: var(--s8);
  }
  .pic {
    position: relative;
  }
  .line {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .line > li {
    position: relative;
    display: grid;
    grid-template-rows: 1fr auto auto;
    justify-items: center;
    gap: 8px;
    min-width: 0;
  }
  ul {
    display: grid;
    align-content: end;
    gap: 18px;
    margin: 0 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  a {
    color: inherit;
    text-decoration: none;
    outline: 0;
  }
  .line a {
    display: grid;
    justify-items: center;
    gap: 8px;
    min-width: 0;
    text-align: center;
    transition: translate var(--d1) var(--ease);
  }
  .line a:hover {
    translate: 0 -3px;
  }
  a:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: 4px;
    border-radius: var(--r-sm);
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .line a b {
    display: block;
  }
  small.need {
    color: var(--bad);
    font-weight: 600;
  }
  .go small {
    font-weight: 600;
    background: var(--grad-ink);
    background-clip: text;
    color: transparent;
  }
  .st {
    display: grid;
    place-items: center;
    width: 42px;
    height: 42px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--mute);
  }
  .st.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .st.live {
    border: 2.5px solid transparent;
    color: var(--ink);
    background:
      linear-gradient(var(--bg-page), var(--bg-page)) padding-box,
      conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  em {
    font-style: normal;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .calm {
    display: grid;
    justify-items: center;
    gap: var(--s3);
    padding: var(--s8) var(--s5);
  }
  .calm b {
    font-size: var(--t-title);
  }
  .calm .b {
    height: 40px;
    padding: 0 20px;
  }
  .bad {
    display: grid;
    gap: 4px;
  }
  .bad a {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    margin: 0 -10px;
    padding: 8px 10px;
    border-radius: var(--r-md);
  }
  .bad a:hover {
    background: var(--tint2);
  }
  .bad time {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .bad .lk {
    justify-self: start;
    border: 0;
    background: none;
    padding: 4px 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .ok {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.75rem, 1fr));
    gap: var(--s4) var(--s2);
  }
  .ok a {
    display: grid;
    justify-items: center;
    gap: 4px;
    text-align: center;
  }
  .ok b {
    margin-top: 4px;
  }
  @media (prefers-reduced-motion: no-preference) {
    .st.live {
      animation: ang 2.6s linear infinite;
    }
  }
  /* Narrow: the line runs down the side, the apps stand beside it. */
  @container sec (max-width: 620px) {
    .line {
      grid-template-columns: minmax(0, 1fr);
    }
    .line > li {
      grid-template-rows: auto;
      grid-template-columns: 42px minmax(0, 1fr);
      justify-items: start;
      gap: 0 14px;
      padding-bottom: var(--s5);
    }
    .line > .end {
      padding-bottom: 0;
    }
    .line > li > .st {
      grid-area: 1 / 1;
    }
    .line > li > em {
      grid-area: 1 / 2;
      align-self: center;
      font-size: var(--t-sm);
    }
    .line > li > ul {
      grid-area: 2 / 2;
      width: 100%;
      margin: 0;
      gap: 12px;
    }
    .line > li > ul:empty {
      display: none;
    }
    .line a {
      grid-template-columns: 52px minmax(0, 1fr);
      justify-items: start;
      align-items: center;
      gap: 12px;
      text-align: left;
    }
  }
</style>
