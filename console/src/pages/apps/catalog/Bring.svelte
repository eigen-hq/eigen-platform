<script lang="ts">
  // The second way (E-186, E-577): what an app can come as, four things
  // each opening the way in with it picked, and the way in itself.
  import { sourceMark } from "../../../lib/logos";
  import Mark from "../../../lib/ui/Mark.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { onpick }: { onpick: (what: "link" | "archive" | "file") => void } = $props();
  const WAYS = [
    { key: "git", what: "link", title: "Repository", logo: sourceMark("git"), icon: "log" },
    { key: "image", what: "link", title: "Image", logo: sourceMark("image"), icon: "apps" },
    { key: "compose", what: "file", title: "Compose file", logo: undefined, icon: "files" },
    { key: "zip", what: "archive", title: "Its files", logo: undefined, icon: "clip" },
  ] as const;
</script>

<div class="br">
  {#each WAYS as w, i (w.key)}<button type="button" style:--j={i} onclick={() => onpick(w.what)}><span>{#if w.logo}<Mark mark={w.logo} size={28} />{:else}<Icon name={w.icon} size={24} />{/if}</span><b>{w.title}</b></button>{/each}
  <button type="button" class="to" style:--j={WAYS.length} onclick={() => onpick("link")}><span><Icon name="plus" size={24} /></span><b>Your own app</b></button>
</div>

<style>
  .br {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: var(--s2);
    margin-top: var(--s4);
  }
  button {
    display: grid;
    align-content: space-between;
    gap: var(--s4);
    min-height: 104px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease), translate var(--d2) var(--ease);
  }
  button:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
    translate: 0 -2px;
  }
  span {
    display: grid;
    justify-items: start;
    align-items: center;
    height: 28px;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .to {
    background: var(--ink);
    color: var(--surface);
  }
  @media (prefers-reduced-motion: no-preference) {
    button {
      animation: popin 0.35s calc(var(--j) * 60ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    .br {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .to {
      display: none;
    }
  }
</style>
