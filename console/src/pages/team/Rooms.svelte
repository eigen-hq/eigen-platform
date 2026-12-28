<script lang="ts">
  // Who can use what, on a phone (E-1612): the groups as lines with how many
  // are in and what they open; a group opens as itself, the rest as its apps.
  // Who may open one app is set where the app is.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import type { IconName } from "@cell/ui/icons";
  import Tap from "../../ds/page/Tap.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";

  type App = components["schemas"]["App"];
  export type Room = { key: string; name: string; icon: IconName; people?: number; apps: App[]; notes?: Record<string, string>; go?: () => void };
  let { rooms, onnew }: { rooms: Room[]; onnew?: () => void } = $props();
  let open = $state("");
  const at = $derived(rooms.find((r) => r.key === open));
  const says = (r: Room) => [r.people !== undefined && (r.people ? plural(r.people, "person", "people") : "empty"), r.apps.length && plural(r.apps.length, "app")].filter(Boolean).join(", ");
</script>

<div class="taplist">
  {#each rooms as r (r.key)}<Tap icon={r.icon} name={r.name} is={says(r)} onpress={r.go ?? (() => (open = r.key))} />{/each}
  {#if onnew}<Tap icon="plus" name="New group" onpress={onnew} />{/if}
</div>

{#if at}
  <Sheet title={at.name} icon={at.icon} onclose={() => (open = "")}>
    <div class="taplist">
      {#each at.apps as a (a.name)}
        <a class="ap" href="/apps/{encodeURIComponent(a.name)}#access"><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={40} /><span><b>{a.title || a.name}</b>{#if at.notes?.[a.name]}<small>{at.notes[a.name]}</small>{/if}</span><i aria-hidden="true">›</i></a>
      {/each}
    </div>
  </Sheet>
{/if}

<style>
  .ap {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-height: 60px;
    padding: 8px 16px 8px 12px;
    color: inherit;
    text-decoration: none;
  }
  b {
    display: block;
    font-size: var(--t-body);
    font-weight: 500;
  }
  small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  i {
    font-style: normal;
    font-size: 20px;
    color: var(--mute);
  }
</style>
