<script lang="ts">
  // A picture made on the spot (E-1731), to see what the model makes of it.
  import { api, must } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ApiError } from "../../lib/api/client";
  import { pretty } from "./words";
  import { CURRENCY } from "../../lib/spend";

  let prompt = $state("");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let made = $state<{ url: string; model: string; cost: string } | null>(null);
  $effect(() => () => {
    if (made) URL.revokeObjectURL(made.url);
  });

  async function run() {
    if (busy || !prompt.trim()) return;
    busy = true;
    failed = null;
    try {
      let m = must(await api.POST("/v0/media", { body: { kind: "image", prompt } }));
      const params = { path: { id: m.id } };
      while (m.state === "making") {
        await new Promise((r) => setTimeout(r, 3000));
        m = must(await api.GET("/v0/media/{id}", { params }));
      }
      if (m.state === "failed") throw new ApiError({ error: m.problem ?? "The picture could not be made", code: "media", next: m.next ? [{ text: m.next }] : [] });
      const file = must(await api.GET("/v0/media/{id}/file", { params, parseAs: "blob" })) as unknown as Blob;
      made = { url: URL.createObjectURL(file), model: pretty(m.model ?? ""), cost: (m.cost ?? 0).toLocaleString("en", { style: "currency", currency: m.currency ?? CURRENCY, maximumFractionDigits: 3 }) };
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<div class="try">
  <label for="try-picture">Try it</label>
  <div class="ask">
    <input id="try-picture" bind:value={prompt} placeholder="A red bicycle in the rain" autocomplete="off" disabled={busy} onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), void run())} />
    <button type="button" class="b" disabled={busy || !prompt.trim()} onclick={run}>{busy ? "Drawing …" : "Draw"}</button>
  </div>
  {#if failed}<Failure error={failed} doing="making the picture" onretry={run} />{/if}
  {#if busy}<div class="pic wait" role="status" aria-label="Drawing"></div>{:else if made}
    <figure><img class="pic" src={made.url} alt={prompt} /><figcaption>{made.model} · {made.cost}</figcaption></figure>
  {/if}
</div>

<style>
  .try {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--edge);
  }
  .ask {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
  figure {
    display: grid;
    gap: 6px;
    margin: 0;
  }
  figcaption {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pic {
    display: block;
    width: min(100%, 360px);
    border-radius: var(--r-md);
  }
  .wait {
    aspect-ratio: 1;
    background: linear-gradient(100deg, var(--bg-page) 40%, var(--tint-ink) 50%, var(--bg-page) 60%) 0 0 / 300% 100%;
    animation: run 1.6s var(--ease) infinite;
  }
  @keyframes run {
    from {
      background-position: 100% 0;
    }
    to {
      background-position: 0 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .wait {
      animation: none;
    }
  }
</style>
