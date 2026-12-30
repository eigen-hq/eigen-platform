<script lang="ts">
  // A question that nobody took yet: mostly that is a second. An AI that was
  // just connected takes a minute, and an open model downloads first
  // (E-1870): then the admin sees how far it is.
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { pretty } from "../../pages/ai/words";

  let { since, children }: { since: string; /** What stands here otherwise. */ children: Snippet } = $props();

  let says = $state("");
  let wrong = $state(false);
  async function look() {
    if (Date.now() - Date.parse(since) < 5000) return;
    const m = must(await api.GET("/v0/models"));
    if (!m.pending) return void (says = "");
    const first = m.providers[0];
    if (first?.provider !== "cell") return void (says = "The AI is connected and starts now. In about a minute I answer.");
    const own = must(await api.GET("/v0/models/cell")).find((x) => x.model === first.model);
    const name = pretty(first.model);
    wrong = !!own?.problem;
    says = own?.problem ?? (own?.room || own?.waiting ? `${name} waits for free memory. ${own.room ?? own.waiting}` : `${name} downloads once. That takes some minutes, then I answer here. You need not wait.`);
  }
  $effect(() => {
    const go = () => document.hidden || void look().catch((e: unknown) => console.error("how far the AI is did not load", e));
    go();
    const t = setInterval(go, 5000);
    return () => clearInterval(t);
  });
</script>

{#if says}
  <span class="tx" role="status">{says}</span>
  {#if wrong}<div class="btns"><a class="b sm p" href="/ai">Choose another one</a></div>{/if}
{:else}{@render children()}{/if}
