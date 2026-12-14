<script lang="ts">
  // Where the machines stand (E-552, E-350): a zone per site, its machines
  // inside, a lock on the ones trusted with sensitive data, and the apps
  // kept there. "Keep this app's data in Germany" reads here.
  import type { Snippet } from "svelte";
  import Icon from "../Icon.svelte";

  type Machine = { name: string; title: string; note: string; trusted: boolean; bad: boolean };
  let { sites, onopen, apps }: { sites: { site: string; machines: Machine[]; kept: string[] }[]; onopen: (name: string) => void; apps?: Snippet<[string[]]> } = $props();
</script>

<div class="zn" role="group" aria-label="Machines by site">
  {#each sites as z (z.site)}
    <div class="zn-z" class:none={!z.site}>
      <div class="zn-l"><Icon name={z.site ? "map" : "server"} size={15} /><b>{z.site || "No site named"}</b><span>{z.kept.length ? `keeps ${z.kept.length === 1 ? "one app" : `${z.kept.length} apps`} here` : z.site ? "no app is kept here alone" : "any app may run here"}</span>{#if z.kept.length}{@render apps?.(z.kept)}{/if}</div>
      <div class="zn-p">
        {#each z.machines as m (m.name)}
          <button type="button" class="zn-a" class:bad={m.bad} onclick={() => onopen(m.name)} aria-label="{m.title}: open">
            <span class="mt neu"><Icon name="server" /></span>
            <span class="nm"><b>{m.title}</b><small>{m.note}</small></span>
            {#if m.trusted}<span class="tr" title="Trusted with sensitive data"><Icon name="lock" size={13} />trusted</span>{/if}
          </button>
        {/each}
      </div>
    </div>
  {/each}
</div>

<style>
  .zn {
    display: grid;
    gap: var(--s3);
  }
  .zn-z {
    display: grid;
    gap: var(--s3);
    padding: var(--s4);
    border-radius: calc(var(--r-lg) - 4px);
    background: var(--bg-page);
    min-width: 0;
  }
  .zn-z.none {
    background: transparent;
    border: 1.5px dashed var(--hl3);
  }
  .zn-l {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 8px;
    font-size: var(--t-sm);
  }
  .zn-l b {
    font-weight: 600;
  }
  .zn-l span {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .zn-p {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  .zn-a {
    display: flex;
    align-items: center;
    gap: 12px;
    flex: 1 1 230px;
    max-width: 360px;
    min-width: 0;
    padding: 12px 16px 12px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    outline: 0;
    transition: box-shadow var(--d1) var(--ease);
  }
  .none .zn-a {
    background: var(--bg-page);
  }
  .zn-a:hover,
  .zn-a:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .zn-a.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .mt.neu {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    flex: none;
  }
  .nm {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 1px;
  }
  .nm b {
    font-size: var(--t-body);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tr {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  @media (max-width: 720px) {
    .zn-z {
      padding: var(--s3);
    }
    .zn-a {
      flex-basis: 100%;
      max-width: none;
    }
  }
</style>
