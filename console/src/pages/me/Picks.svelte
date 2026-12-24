<script lang="ts">
  // The assistants people use, as apps on a phone: the chat apps at once,
  // editors and terminals with one tap; a tick on the ones signed in, a
  // lock on the ones that cannot connect yet, which name one that can.
  import { clientById, clients, kinds, unsupported } from "../../lib/clients";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { pick, on, onpick }: { pick: string; /** The ones signed in. */ on: Set<string | undefined>; onpick: (id: string) => void } = $props();
  // svelte-ignore state_referenced_locally
  let all = $state(!!pick && clientById(pick)?.kind !== "chat");
</script>

<div class="kinds">
  {#each kinds.filter((x) => all || x.id === "chat") as k (k.id)}
    <div class="kind">
      <span class="cap2">{k.name}</span>
      <div class="picks">
        {#each clients.filter((c) => c.kind === k.id) as c (c.id)}
          <button type="button" class:on={pick === c.id} aria-pressed={pick === c.id} onclick={() => onpick(c.id)}>
            <span class="ic"><AppIcon title={c.name} mark={mark([c.logo])} size={44} />{#if on.has(c.id)}<i class="tick"><Icon name="check" size={10} /></i>{/if}</span>
            <span class="nm">{c.name}{#if c.was}<small>was {c.was}</small>{/if}</span>
          </button>
        {/each}
      </div>
    </div>
  {/each}
  <div class="kind">
    <span class="cap2">Cannot connect yet</span>
    <div class="picks">
      {#each unsupported as u (u.id)}
        <button type="button" class="no" class:on={pick === u.id} aria-pressed={pick === u.id} onclick={() => (onpick(u.id), (all = true))}>
          <span class="ic"><AppIcon title={u.name} mark={mark([u.logo])} size={44} /><i class="lock"><Icon name="lock" size={10} /></i></span>
          <span class="nm">{u.name}</span>
        </button>
      {/each}
    </div>
  </div>
  {#if !all}<button type="button" class="lk" onclick={() => (all = true)}>Editors and terminals ›</button>{/if}
</div>

<style>
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3) var(--s4);
    margin-left: -6px;
  }
  .kind {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .cap2 {
    padding-left: 6px;
    font-size: var(--t-cap);
  }
  .lk {
    align-self: end;
    padding: 6px;
    font-size: var(--t-sm);
  }
  .picks {
    display: flex;
    flex-wrap: wrap;
    gap: 0;
  }
  .picks button {
    width: 78px;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    padding: 10px 4px 8px;
    border-radius: var(--r-md);
    background: none;
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    text-align: center;
    transition: background var(--d1) var(--ease), box-shadow var(--d1) var(--ease);
  }
  .picks button:hover {
    background: var(--tint-ink);
  }
  .picks button.on {
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .nm {
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .ic {
    position: relative;
  }
  .ic i {
    position: absolute;
    right: -4px;
    bottom: -4px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .tick {
    background: var(--ink);
    color: var(--bg-page);
  }
  .lock {
    background: var(--bg-page);
    color: var(--mute);
  }
  .no .ic :global(.tile) {
    opacity: 0.45;
  }
  .no .nm {
    color: var(--mute);
  }
  @container sec (max-width: 400px) {
    .picks button {
      width: 64px;
      padding-inline: 0;
    }
  }
</style>
