<script lang="ts">
  // A switch: on or off, at once.
  let { on, label, disabled = false, onflip }: { on: boolean; label: string; disabled?: boolean; onflip: () => void } = $props();
</script>

<button type="button" role="switch" aria-checked={on} aria-label={label} {disabled} onclick={onflip}><span aria-hidden="true"></span></button>

<style>
  button {
    flex: none;
    border: 0;
    padding: 4px;
    background: none;
    border-radius: 12px;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  span {
    position: relative;
    display: block;
    width: 34px;
    height: 20px;
    border-radius: 10px;
    background: var(--color-track);
    box-shadow: inset 0 0 0 1px var(--color-line-strong);
    transition: background-color 0.16s ease;
  }
  span::after {
    content: "";
    position: absolute;
    top: 3px;
    left: 3px;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--color-muted);
    transition: transform 0.16s ease;
  }
  [aria-checked="true"] span {
    background: var(--color-ink);
    box-shadow: none;
  }
  [aria-checked="true"] span::after {
    transform: translateX(14px);
    background: var(--color-on-ink);
  }
</style>
