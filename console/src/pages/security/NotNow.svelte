<script lang="ts">
  // How long an update waits, and why: the same question for an app and for
  // the platform itself.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";

  let { title, night, busy, failure, onmove, onclose }: { title: string; /** The window opens at night. */ night: boolean; busy: boolean; failure: Snippet; onmove: (windows: number, why: string) => void; onclose: () => void } = $props();
  let windows = $state(1);
  let why = $state("");
</script>

<Sheet title="Not now for {title}" icon="up" {onclose}>
  <div class="opts" role="group" aria-label="How long">
    {#each [[1, night ? "Skip tonight" : "Skip the next window"], [3, "Three windows"], [7, "A week"]] as const as [n, t] (n)}<button type="button" class="nt" class:on={windows === n} aria-pressed={windows === n} onclick={() => (windows = n)}><span aria-hidden="true">{#each { length: n } as _, m (m)}<Icon name="moon" size={14} />{/each}</span>{t}</button>{/each}
  </div>
  <input class="zq" type="text" bind:value={why} maxlength="200" placeholder="Why? Month-end close, for example" aria-label="Why the update waits" autocomplete="off" />
  {@render failure()}
  <div class="pact"><button type="button" class="b p" disabled={busy} onclick={() => onmove(windows, why.trim())}>Move it</button><button type="button" class="b" onclick={onclose}>Never mind</button></div>
</Sheet>

<style>
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: var(--s3);
  }
  .nt {
    display: grid;
    justify-items: center;
    align-content: end;
    gap: 8px;
    flex: 1 1 110px;
    padding: 14px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .nt span {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 3px;
    max-width: 76px;
  }
  .nt.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .zq {
    width: 100%;
    height: 40px;
    padding: 0 14px;
    margin-bottom: var(--s2);
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
</style>
