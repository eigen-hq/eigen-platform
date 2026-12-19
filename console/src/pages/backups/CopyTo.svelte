<script lang="ts">
  // The way one copy takes, up close: the cell, the line with the lock on
  // it (your key encrypts every copy), and the place with what it holds.
  // The line runs while a copy is on its way and breaks when one failed.
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";

  let { title, note = "", icon = "cloud", state }: { title: string; note?: string; icon?: IconName; state: "ok" | "copying" | "failed" | "none" } = $props();
  const says = $derived({ ok: "Encrypted copies go to", copying: "Encrypted copies are on their way to", failed: "Copies do not reach", none: "No copy yet at" }[state]);
</script>

<div class="cw {state}" role="img" aria-label="{says} {title}{note ? `: ${note}` : ''}">
  <span class="t"><Icon name="server" size={20} /><b>Your cell</b></span>
  <span class="ln"><i><Icon name={state === "failed" ? "x" : "lock"} size={13} /></i></span>
  <span class="t to"><Icon name={icon} size={20} /><b>{title}</b>{#if note}<small>{note}</small>{/if}</span>
</div>

<style>
  .cw {
    display: grid;
    grid-template-columns: auto minmax(48px, 1fr) minmax(0, auto);
    align-items: center;
    margin: 0 0 var(--s4);
  }
  .t {
    display: grid;
    gap: 2px;
    justify-items: start;
    padding: 14px 16px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    min-width: 0;
  }
  .t b {
    margin-top: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .t small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln {
    position: relative;
    display: grid;
    place-items: center;
    height: 26px;
  }
  .ln::before {
    content: "";
    position: absolute;
    inset: 12px 0 auto;
    border-top: 1.5px solid var(--ink);
  }
  .ln i {
    position: relative;
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .none .ln::before,
  .copying .ln::before {
    border-top-style: dashed;
  }
  .none .to {
    box-shadow: none;
    outline: 1.5px dashed var(--hl3);
    outline-offset: -1.5px;
  }
  .failed .ln::before {
    border-top: 1.5px dashed var(--bad);
  }
  .failed .ln i {
    color: var(--bad);
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  @media (prefers-reduced-motion: no-preference) {
    .ln::before {
      transform-origin: 0 50%;
      animation: growx 0.5s var(--ease) backwards;
    }
    .ln i,
    .to {
      animation: pop 0.3s 0.4s var(--ease) backwards;
    }
  }
</style>
