<script lang="ts">
  // The short word people use for what the app is for (E-562); empty takes it back to the jobs it does.
  import { untrack } from "svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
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

<p class="ax-says">One or two words, the way people in your company say it, such as Passwords or Invoices. It stands above the product's name on the apps page.</p>
<form class="ax-form" onsubmit={(e) => (e.preventDefault(), save())}>
  <label class="ax-fl">Its short name<input bind:value={word} maxlength="40" placeholder="Passwords" autocomplete="off" /></label>
  {#if failed}<Failure error={failed} doing="naming what {s.title} is for" />{/if}
  <div class="ax-acts"><button class="b p" type="submit" disabled={s.asking || word.trim() === (s.app?.usedFor ?? "")}>{word.trim() ? "Save" : "Take the name back"}</button></div>
</form>
