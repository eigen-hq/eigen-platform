<script lang="ts">
  // Whether the internet reaches the cell: a door per service, or the way
  // nobody looked at yet.
  import type { components } from "../../../lib/api/schema";
  import type { Doing } from "../../../lib/doing.svelte";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import { provider } from "../../../shell/provider.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Thread from "../../../ds/viz/Thread.svelte";
  import { cap } from "../../ai/words";

  let { ports, doing, oncheck }: { ports?: components["schemas"]["OutsidePorts"]; doing: Doing; oncheck: () => Promise<boolean> } = $props();
  const closed = $derived((ports?.ports ?? []).filter((p) => p.state !== "open"));
  const head = $derived(!ports ? "Not checked yet" : closed.length ? `The internet does not reach ${closed.length === 1 ? "one access point" : `${closed.length} access points`}` : "The internet reaches your cell");
  const check = async () => {
    if (await oncheck()) say(head);
  };
</script>

<Section icon="net" title="From outside" statement={head} need={closed.length > 0}>
  {#snippet link()}{#if ports}<span class="cap2">{ago(ports.checked)}</span>{/if}{/snippet}
  {#if ports?.ports?.length}
    <ul class="prt">
      {#each ports.ports as p, i}<li class:bad={p.state !== "open"} style:--j={i}><i aria-hidden="true">{#if p.state === "open"}<Icon name="check" size={14} />{:else}!{/if}</i><b>{cap(p.for)}</b><small>{p.state === "open" ? "gets through" : "closed"}</small></li>{/each}
    </ul>
  {:else if !ports}
    {@const state = doing.busy === "ports" ? "works" : "rest"}
    <div class="unk" aria-hidden="true"><span><Icon name="globe" /></span><Thread {state} dashed /><b>?</b><Thread {state} dashed /><span><Icon name="home" /></span></div>
  {/if}
  {#if doing.tried.ports}<div class="tfail"><Failure error={doing.tried.ports.error} onretry={doing.tried.ports.again} /></div>{/if}
  <div class="pline0 end">
    <button class="b" disabled={doing.busy === "ports"} onclick={check}>{doing.busy === "ports" ? "Checking …" : "Check now"}</button>
    {#if closed.length}<button class="b p" onclick={() => provider.open("ports")}>Show me how to open {closed.length === 1 ? "it" : "them"}</button>{/if}
    {#if closed.length && ask.can}<button class="lk" onclick={() => ask.open(`From outside, the internet does not reach ${closed.map((p) => `port ${p.port} (${p.for})`).join(", ")}: `, "Addresses")}>Fix with me</button>{/if}
  </div>
  {#if ports}<Tech cells={[["Checked from", `${ports.from}, at ${ports.address}`], ...(ports.ports ?? []).map((p): [string, string] => [`Port ${p.port}, ${p.for}`, p.state === "open" ? "reached" : p.says])]} />{/if}
</Section>

<style>
  .tfail {
    margin: 8px 0;
  }
  .end {
    justify-content: space-between;
  }
  .end .lk {
    font-size: var(--t-sm);
  }
  .prt {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6rem, 1fr));
    gap: var(--s4) 8px;
    margin: var(--s5) 0 var(--s4);
    padding: 0;
    list-style: none;
  }
  .prt li {
    display: grid;
    justify-items: center;
    gap: 2px;
    text-align: center;
    font-size: var(--t-cap);
  }
  .prt i {
    width: 32px;
    height: 32px;
    margin-bottom: 6px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--tint2);
    color: var(--ink);
    font-style: normal;
    font-weight: 700;
    animation: pop 0.4s calc(0.15s + var(--j) * 60ms) var(--ease) both;
  }
  .prt .bad i {
    background: var(--warn);
    color: #000;
  }
  .prt b {
    font-weight: 600;
  }
  .prt small {
    color: var(--mute);
  }
  .unk {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: var(--s5) 0 var(--s4);
  }
  .unk span {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .unk b {
    color: var(--mute);
  }
  @media (prefers-reduced-motion: reduce) {
    .prt i {
      animation: none;
    }
  }
</style>
