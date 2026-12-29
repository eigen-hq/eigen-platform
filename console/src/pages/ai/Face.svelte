<script lang="ts">
  // Who it is at a glance: an agent's face, an app's logo, a person's
  // initials, or the sign of what else asks the models.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import type { Who } from "../../lib/spend";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { who, title, name, apps = [], size = 32 }: { who: Who; title: string; /** Whose initials it shows, where the title says more than the name. */ name?: string; apps?: components["schemas"]["App"][]; size?: number } = $props();
  const app = $derived(who.kind === "app" ? apps.find((a) => a.name === who.name) : undefined);
  const initials = $derived((name ?? title).split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?");
</script>

{#if who.kind === "agent"}<span class="m" style:width="{size}px"><Mascot mood="neutral" size={size - 4} /></span>
{:else if who.kind === "app"}<AppIcon {title} mark={app ? mark(logoKeys(app)) : undefined} {size} />
{:else if who.kind === "assistant" || who.kind === "person" || who.kind === "own"}<span class="i" style:width="{size}px" style:height="{size}px" data-i={initials}></span>
{:else}<span class="i sq" style:width="{size}px" style:height="{size}px"><Icon name={who.kind === "key" ? "key" : who.kind === "search" ? "know" : "ai"} size={Math.round(size / 2)} /></span>{/if}

<style>
  .m,
  .i {
    display: grid;
    place-items: center;
    flex: none;
  }
  .i {
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .sq {
    border-radius: var(--r-sm);
  }
</style>
