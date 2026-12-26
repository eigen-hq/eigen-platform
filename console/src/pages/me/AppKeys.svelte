<script lang="ts">
  // A person's own keys for apps (E-535): the apps that keep a sign-in of
  // their own know the person by such a key, and the agents and their
  // assistant work there as them with it. The picture is the line from the
  // agent through the key to the app. For everyone signed in; on Settings
  // and on the assistant's page.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import { names } from "../../lib/clients";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { hue } from "../../ds/viz/Wires.svelte";
  import AppKeySheet from "./AppKeySheet.svelte";

  let { wide = false }: { wide?: boolean } = $props();
  type Key = components["schemas"]["AppKey"];
  let keys = $state<Key[] | null>(null);
  let lost = $state<unknown>(null);
  async function load() {
    try {
      keys = must(await api.GET("/v0/me/app-keys")).data ?? [];
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    load();
  });

  // The app whose key is open; "" while one picks the app first.
  let open = $state<string | null>(null);
  const title = (k: Key) => k.title || k.app || "";
</script>

<Section
  icon="key"
  title="Your own app keys"
  {wide}
  hold="assistant/keys"
  ready={!!keys || !!lost}
  statement={keys === null ? (lost ? "Your keys did not load" : "Reading …") : keys.length ? `Your agents work as you in ${names(keys.map(title))}` : "Your agents use your cell account"}
  caption={keys?.length ? "" : "Some apps want a key of yours."}
>
  {#if lost && keys === null}<Failure error={lost} doing="reading your app keys" onretry={load} />{/if}
  {#if keys}
    {#each keys as k (k.app)}
      <button type="button" class="kr" onclick={() => (open = k.app ?? "")}>
        <span class="line"><Mascot mood="neutral" size={28} /><Thread state="rest" color={hue(0.5)} /><span class="ky"><Icon name="key" size={13} /></span><Thread state="rest" color={hue(0.5)} /><AppIcon title={title(k)} mark={mark([k.app ?? "", title(k)])} size={40} /></span>
        <span class="nm">{title(k)}{" "}<small>since {ago(k.at)}</small></span>{" "}
        <span class="lk">Open ›</span>
      </button>
    {/each}
    <Ghost title={keys.length ? "Add another app" : "Add a key"} sub="" onclick={() => (open = "")} />
  {/if}
</Section>

{#if open !== null}
  <AppKeySheet app={open} {keys} onclose={() => (open = null)} onchange={(list) => (keys = list)} />
{/if}

<style>
  .kr {
    width: 100%;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 12px;
    margin-bottom: 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .kr:hover,
  .kr:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .line {
    display: flex;
    align-items: center;
    width: 172px;
  }
  .ky {
    width: 26px;
    height: 26px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
  }
  .nm {
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .kr .lk {
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .line .ky {
      animation: pop 0.35s var(--ease) 0.4s backwards;
    }
  }
  @container sec (max-width: 400px) {
    .kr {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .kr .lk {
      display: none;
    }
    .line {
      width: 136px;
    }
  }
</style>
