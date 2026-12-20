<script lang="ts">
  // "By itself, or ask me": who decides about each app's updates, as two
  // sides an app moves between with a tap, one at a time or all at once.
  import { crossfade } from "svelte/transition";
  import { flip } from "svelte/animate";
  import { Word } from "../../lib/layers";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moves } from "../../ds/alive";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Section from "../../ds/page/Section.svelte";

  type One = { app: string; title: string; mark?: Mark; auto: boolean };
  let { apps, admin, set }: { apps: One[]; admin: boolean; /** Sets these apps; answers how many still wait for someone's yes. */ set: (names: string[], auto: boolean) => Promise<number> } = $props();

  // Where a tap put an app until the cell says the same.
  let moved = $state<Record<string, boolean>>({});
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void }>();
  let done = $state<{ said: string; undo?: () => void }>();
  // Once the cell says the same, it holds: a later change elsewhere (Hold on an update) shows.
  $effect(() => {
    for (const a of apps) if (moved[a.app] === a.auto) delete moved[a.app];
  });
  const list = $derived(apps.map((a) => ({ ...a, auto: moved[a.app] ?? a.auto })));
  const own = $derived(list.filter((a) => a.auto));
  const ask = $derived(list.filter((a) => !a.auto));

  async function move(names: string[], auto: boolean, back = true) {
    busy = true;
    failed = done = undefined;
    for (const n of names) moved[n] = auto;
    try {
      const waits = await set(names, auto);
      // What waits for a yes stays where the cell has it.
      if (waits) for (const n of names) delete moved[n];
      const what = names.length === 1 ? (apps.find((a) => a.app === names[0])?.title ?? "The app") : plural(names.length, "app");
      done = {
        said: waits ? "Asked for. Someone says yes under Changes." : auto ? `${what} ${names.length === 1 ? "takes" : "take"} new versions by ${names.length === 1 ? "itself" : "themselves"} now.` : `I ask you before ${what} ${names.length === 1 ? "takes" : "take"} a new version.`,
        undo: back && !waits ? () => void move(names, !auto, false) : undefined,
      };
    } catch (error) {
      for (const n of names) delete moved[n];
      failed = { error, again: () => void move(names, auto, back) };
    } finally {
      busy = false;
    }
  }
  const ms = () => (moves() ? 380 : 0);
  const [send, receive] = crossfade({ duration: ms });
</script>

{#snippet side(icon: IconName, title: string, items: One[], to: boolean, all: string)}
  <div class="side">
    <div class="h"><b><Icon name={icon} size={16} />{title}</b>{#if admin && items.length && items.length < list.length}<button type="button" class="lk" disabled={busy} onclick={() => move(items.map((a) => a.app), to)}>{all}</button>{/if}</div>
    <div class="ic">
      {#each items as a (a.app)}
        <span in:receive={{ key: a.app }} out:send={{ key: a.app }} animate:flip={{ duration: ms() }}>
          {#if admin}<button type="button" disabled={busy} title="{a.title}: {to ? 'let it update by itself' : 'ask me first'}" aria-label="{a.title}: {to ? 'let it update by itself' : 'ask me first'}" onclick={() => move([a.app], to)}><AppIcon title={a.title} mark={a.mark} size={40} /></button>{:else}<AppIcon title={a.title} mark={a.mark} size={40} />{/if}
        </span>
      {:else}<small class="none">none</small>{/each}
    </div>
  </div>
{/snippet}

<Section icon="opt" title="Who decides" statement={ask.length ? (own.length ? `${own.length === 1 ? "One app updates" : `${Word(own.length)} apps update`} by ${own.length === 1 ? "itself" : "themselves"}` : "I ask you before every update") : "Every app updates by itself"}>
  <div class="two">
    {@render side("moon", "By itself", own, false, "Ask me for all")}
    {@render side("chat", admin ? "Ask me first" : "Ask first", ask, true, "All by themselves")}
  </div>
  {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
  {#if done}<p class="did" role="status"><Icon name="check" size={14} /><span>{done.said}</span>{#if done.undo}<button type="button" class="lk" disabled={busy} onclick={done.undo}>Undo</button>{/if}</p>{/if}
</Section>

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    margin-top: var(--s4);
  }
  .side {
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .h {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 2px 8px;
    min-height: 24px;
  }
  .h b {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
  }
  .h .lk {
    align-self: start;
    font-size: var(--t-cap);
  }
  small {
    font-size: var(--t-micro);
    line-height: 1.3;
    color: var(--mute);
  }
  .ic {
    display: flex;
    flex-wrap: wrap;
    align-content: start;
    gap: 10px;
    min-height: 50px;
    margin-top: 8px;
  }
  .ic button {
    display: block;
    padding: 0;
    background: none;
    border-radius: 22%;
    transition: transform var(--d2) var(--ease);
  }
  .ic button:hover {
    transform: translateY(-3px);
  }
  .ic button:disabled {
    opacity: 1;
  }
  .none {
    align-self: center;
  }
  .did {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  @container sec (max-width: 400px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
    .h {
      min-height: 0;
      margin-bottom: 10px;
    }
  }
</style>
