<script lang="ts">
  // The way one copy takes, up close (E-587): the cell, the line with the
  // lock on it (your key encrypts every copy), and the place with what it
  // holds. Light runs where copies arrive; the line is red when one failed.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Wires from "../../ds/viz/Wires.svelte";

  let { title, note = "", icon = "cloud", state }: { title: string; note?: string; icon?: IconName; state: "ok" | "copying" | "failed" | "none" } = $props();
  const says = $derived({ ok: "Encrypted copies go to", copying: "Encrypted copies are on their way to", failed: "Copies do not reach", none: "No copy yet at" }[state]);
</script>

<div class="cw {state}" role="img" aria-label="{says} {title}{note ? `: ${note}` : ''}">
  <Wires wires={[{ from: "cell", to: "place", state: state === "failed" ? "cut" : state === "none" ? "rest" : "works", dashed: state === "none" }]} />
  <span class="t" data-at="cell"><Icon name="server" size={20} /><b>Your cell</b></span>
  <span class="ln"><i><Icon name={state === "failed" ? "x" : "lock"} size={13} /></i></span>
  <span class="t to" data-at="place"><Icon name={icon} size={20} /><b>{title}</b>{#if note}<small>{note}</small>{/if}</span>
</div>

<style>
  .cw {
    position: relative;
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
    background: var(--bg-page);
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
  .ln i {
    position: relative;
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--bg-page);
    box-shadow: 0 0 0 4px var(--surface);
  }
  .none .to {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .failed .ln i {
    color: var(--warn-ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    .ln i,
    .to {
      animation: pop 0.3s 0.4s var(--ease) backwards;
    }
  }
</style>
