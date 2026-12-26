<!-- What runs in an app to the letter, one click below what it does (E-1289): the words are the agent's, so who wants to can hold them against it. -->
<script lang="ts">
  let { text }: { text: string } = $props();
</script>

{#if text}<details><summary>What runs exactly</summary><pre>{text}</pre></details>{/if}

<style>
  details {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
  summary {
    width: fit-content;
    color: var(--t2);
    cursor: pointer;
  }
  pre {
    margin: 6px 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--t2);
  }
</style>
