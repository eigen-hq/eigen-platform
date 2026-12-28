<script lang="ts">
  // Somebody noticed that people's data may have got out: one field, their own
  // words, and no blame.
  import { carry, send } from "$lib/api/write";
  import Area from "../../parts/Area.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";
  import { tell } from "../../shell/told.svelte";

  let { sees }: { /** They may look at the case afterwards. */ sees: boolean } = $props();
  let what = $state("");
  export function begin(at: HTMLElement) {
    ask(at, {
      title: "Did data get out?",
      text: "A mail to the wrong address, a lost stick, a folder open to everybody: say it in your own words, now rather than perfectly. The law gives 72 hours from here on.",
      yes: sees ? "Open a case" : "Tell the admins",
      fields,
      ready: () => !!what.trim(),
      does: async () => {
        let id = "";
        await carry(async () => void ({ id } = await send("post", "/v0/breaches", { body: { what: what.trim() } })));
        what = "";
        if (sees) go(opened(id));
        else tell({ title: "Thank you for saying so right away", text: "That helps most. Your admins know now and take it from here." });
      },
    });
  }
</script>

{#snippet fields()}<Area label="What happened" placeholder="I sent the wage list to the wrong address." bind:value={what} />{/snippet}
