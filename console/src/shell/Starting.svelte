<script lang="ts">
  // Says over any page that a click still works on: the mail server starts
  // with its first use, which takes minutes the first time (E-797), the
  // sign-in is away for a moment (E-1056), or an update is at the cell's data
  // and takes changes again in a few seconds (E-1580).
  import Icon from "@cell/ui/Icon.svelte";

  let { mail, signin, update }: { /** How many calls wait for each. */ mail: number; signin: number; update: number } = $props();
  // Read once, it makes way: on a phone it would stand over the page for minutes.
  let brief = $state(false);
  const starts = $derived(mail + signin + update > 0);
  $effect(() => {
    brief = false;
    if (!starts) return;
    const t = setTimeout(() => (brief = true), 12_000);
    return () => clearTimeout(t);
  });
</script>

<div class="at" role="status">
  {#if signin}
    <p><Icon name="key" size={18} /><span><b>The sign-in is restarting.</b> {#if !brief}That takes a minute or two. You stay signed in, what you wrote is kept, and I go on by myself.{:else}I go on by myself.{/if}</span></p>
  {:else if update}
    <p><Icon name="up" size={18} /><span><b>The platform updates itself right now.</b> {#if !brief}What you just did goes through in a moment, by itself.{:else}I go on by myself.{/if}</span></p>
  {:else if mail}
    <p><Icon name="mail" size={18} /><span><b>Your mail server is starting.</b> {#if !brief}The first time takes up to two minutes. I go on by myself, just keep this page open.{:else}Keep this page open.{/if}</span></p>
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
  /* Over a conversation it leaves the box free one writes in. */
  :global(body:has(.tk-in)) .at {
    inset: 16px 16px auto;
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
