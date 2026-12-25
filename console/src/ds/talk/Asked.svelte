<!-- All an app shows before a yes, word for word, such as the mail that goes out (E-1161).
     Among other cards it begins with a few lines and opens to the rest; no word of it is ever left out. -->
<script lang="ts">
  let { text, short = false }: { text: string; short?: boolean } = $props();
  let open = $state(false);
  let box = $state<HTMLElement>();
  let width = $state(0);
  // Whether the few lines hold it all changes with the width.
  const more = $derived(short && !!box && (open || (width > 0 && box.scrollHeight > box.clientHeight + 1)));
</script>

<div class="asked">
  <p bind:this={box} bind:clientWidth={width} class:short={short && !open}>{text}</p>
  {#if more}<button type="button" class="lk" aria-expanded={open} onclick={() => (open = !open)}>{open ? "Show less" : "Read it all"}</button>{/if}
</div>

<style>
  .asked {
    margin: var(--s3) 0 0;
    padding-left: var(--s3);
    border-left: 1.5px solid var(--line);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  p {
    margin: 0;
    white-space: pre-line;
    overflow-wrap: anywhere;
    color: var(--t2);
  }
  .short {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 6;
    line-clamp: 6;
    overflow: hidden;
  }
  .lk {
    margin-top: 6px;
  }
</style>
