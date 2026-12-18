<script lang="ts">
  // One place outside the cell (E-512, E-577): what goes there, how much,
  // since when; whether it is expected; and closing it. The cell opens or
  // closes the internet per app, so closing one place says what else goes.
  import { api, must } from "../../lib/api/client";
  import { hostLogo, lookupWords, type BApp, type Boundary } from "../../lib/boundary";
  import { Doing } from "../../lib/doing.svelte";
  import type { Place } from "../../lib/inout";
  import { mark, type Mark } from "../../lib/logos";
  import { failureAsk } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { decided, waits } from "../backups/shared";
  import "../../ds/page/sheet.css";

  let { p, b, admin, appMark, part, onchanged, onapp, onclose }: { p: Place; b: Boundary; admin: boolean; appMark: (name: string) => Mark | undefined; /** What a part of the platform is called. */ part: (name: string) => string; onchanged: () => unknown; onapp: (name: string) => void; onclose: () => void } = $props();

  const doing = new Doing(() => onchanged());
  let closing = $state("");
  const most = $derived(Math.max(1, ...p.days));
  const weekday = (i: number) => new Date(Date.parse(b.lookups.from) + i * 864e5).toLocaleDateString("en", { weekday: "short" });
  const logo = $derived(mark(hostLogo(p.host)));
  const total = $derived(p.lookups + p.refused);

  const expect = (a: BApp, on: boolean) =>
    doing.act(a.name, async () => {
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { params: { path: { name: a.name } }, body: { hosts: on ? [...a.expected, p.host] : a.expected.filter((x) => x !== p.host) } }));
      return on ? `Good to know. I will not ask about it for ${a.title} again.` : `I watch it for ${a.title} again.`;
    });
  const internet = (a: BApp, on: boolean) =>
    doing.act(a.name, async () => {
      const c = await decided(must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { needs: { internet: on } }, reason: on ? `${a.title} may reach the internet again` : `${a.title} cut off from the internet on In and out` } })));
      closing = "";
      return waits(c) ? "Asked for. It runs once someone says yes under Changes." : on ? `${a.title} reaches the internet again.` : `Closed. ${a.title} reaches nothing on the internet now.`;
    });
  const words = (a: BApp, close: string) => failureAsk([`This is about a place on the internet that ${a.title} (app ${a.name}) looked up. Its name:`], p.host, close);
</script>

<Sheet title="A place outside" icon="globe" mid {onclose}>
  <div class="top">
    <span class="o">{#if logo}<AppIcon title={p.host} mark={logo} size={40} />{:else}<Icon name="globe" size={26} />{/if}</span>
    <div><p class="host">{p.host}</p><p class="q">{p.fresh ? `New: first looked up ${ago(p.first)}` : `Known since ${day(p.first)}`}, last {ago(p.last)}</p></div>
  </div>
  <div class="wk" role="img" aria-label="{total.toLocaleString('en')} lookups in 7 days">
    {#each p.days as d, i (i)}<span title="{weekday(i)}: {d}"><i class:none={!d} style:--h="{d ? Math.max(8, (d / most) * 100) : 3}%" style:--j={i}></i><small>{weekday(i)}</small></span>{/each}
  </div>
  <p class="sh-p">{total.toLocaleString("en")} {total === 1 ? "lookup" : "lookups"} in 7 days{p.refused ? `, ${p.refused.toLocaleString("en")} of them refused` : ""}. I see the name an app asks for, never what it sends there.</p>

  <h3 class="sh-h">Who goes there</h3>
  <div class="pcard">
    {#each p.by as { app: a, h } (a.name)}
      {@const said = doing.said[a.name]}
      <Row title={a.title} note="{lookupWords(h)}, first {ago(h.first)}">
        {#snippet lead()}<AppIcon title={a.title} mark={appMark(a.name)} size={32} />{/snippet}
        {#snippet trail()}{#if h.expected}<Ok text="expected" />{:else if h.refused && !h.lookups}<span class="zs off"><i></i>refused</span>{:else if h.new}<span class="zs warn"><i></i>new</span>{/if}{/snippet}
      </Row>
      {#if closing === a.name}
        {@const other = a.hosts.filter((x) => x.host !== p.host)}
        <div class="cfm">
          <span>I can only close the whole internet for {a.title}, not this one place. {other.length ? `It then also loses ${other.slice(0, 3).map((x) => x.host).join(", ")}${other.length > 3 ? ` and ${other.length - 3} more` : ""}.` : "It looked up no other place this week."} What needs the internet in it stops working.</span>
          <button class="b p" disabled={doing.busy === a.name} onclick={() => internet(a, false)}>Close it for {a.title}</button>
          {#if ask.can}<button class="b" onclick={() => (onclose(), ask.open(words(a, "Can we close only this place for the app, for example in its own settings, and keep the rest working?"), `${a.title}, In and out`, true))}>Ask for another way</button>{/if}
          <button class="b" onclick={() => (closing = "")}>Keep it</button>
        </div>
      {:else if said}
        <p class="did" role="status"><Icon name="check" size={14} /><span>{said}</span>{#if said.startsWith("Closed")}<button class="lk" disabled={doing.busy === a.name} onclick={() => internet(a, true)}>Undo</button>{/if}</p>
      {:else if admin}
        <div class="do">
          <button class="b" class:p={h.new} disabled={doing.busy === a.name} onclick={() => expect(a, !h.expected)}>{h.expected ? "Not expected" : "It's expected"}</button>
          {#if a.internet && !a.owner && !a.copyOf}<button class="b" onclick={() => (closing = a.name)}>Close it</button>{/if}
          {#if ask.can}<button class="b" onclick={() => (onclose(), ask.open(words(a, "Why does the app reach this place, is that expected for it, and what should we do?"), `${a.title}, In and out`, true))}>Ask why</button>{/if}
          <button class="lk" onclick={() => onapp(a.name)}>All of {a.title} ›</button>
        </div>
      {/if}
      {#if doing.tried[a.name]}<Failure error={doing.tried[a.name]?.error} onretry={doing.tried[a.name]?.again} />{/if}
    {/each}
    {#each p.parts as x (x.part)}<Row icon="home" title={part(x.part)} note="{lookupWords(x.h)}. A part of the platform itself." />{/each}
  </div>
  <Tech cells={[["Name", p.host], ["First", p.first], ["Last", p.last], ["Apps", plural(p.by.length, "app")]]} />
</Sheet>

<style>
  .top {
    display: flex;
    align-items: center;
    gap: var(--s4);
  }
  .o {
    flex: none;
    width: 64px;
    height: 64px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .host {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .q {
    margin: 2px 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .wk {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 8px;
    margin: var(--s5) 0 var(--s3);
  }
  .wk span {
    display: grid;
    grid-template-rows: 72px auto;
    align-items: end;
    gap: 6px;
    text-align: center;
  }
  .wk i {
    height: var(--h);
    border-radius: 4px;
    background: var(--viz);
    transform-origin: bottom;
  }
  .wk .none {
    background: var(--hl3);
  }
  .wk small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding: 0 0 12px 44px;
  }
  .do .lk {
    margin-left: 6px;
    font-size: var(--t-cap);
  }
  .cfm {
    margin-bottom: 12px;
  }
  .did {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0;
    padding: 0 0 12px 44px;
    font-size: var(--t-sm);
  }
  @media (prefers-reduced-motion: no-preference) {
    .wk i {
      animation: growy 0.5s calc(var(--j) * 50ms) var(--ease) both;
    }
  }
</style>
