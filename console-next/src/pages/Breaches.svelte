<script lang="ts">
  // Data that may have got out: everybody can say so, admins and auditors see the cases.
  import { read } from "$lib/api/read.svelte";
  import Go from "../parts/Go.svelte";
  import Nothing from "../parts/Nothing.svelte";
  import Page from "../parts/Page.svelte";
  import Cases from "./breaches/Cases.svelte";
  import Tell from "./breaches/Tell.svelte";

  const me = read("/v0/whoami");
  let tell = $state<Tell>();
</script>

{#if me.value?.role === "admin" || me.value?.role === "auditor"}
  <Cases />
{:else}
  <Tell bind:this={tell} sees={false} />
  <Page of={[me]}>
    <Nothing title="Did data get out?" text="A mail to the wrong address, a lost stick, a folder open to everybody: say so right away. Your admins take it from there.">
      <Go does={(at) => tell?.begin(at)}>Tell the admins</Go>
    </Nothing>
  </Page>
{/if}
