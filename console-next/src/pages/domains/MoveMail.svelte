<script lang="ts">
  // Asks which domain mail should come from; what it takes is looked at before
  // anything moves (Mail.svelte).
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { isDomain, mailKey, typed } from "$lib/domains";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";
  const mail = read("/v0/mail");
  let name = $state("");
  export function begin(at: HTMLElement) {
    name = "";
    ask(at, {
      title: "Which domain should mail come from?",
      text: "One of the company's own, so that addresses end in it. First you see what it takes, nothing moves yet.",
      yes: "Look at it",
      fields,
      ready: () => isDomain(typed(name)) && typed(name) !== mail.value?.ownServer?.domain,
      does: async () => go(opened(mailKey(typed(name)))),
    });
  }
</script>

{#snippet fields()}<Input aria-label="Domain" placeholder="example.com" bind:value={name} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}
