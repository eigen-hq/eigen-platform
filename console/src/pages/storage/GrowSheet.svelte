<script lang="ts">
  // One more machine, wherever it was asked for: booked at the host, or a
  // server of their own.
  import AddMachine from "./AddMachine.svelte";
  import BookMachine from "./BookMachine.svelte";
  import type { Grow } from "./grow.svelte";

  let { grow }: { grow: Grow } = $props();
  const close = () => void (grow.open = false);
</script>

{#if grow.open}
  {#if grow.plan?.books}<BookMachine need={grow.need} plan={grow.plan} booked={grow.booked} failed={grow.failed ?? undefined} onclose={close} onshow={close} />
  {:else}<AddMachine cap={grow.cap} bind:join={grow.join} joined={grow.joined} onclose={close} onshow={close} />{/if}
{/if}
