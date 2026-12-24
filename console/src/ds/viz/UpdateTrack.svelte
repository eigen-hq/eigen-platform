<script lang="ts">
  // One app on its way to a new version (E-587): the version it runs, the
  // backup, the update, the check, the new version, and the way back when the
  // check fails. Light runs as far as it got; the app stands where it is now.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";

  export type At = "before" | "backup" | "update" | "check" | "done" | "back";
  let { app, from, to, at }: { app: { title: string; mark?: Mark }; /** The version it runs, when known. */ from?: string; to: string; at: At } = $props();
  const ORDER: At[] = ["before", "backup", "update", "check", "done"];
  const SAID: Record<At, string> = { before: "has not started", backup: "gets its backup", update: "gets the new version", check: "gets checked", done: "runs the new version", back: "went back to the version before" };
  const pos = $derived(at === "back" ? 0 : ORDER.indexOf(at));
  // How far the line is walked: a failed one got as far as the check.
  const far = $derived(at === "back" ? 3 : pos);
  const moving = $derived(at === "backup" || at === "update" || at === "check");
  let w = $state(0), host = $state<HTMLElement>();
  const x = (i: number) => (0.1 + i * 0.2) * w, R = [10, 20, 20, 20, 10], Y = 64;
  // How much of a stop's side stays free: more where the app stands.
  const side = (i: number) => (i === pos ? 28 : R[i]!);
  const strands = $derived<Strand[]>([
    ...[0, 1, 2, 3].map((i): Strand => ({ id: `${i}`, d: `M${x(i) + side(i)} ${Y}L${x(i + 1) - side(i + 1)} ${Y}`, dashed: i >= far, look: i < far && at !== "back" ? "lit" : undefined, flow: i < far && at !== "back" ? 0.5 : 0, color: hue(i / 4) })),
    { id: "back", d: `M${x(3)} 42C${x(3)} 8 ${x(2.6)} 8 ${x(2.3)} 8L${x(0.7)} 8C${x(0.4)} 8 ${x(0)} 8 ${x(0)} ${at === "back" ? 34 : 46}`, dashed: at !== "back", look: at === "back" ? "lit" : undefined, color: "var(--warn)", flow: at === "back" ? 0.5 : 0 },
  ]);
</script>

<div class="tr" class:back={at === "back"} style:--pos={pos} bind:this={host} bind:clientWidth={w} role="img" aria-label="{app.title} on the way to {to}: it {SAID[at]}">
  {#if w}<Strands {strands} width={w} area={host} />{/if}
  <span class="no">not healthy? back</span>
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
    font-size: var(--t-cap);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    color: var(--mute);
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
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
    color: var(--mute);
  }
  .nd::before {
    content: "";
    position: absolute;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--tint2);
  }
  .nd.did {
    color: var(--ink);
  }
  .nd.bad {
    background: var(--warn);
    box-shadow: 0 0 22px color-mix(in oklch, var(--warn) 45%, transparent);
    color: #000;
  }
  .end {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--mute);
  }
  .no {
    position: absolute;
    left: 40%;
    top: 0;
    padding: 0 10px;
    transform: translateX(-50%);
    background: var(--under, var(--surface));
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .who {
    position: absolute;
    left: calc(10% + var(--pos) * 20%);
    top: 42px;
    transform: translateX(-50%);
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
