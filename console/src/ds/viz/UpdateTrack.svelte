<script lang="ts">
  // One app on its way to a new version: the version it runs, the backup,
  // the update, the check, the new version, and the way back when the check
  // fails. The app itself stands where it is now.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  export type At = "before" | "backup" | "update" | "check" | "done" | "back";
  let { app, from, to, at }: { app: { title: string; mark?: Mark }; /** The version it runs, when known. */ from?: string; to: string; at: At } = $props();
  const ORDER: At[] = ["before", "backup", "update", "check", "done"];
  const SAID: Record<At, string> = { before: "has not started", backup: "gets its backup", update: "gets the new version", check: "gets checked", done: "runs the new version", back: "went back to the version before" };
  const pos = $derived(at === "back" ? 0 : ORDER.indexOf(at));
  // How far the line is walked: a failed one got as far as the check.
  const far = $derived(at === "back" ? 3 : pos);
  const moving = $derived(at === "backup" || at === "update" || at === "check");
</script>

<div class="tr" class:back={at === "back"} style:--pos={pos} style:--far={far} role="img" aria-label="{app.title} on the way to {to}: it {SAID[at]}">
  <svg class="arc" viewBox="0 0 100 40" preserveAspectRatio="none" aria-hidden="true"><path d="M70 40C70 2 62 2 56 2H24C18 2 10 2 10 36" /></svg>
  <i class="tip" aria-hidden="true"></i>
  <span class="no">not healthy? back</span>
  <i class="ln" aria-hidden="true"></i>
  <span class="st">{#if pos !== 0}<i class="end"></i>{/if}<b>{from || "before"}</b></span>
  <span class="st">{#if pos !== 1}<i class="nd" class:did={far > 1}><Icon name="backup" size={16} /></i>{/if}<b>Back up</b></span>
  <span class="st">{#if pos !== 2}<i class="nd" class:did={far > 2}><Icon name="up" size={16} /></i>{/if}<b>Update</b></span>
  <span class="st">{#if pos !== 3}<i class="nd" class:did={far > 3} class:bad={at === "back"}><Icon name={at === "back" ? "x" : "check"} size={16} /></i>{/if}<b>Check</b></span>
  <span class="st">{#if pos !== 4}<i class="end"></i>{/if}<b class="new">{to}</b></span>
  <span class="who"><AppIcon title={app.title} mark={app.mark} state={moving ? "upd" : ""} size={44} /></span>
</div>

<style>
  .tr {
    position: relative;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    padding-top: 40px;
  }
  .st {
    position: relative;
    display: grid;
    justify-items: center;
    align-content: end;
    grid-template-rows: 48px auto;
    align-items: center;
    gap: 4px;
    text-align: center;
  }
  .st b {
    grid-row: 2;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: var(--t-cap);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    color: var(--mute);
  }
  .st:first-of-type b,
  .st b.new {
    font-weight: 600;
    color: var(--ink);
  }
  .nd {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--under, var(--surface));
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    color: var(--mute);
  }
  .nd.did {
    background: var(--ink);
    box-shadow: none;
    color: var(--bg-page);
  }
  .nd.bad {
    background: var(--warn);
    box-shadow: none;
    color: var(--bg-page);
  }
  .end {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--under, var(--surface));
    box-shadow: inset 0 0 0 2px var(--hl3);
  }
  .ln {
    position: absolute;
    left: 10%;
    right: 10%;
    top: 63px;
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--hl3) 0 6px, transparent 6px 12px);
  }
  .ln::after {
    content: "";
    position: absolute;
    inset: 0 auto 0 0;
    width: calc(var(--far) * 25%);
    background: var(--ink);
    transform-origin: left;
    animation: growx 0.7s 0.1s var(--ease) both;
  }
  .arc {
    position: absolute;
    left: 0;
    top: 6px;
    width: 100%;
    height: 36px;
    overflow: visible;
  }
  .arc path {
    fill: none;
    stroke: var(--hl3);
    stroke-width: 1.5;
    stroke-dasharray: 4 5;
    vector-effect: non-scaling-stroke;
  }
  .tip {
    position: absolute;
    left: 10%;
    top: 35px;
    border: 4px solid transparent;
    border-top: 6px solid var(--hl3);
    border-bottom: 0;
    transform: translateX(-50%);
  }
  .no {
    position: absolute;
    left: 40%;
    top: -1px;
    padding: 0 10px;
    transform: translateX(-50%);
    background: var(--under, var(--surface));
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .back .arc path {
    stroke: var(--warn);
    stroke-dasharray: none;
    stroke-width: 2;
  }
  .back .tip {
    border-top-color: var(--warn);
  }
  .who {
    position: absolute;
    left: calc(10% + var(--pos) * 20%);
    top: 42px;
    transform: translateX(-50%);
  }
  .who :global(.tile) {
    box-shadow: 0 0 0 4px var(--under, var(--surface));
  }
  @media (prefers-reduced-motion: no-preference) {
    /* The app walks to where it is; one that went back comes from the check. */
    .who {
      animation: walk 0.7s 0.1s var(--ease) backwards;
    }
    .back .who {
      animation-name: home;
    }
    @keyframes walk {
      from {
        left: 10%;
      }
    }
    @keyframes home {
      from {
        left: 70%;
      }
    }
  }
</style>
