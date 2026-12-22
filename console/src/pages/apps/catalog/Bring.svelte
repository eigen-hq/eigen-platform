<script lang="ts">
  // The second way (E-186, E-577): what an app can come as, four things
  // that run together into one app of the cell. Each opens the way in with
  // it picked.
  import { sourceMark } from "../../../lib/logos";
  import Mark from "../../../lib/ui/Mark.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";

  let { onpick }: { onpick: (what: "link" | "archive" | "file") => void } = $props();
  const WAYS = [
    { key: "git", what: "link", title: "Repository", logo: sourceMark("git"), icon: "log" },
    { key: "image", what: "link", title: "Image", logo: sourceMark("image"), icon: "apps" },
    { key: "compose", what: "file", title: "Compose file", logo: undefined, icon: "files" },
    { key: "zip", what: "archive", title: "Its files", logo: undefined, icon: "clip" },
  ] as const;
</script>

<div class="br">
  <Wires mid wires={WAYS.map((w) => ({ from: w.key, to: "own" }))} />
  <div class="ways">
    {#each WAYS as w, i (w.key)}<button type="button" data-at={w.key} style:--j={i} onclick={() => onpick(w.what)}><span>{#if w.logo}<Mark mark={w.logo} size={24} />{:else}<Icon name={w.icon} size={22} />{/if}</span><b>{w.title}</b></button>{/each}
  </div>
  <button type="button" class="to" onclick={() => onpick("link")}><span data-at="own"><Icon name="plus" size={30} /></span><b>Your own app</b></button>
</div>

<style>
  .br {
    display: grid;
    position: relative;
    grid-template-columns: minmax(0, auto) auto;
    justify-content: space-between;
    align-items: center;
    margin-top: var(--s4);
  }
  .ways {
    display: grid;
    gap: 8px;
  }
  .ways button {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 48px;
    padding: 0 18px 0 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease), transform var(--d2) var(--ease);
  }
  .ways button:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    transform: translateX(3px);
  }
  .ways span {
    display: grid;
    place-items: center;
    width: 34px;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    white-space: nowrap;
  }
  .to {
    display: grid;
    justify-items: center;
    gap: 12px;
    background: none;
  }
  .to span {
    display: grid;
    place-items: center;
    width: 84px;
    height: 84px;
    border-radius: 19px;
    background: var(--ink);
    color: var(--surface);
    transition: transform var(--d2) var(--ease);
  }
  .to:hover span {
    transform: translateY(-4px) scale(1.04);
  }
  @media (prefers-reduced-motion: no-preference) {
    .ways button {
      animation: popin 0.35s calc(var(--j) * 60ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    .br {
      grid-template-columns: minmax(0, 1fr);
    }
    .ways {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .to {
      display: none;
    }
  }
</style>
