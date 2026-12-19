<script lang="ts">
  // The short word people use for what the app is for (E-562); empty takes it back to the jobs it does.
  import { untrack } from "svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  let word = $state(untrack(() => s.app?.usedFor ?? ""));
  let failed = $state<unknown>(null);
  async function save() {
    if (s.asking) return;
    s.asking = true;
    failed = null;
    try {
      await s.patch({ usedFor: word.trim() || null }, "what the app is for, named in the console");
      s.close();
    } catch (e) {
      failed = e;
    }
    s.asking = false;
  }
</script>

<div class="see" aria-hidden="true"><AppIcon title={s.title} mark={s.mark} size={52} /><span><b class:none={!word.trim()}>{word.trim() || "Passwords"}</b><small>{s.title}</small></span></div>
<form class="ax-form" onsubmit={(e) => (e.preventDefault(), save())}>
  <label class="ax-fl">What people call it<input bind:value={word} maxlength="40" placeholder="Passwords" autocomplete="off" /></label>
  {#if failed}<Failure error={failed} doing="naming what {s.title} is for" />{/if}
  <div class="ax-acts"><button class="b p" type="submit" disabled={s.asking || word.trim() === (s.app?.usedFor ?? "")}>{word.trim() ? "Save" : "Take the name back"}</button></div>
</form>

<style>
  /* How it will stand on the apps page. */
  .see {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: var(--s4);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .see span:last-child {
    display: grid;
    min-width: 0;
  }
  b {
    font-size: var(--t-title);
    letter-spacing: var(--tr-t);
    line-height: 1.2;
    overflow-wrap: anywhere;
  }
  b.none {
    color: var(--mute);
    opacity: 0.6;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
