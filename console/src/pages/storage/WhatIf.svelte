<script lang="ts">
  // "What if one fails": let a machine go dark in the picture, and read what
  // becomes of its apps (E-552, E-1821).
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { machineName } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Folded from "../../ds/page/Folded.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { fates, ifFails, stands } from "./machines";

  type S = components["schemas"];
  let { nodes, apps, cap, failing = $bindable("") }: { nodes: S["Node"][]; apps: S["App"][]; cap?: S["Capacity"]; failing?: string } = $props();
  const app = (name: string) => apps.find((a) => a.name === name);
  const title = (name: string) => app(name)?.title || name;
  const logo = (name: string) => mark(app(name) ? logoKeys(app(name)!) : [name]);
  const lost = $derived(nodes.find((n) => n.name === failing));
  const gone = $derived(lost ? fates(lost, nodes, apps, cap) : []);
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && (failing = "")} />

{#if nodes.some((n) => n.ready)}
  <Folded icon="warn" title="What if one fails?" is={stands(nodes, apps, cap)}>
  <div aria-live="polite">
    <div class="wh">
      <span class="wt"><b>What if one fails?</b>{#if !lost}<span>{stands(nodes, apps, cap)}</span>{/if}</span>
      <span class="wb" role="group" aria-label="Let a machine fail, to see what happens">
        {#each nodes.filter((n) => n.ready && !n.gone) as n (n.name)}<button type="button" class="b" class:on={failing === n.name} aria-pressed={failing === n.name} onclick={() => (failing = failing === n.name ? "" : n.name)}>{#if cap && failing !== n.name}<Icon name={cap.spare?.machine === n.name ? "warn" : "check"} size={13} />{/if}{machineName(n.name)}</button>{/each}
      </span>
    </div>
    {#if lost}
      {#key lost.name}
        <div class="fates">
          {#each gone as g, i (g.key)}
            <div class="fate {g.key}" style:--i={i}>
              <span class="fi">{#each g.apps.slice(0, 7) as a, k (a)}<span style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={28} /></span>{/each}{#if g.apps.length > 7}<em>+{g.apps.length - 7}</em>{/if}</span>
              <b>{g.label}</b>
            </div>
          {/each}
          {#if !gone.length}<p class="none">{ifFails(lost, nodes, apps, cap)}</p>{/if}
        </div>
        <p class="end">{lost.role === "server" && nodes.length > 1 ? "Nothing new starts while it is away. " : ""}<a class="lk" href="/backups">Backups ›</a></p>
      {/key}
    {/if}
  </div>
  </Folded>
{/if}


<style>
  .wh {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s3) var(--s5);
  }
  .wt {
    flex: 1 1 320px;
    min-width: 0;
  }
  .wt b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .wt span {
    display: block;
    margin-top: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  .wb {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .wb .b {
    gap: 6px;
    background: var(--bg-page);
  }
  .wb .b.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .fates {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .fate {
    flex: 1 1 200px;
    display: grid;
    gap: 12px;
    align-content: space-between;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fate b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  .fate.none {
    box-shadow: inset 0 0 0 1px var(--bad);
  }
  .fate.stay {
    background: color-mix(in oklch, var(--bg-page) 45%, transparent);
  }
  .fate.stay b {
    color: var(--mute);
    font-weight: 500;
  }
  .fi {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .fi span {
    display: inline-flex;
  }
  .fi em {
    font: 600 var(--t-cap) var(--font);
    color: var(--mute);
  }
  .end,
  .none {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .none {
    margin: 0;
  }
  @media (prefers-reduced-motion: no-preference) {
    .fate {
      animation: popin 0.35s calc(var(--i) * 70ms) var(--ease) backwards;
    }
    .fi span {
      animation: pop 0.4s calc(0.12s + var(--i) * 70ms + var(--k) * 50ms) var(--ease) backwards;
    }
  }
</style>
