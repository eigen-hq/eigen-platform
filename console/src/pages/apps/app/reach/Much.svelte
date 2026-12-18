<script lang="ts">
  // How much (E-541): what one visitor may ask of an app and what the app
  // itself sends out. Both are changes of the app, proposed as a whole.
  import { untrack } from "svelte";
  import { api, must } from "../../../../lib/api/client";
  import type { components } from "../../../../lib/api/schema";
  import { obj, open as isOpen } from "../../../../lib/change";
  import Failure from "../../../../lib/ui/Failure.svelte";
  import Icon from "../../../../ds/Icon.svelte";
  import Row from "../../../../ds/page/Row.svelte";
  import type { AppPage } from "../page.svelte";
  import { limitWords } from "./rules";

  type Limit = components["schemas"]["RouteLimit"];
  let { s }: { s: AppPage } = $props();
  const set = $derived((obj(s.spec.access).limits as Limit[] | undefined) ?? []);
  const own = $derived(Number(s.needs.bandwidth ?? 0));
  let limits = $state<Limit[]>(untrack(() => $state.snapshot(set) as Limit[]));
  let fresh = $state<{ path: string; perMinute: number; perDay: number; upload: number } | null>(null);
  let cell = $state(0);
  let failed = $state<unknown>(null);
  const at = $derived({ params: { path: { name: s.name } } });
  const asked = $derived(s.changes.find((c) => isOpen(c) && ("limits" in obj(obj(c.patch).access) || "bandwidth" in obj(obj(c.patch).needs))));
  const same = $derived(JSON.stringify(limits) === JSON.stringify(set));
  const bad = $derived(!fresh ? "" : !/^\/[A-Za-z0-9._~%/-]*$/.test(fresh.path) ? "A part of the app starts with a slash, such as /api." : limits.some((l) => l.path === fresh!.path) ? "That part has a limit already." : !fresh.perMinute && !fresh.perDay && !fresh.upload ? "Say how much." : "");

  async function read() {
    failed = null;
    try {
      cell = Number(obj(must(await api.GET("/v0/protection")).settings).bandwidth ?? 0);
    } catch (e) {
      failed = e;
    }
  }
  read();
  function add() {
    if (!fresh || bad) return;
    limits = [...limits, { path: fresh.path, ...(fresh.perMinute && { perMinute: fresh.perMinute }), ...(fresh.perDay && { perDay: fresh.perDay }), ...(fresh.upload && { maxBody: `${fresh.upload}Mi` }) }];
    fresh = null;
  }
  async function send(what: () => Promise<components["schemas"]["ChangeRequest"]>) {
    failed = null;
    try {
      await s.orThrow(async () => s.outcome(await what()));
      s.close();
    } catch (e) {
      failed = e;
    }
  }
  const save = () => send(async () => must(await api.PUT("/v0/apps/{name}/limits", { ...at, body: { limits, reason: limits.length ? `what one visitor may do on ${s.title}, from the console` : `no limits for visitors of ${s.title}, from the console` } })));
  const speed = (mbit: number) => send(async () => must(await api.PUT("/v0/apps/{name}/bandwidth", { ...at, body: { mbit, reason: mbit ? `${s.title} sends at most ${mbit} Mbit/s, from the console` : `${s.title} sends as much as the cell lets every app, from the console` } })));
  // The steps a person thinks in, and what is set now among them.
  const speeds = $derived([...new Set([10, 50, 100, 500, own].filter((n) => n && n !== cell))].sort((x, y) => x - y));
  const feels: Record<number, string> = { 10: "enough for text and mail", 50: "a video call or two", 100: "large downloads for a few", 500: "large downloads for many" };
</script>

{#if failed}<Failure error={failed} doing="changing how much {s.title} takes and sends" />{/if}
{#if asked}<p class="ax-says">A change of this waits already; until it is decided, what you see here holds.</p>{/if}
{#if s.app?.url}
  <h3 class="ax-h">What one visitor may do</h3>
  <div class="ax-card">
    {#each limits as l (l.path)}
      <Row icon="sliders" title={limitWords(l)} note="{l.path === '/' ? 'In the whole app' : `Under ${l.path}`}{l.why ? `: ${l.why}` : ''}">{#snippet trail()}{#if s.admin}<button class="lk" onclick={() => (limits = limits.filter((x) => x !== l))}>Take away</button>{/if}{/snippet}</Row>
    {:else}<Row icon="sliders" title="As much as they like" note="A limit helps where one visitor alone can make it slow or costly, such as an upload or an AI answer" />{/each}
  </div>
  {#if s.admin}
    {#if fresh}
      <form class="ax-card ax-form new" onsubmit={(e) => (e.preventDefault(), add())}>
        <label class="ax-fl">For which part<input bind:value={fresh.path} spellcheck="false" autocapitalize="off" placeholder="/" /><small>/ is the whole app, /api everything that starts with it.</small></label>
        <div class="nums">
          <label class="ax-fl"><input type="number" min="0" max="100000" bind:value={fresh.perMinute} />requests a minute</label>
          <label class="ax-fl"><input type="number" min="0" max="10000000" bind:value={fresh.perDay} />requests a day</label>
          <label class="ax-fl"><input type="number" min="0" max="100000" bind:value={fresh.upload} />MB in one upload</label>
        </div>
        <div class="ax-acts"><button class="b p" disabled={!!bad}>Add it</button><button type="button" class="b" onclick={() => (fresh = null)}>Cancel</button>{#if bad}<small>{bad}</small>{/if}</div>
      </form>
    {/if}
    <div class="ax-acts gap">
      {#if !fresh}<button class="b" onclick={() => (fresh = { path: "/", perMinute: 120, perDay: 0, upload: 0 })}>Add a limit</button>{/if}
      {#if !same}<button class="b p" disabled={s.asking || !!fresh} onclick={save}>Propose</button><button class="b" onclick={() => (limits = $state.snapshot(set) as Limit[])}>Never mind</button>{/if}
    </div>
  {/if}
{/if}
<h3 class="ax-h">How fast it sends</h3>
<div class="sp" role="group" aria-label="How fast it sends">
  <button type="button" class:on={!own} aria-pressed={!own} disabled={!s.admin || s.asking || !own} onclick={() => speed(0)}><span class="ar" aria-hidden="true"><Icon name="arrow" size={16} /></span><b>As every app</b><small>{cell ? `${cell} Mbit/s, the cell's own` : "The cell's own"}</small></button>
  {#each speeds as n (n)}<button type="button" class:on={own === n} aria-pressed={own === n} disabled={!s.admin || s.asking || own === n} onclick={() => speed(n)}><span class="ar" aria-hidden="true">{#each { length: n >= 500 ? 3 : n >= 100 ? 2 : 1 } as _, i (i)}<Icon name="arrow" size={16} />{/each}</span><b>{n} Mbit/s</b><small>{feels[n] ?? "its own"}</small></button>{/each}
</div>
<p class="ax-note">What it sends to the internet, all visitors together. The line of the machine is shared, so one app cannot take it all.{s.admin ? " A pick is a change: it applies once someone approves it." : ""}</p>

<style>
  .new {
    margin-top: 8px;
    padding: 12px 16px;
  }
  .nums {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 12px;
  }
  .gap {
    margin-top: var(--s3);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .sp {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(124px, 1fr));
    gap: 8px;
  }
  .sp button {
    display: grid;
    gap: 2px;
    align-content: start;
    padding: 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    opacity: 1;
    transition: box-shadow var(--d1) var(--ease);
  }
  .sp button:not(:disabled):hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .sp .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .sp b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .ar {
    display: flex;
    height: 20px;
    color: var(--mute);
  }
  .on .ar {
    color: var(--ink);
  }
  .ar :global(svg + svg) {
    margin-left: -8px;
  }
</style>
