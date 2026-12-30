<script lang="ts">
  // Every install at once (E-410, E-1827): the apps on their way as boxes,
  // each filled as far as it has come, and beside them what waits for a
  // person, each with the button that takes it on. Under it what arrived
  // lately and what did not work.
  import { api, must } from "../../lib/api/client";
  import { ended, failure, focus, made, outside, phases, startable, type Deploy } from "../../lib/deploy";
  import { imageKey, logoKeys, mark } from "../../lib/logos";
  import { upToDate } from "../../lib/visit.svelte";
  import { itemPath } from "../../lib/route";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { lower } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Lines from "../../ds/viz/Lines.svelte";
  import { groundOf } from "../../ds/viz/tile";
  import { seen } from "../../ds/viz/view";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { PLATE, yard } from "./crateplan";
  import { called, WORDS } from "./words";
  import Fence from "../../ds/page/Fence.svelte";

  let { onnavigate }: { onnavigate: (href: string) => void } = $props();
  let all = $state<Deploy[] | null>(null);
  /** The apps there are, by their uid: one removed since is not here any more, also when a new one took its name. */
  let here = $state.raw(new Set<string>());
  let failed = $state<unknown>(null);
  async function load(from = api) {
    try {
      const [deploys, apps] = await Promise.all([from.GET("/v0/deploys"), from.GET("/v0/apps")]);
      here = new Set(must(apps).map((a) => a.uid));
      all = must(deploys);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const moving = $derived((all ?? []).filter((d) => !ended(d)));
  const quick = $derived(!all || moving.length > 0);
  upToDate(load, { every: () => (quick ? 4000 : 20_000) });

  const nameOf = (d: Deploy) => d.start?.name ?? d.proposedName ?? d.name;
  const logoOf = (d: Deploy) => mark([...logoKeys({ name: nameOf(d) }), d.input.kind === "image" && d.input.url ? imageKey(d.input.url) : "", d.input.catalog ?? ""].filter(Boolean));
  const waits = (d: Deploy) => !ended(d) && (!!d.malware?.open || startable(d) || d.stage === "WaitingForYou" || d.stage === "WaitingForApproval");
  const says = (d: Deploy) => (d.malware?.open ? "Stopped" : startable(d) ? "Needs a name" : d.waitsFor === "no-room" ? "Waits for memory" : d.waitsFor === "no-ai" ? "Waits for an AI" : d.asks?.length ? "Asks to reach out" : d.stage === "WaitingForApproval" ? "Install?" : d.stage === "WaitingForYou" ? (d.credentials.some((c) => !c.set && !c.optional) ? "Needs a value" : "Asks you") : (WORDS[d.stage] ?? d.stage));

  /** The button that takes one on: what it asks for, as a verb. */
  const does = (d: Deploy) => (d.malware?.open ? "See what was found" : startable(d) ? "Name it" : d.asks?.length ? "Answer" : d.stage === "WaitingForApproval" ? "Look and install" : d.credentials.some((c) => !c.set && !c.optional) ? "Enter it" : "Answer");

  /** How far it has come: the step it is at, of how many until it runs. */
  const step = (d: Deploy) => {
    const all = phases(d).filter((p) => p.key !== "run"), at = Math.max(0, all.findIndex((p) => p.key === focus(phases(d)).key));
    return { n: at + 1, of: all.length, full: (at + 0.5) / all.length };
  };
  const going = $derived(moving.filter((d) => !waits(d)).toSorted((a, b) => step(b).full - step(a).full || a.createdAt.localeCompare(b.createdAt)));
  let wide = $state(0), hot = $state("");
  const place = $derived(wide && going.length ? yard(going.map((d) => ({ key: d.name, full: step(d).full })), wide - 34) : undefined);
  const high = $derived(place ? Math.ceil(seen(place.a, place.b, PLATE + place.crates[0]!.h * 0.8).h) + 44 : 0);
  const need = $derived(moving.filter(waits).toSorted((a, b) => Number(!!b.malware?.open) - Number(!!a.malware?.open) || b.createdAt.localeCompare(a.createdAt)));
  const broke = $derived((all ?? []).filter((d, i) => d.stage === "Failed" && !(all ?? []).slice(0, i).some((x) => nameOf(x) === nameOf(d))));
  const there = $derived((all ?? []).filter((d, i) => d.stage === "Ready" && here.has(d.appUID ?? "") && (all ?? []).findIndex((x) => x.stage === "Ready" && x.appUID === d.appUID) === i));
  let more = $state(false);

  const DAY = 864e5;
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    const out = broke.find(outside);
    const old = need.filter((d) => Date.now() - Date.parse(d.history.at(-1)?.at ?? d.createdAt) > 3 * DAY).at(-1);
    return [
      out && {
        key: `company/${out.name}`,
        say: `Run ${called(out)} for the company?`,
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
        say: `Let ${called(old)} go?`,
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
</script>

{#if failed && !all}
  <Head title="Installs" />
  <div class="dwrap dtop"><Failure error={failed} doing="loading the installs" onretry={() => load()} /></div>
{:else if !all}
  <Waiting title="Looking at the installs" />
{:else}
  <Head title={head} />
  <Front>
    {#snippet side()}{#if all}
      {#if need.length}
        <Need fits={5}>
          {#each need as d (d.name)}
            <Row title={called(d)} note={says(d)}>{#snippet lead()}<AppIcon title={called(d)} mark={logoOf(d)} size={32} />{/snippet}{#snippet trail()}<a class="b s" href={itemPath("/deploys", d.name)}>{does(d)}</a>{/snippet}</Row>
          {/each}
        </Need>
      {/if}
      <Offers {offers} about="Installs" />
    {/if}{/snippet}
    {#snippet asks()}{#if all}
      {#if all.length}<AskBand title="Something stuck?" placeholder="Which install?" about="Installs" deeds={[{ icon: "plus", label: "New app", href: "/catalog" }]} suggest={["Why does an install take so long?", "What did not work this week?"]} />
      {:else}<AskBand title="Not sure what you need?" placeholder="What does your company do?" about="Installs" suggest={["We need shared files and calendars", "Can you run an app we built?"]} />{/if}
    {/if}{/snippet}
    {#if going.length}
      <Section icon="cloud" title="On the way" statement={plural(going.length, "app")} wide main>
        <div class="pic" bind:clientWidth={wide}>
          {#if place}<Diorama label={going.map((d) => `${called(d)}: ${says(d)}, step ${step(d).n} of ${step(d).of}`).join("; ")} {high} data={{ yard: place, tints: going.map((d) => groundOf(called(d), logoOf(d))) }} kind="apps" tops={going.map((d) => ({ key: d.name, size: Math.round(place.crates[0]!.r * 2), mark: logoOf(d), title: called(d) }))} bind:hot onpick={(k) => onnavigate(itemPath("/deploys", k))} />{/if}
          <Lines items={going.map((d) => ({ key: d.name, title: called(d), mark: logoOf(d), note: `step ${step(d).n} of ${step(d).of}`, value: says(d) }))} bind:hot onpick={(k) => onnavigate(itemPath("/deploys", k))} />
        </div>
      </Section>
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
        why="I only come to you when something is yours to decide."
      ><a class="b p" href="/catalog">Find an app</a></First>
    {:else if !need.length && !there.length}
      <section class="dsec wide calm"><Fence><Mascot mood="happy" size={64} ring /><b>Shall I set something up?</b><a class="b p" href="/catalog">New app</a></Fence></section>
    {/if}
    {#if there.length}
      <Section icon="check" title="Arrived" statement={plural(there.length, "app")} wide>
        <div class="ok">
          {#each there.slice(0, 12) as d (d.name)}
            <a href={itemPath("/deploys", d.name)}><AppIcon title={called(d)} mark={logoOf(d)} size={52} /><b>{called(d)}</b><small>{ago(d.history.at(-1)?.at ?? d.createdAt)}</small></a>
          {/each}
        </div>
      </Section>
    {/if}
  </Front>
  <div class="dgrid" class:first={!all.length}>
    {#if broke.length}
      <Section icon="warn" title="Did not work" statement={plural(broke.length, "install")} wide>
        <div class="bad">
          {#each broke.slice(0, more ? undefined : 4) as d (d.name)}
            <a href={itemPath("/deploys", d.name)}><AppIcon title={called(d)} mark={logoOf(d)} size={40} /><span><b>{called(d)}</b><small>{failure(d, phases(d).find((p) => p.state === "failed"))}</small></span><time datetime={d.createdAt}>{ago(d.createdAt)}</time></a>
          {/each}
          {#if broke.length > 4 && !more}<button type="button" class="lk" onclick={() => (more = true)}>{broke.length - 4} more ›</button>{/if}
        </div>
      </Section>
    {/if}
    {#if all[0]}<Last text="{called(all[0])}: {lower(WORDS[all[0].stage] ?? all[0].stage)}, {ago(all[0].createdAt)}" label="your apps" />{/if}
  </div>
{/if}

<style>
  .first {
    margin-top: var(--s8);
  }
  .pic {
    margin-top: var(--s2);
  }
  a {
    color: inherit;
    text-decoration: none;
    outline: 0;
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
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr));
    gap: 4px var(--s6);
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
</style>
