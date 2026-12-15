<script lang="ts">
  // An on/off switch, as the design's settings draw it.
  let { on, label, disabled = false, onflip }: { on: boolean; label: string; disabled?: boolean; onflip: () => void } = $props();
</script>

<button type="button" class="sw" class:on role="switch" aria-checked={on} aria-label={label} {disabled} onclick={onflip}><i></i></button>

<style>
  .sw {
    width: 36px;
    height: 20px;
    flex: none;
    border: 0;
    border-radius: var(--r-pill);
    padding: 2px;
    background: var(--hl3, var(--line));
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .sw i {
    display: block;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: var(--shadow-sm);
    transition: translate var(--d1) var(--ease);
  }
  .sw.on {
    background: var(--ink);
  }
  .sw.on i {
    translate: 16px 0;
    background: var(--bg-page);
  }
  .sw:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .sw:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: 2px;
  }
</style>
