<script lang="ts">
  // A value one step up or down, such as an hour (E-552), as phones have it:
  // two halves of one control with the value between them. A new value is read
  // out, and a button at its end keeps the focus.
  let { value, label, down, up, min = false, max = false }: { value: string; label: string; down: () => void; up: () => void; min?: boolean; max?: boolean } = $props();
</script>

<span class="step" role="group" aria-label={label}>
  <button type="button" onclick={() => min || down()} aria-disabled={min} aria-label="Less"><i></i></button><b aria-live="polite">{value}</b><button type="button" onclick={() => max || up()} aria-disabled={max} aria-label="More"><i class="plus"></i></button>
</span>

<style>
  .step {
    display: inline-flex;
    align-items: center;
    flex: none;
    height: 36px;
    padding: 3px;
    border-radius: var(--r-pill);
    background: var(--tint2);
    color: var(--ink);
  }
  button {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--bg-page);
    color: inherit;
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  button:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  button[aria-disabled="true"] {
    background: transparent;
    color: var(--mute);
    opacity: 0.45;
    cursor: default;
  }
  i {
    width: 12px;
    height: 12px;
    background: linear-gradient(currentColor, currentColor) center / 12px 1.75px no-repeat;
  }
  .plus {
    background: linear-gradient(currentColor, currentColor) center / 12px 1.75px no-repeat, linear-gradient(currentColor, currentColor) center / 1.75px 12px no-repeat;
  }
  b {
    min-width: 72px;
    padding: 0 8px;
    text-align: center;
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  @media (pointer: coarse) {
    .step {
      height: 44px;
    }
    button {
      width: 38px;
      height: 38px;
    }
  }
</style>
