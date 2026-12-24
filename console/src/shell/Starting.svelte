<script lang="ts">
  // Says over any page that a click still works on: the mail server starts
  // with its first use, which takes minutes the first time (E-797).
  import Icon from "@cell/ui/Icon.svelte";

  let { mail }: { /** How many calls wait for it. */ mail: number } = $props();
  // Read once, it makes way: on a phone it would stand over the page for minutes.
  let brief = $state(false);
  const starts = $derived(mail > 0);
  $effect(() => {
    brief = false;
    if (!starts) return;
    const t = setTimeout(() => (brief = true), 12_000);
    return () => clearTimeout(t);
  });
</script>

<div class="at" role="status">
  {#if mail}
    <p><Icon name="mail" size={18} /><span><b>Your mail server is starting.</b> {#if !brief}The first time takes up to five minutes. I go on by myself, just keep this page open.{:else}Keep this page open.{/if}</span></p>
  {/if}
</div>

<style>
  .at {
    position: fixed;
    z-index: 60;
    inset: auto 88px 20px;
    display: grid;
    justify-items: center;
    pointer-events: none;
  }
  p {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    max-width: 58ch;
    margin: 0;
    padding: 12px 16px;
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
    font-size: var(--t-sm);
    line-height: var(--lh);
    color: var(--t2);
    animation: rise 0.3s var(--ease) both;
  }
  p :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--g2);
  }
  b {
    font-weight: 600;
    color: var(--ink);
  }
</style>
