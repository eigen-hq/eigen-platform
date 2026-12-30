<script lang="ts">
  // What a check at someone else does to a mail (E-1870), to be seen instead
  // of read: they ask who is there, the server says its name, and with the
  // wrong one the mail stops at the glass.
  import { mark } from "../../lib/logos";
  import Icon from "@cell/ui/Icon.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import { at, UP, wayAt } from "./wayplan";

  let { address, now, should, done, tries, label }: { /** The server's address. */ address: string; /** The name it answers with now. */ now: string; should: string; done: boolean; /** How often it was looked at. */ tries: number; label: string } = $props();

  let wide = $state(0);
  const l = $derived(wide ? wayAt(wide) : undefined);
  const scene = $derived(l && { l, open: done, tints: ["var(--app-mono)", "#ffffff"], tries });
  const tops = $derived(l ? [{ key: "from", size: l.tile, icon: "server" as const }, { key: "to", size: l.tile, mark: mark(["gmail"]), title: "Gmail", ink: "#ea4335" }] : []);
  // Too long for a phone, it is cut in its middle: its end says whose name it is.
  const name = $derived(done ? should : now), cut = $derived(name.split(".").slice(-2).join(".").length);
  const px = ([x, y]: [number, number]) => `left:${x.toFixed(1)}px;top:${y.toFixed(1)}px`;
</script>

<div class="pic" bind:clientWidth={wide} style:height="{l?.high ?? 300}px" class:done>
  {#if l && scene}
    <Diorama {label} high={l.high} data={scene} kind="way" {tops} firm lift={0} />
    <div class="says ask" style={px(at(l, wide, l.to - l.a / 2, UP * l.k, -l.deep / 2))} aria-hidden="true"><span>Who is {address}?</span></div>
    {#key done}<div class="says me" style={px(at(l, wide, l.from + l.a * 0.42, 0, l.b / 2))} aria-hidden="true"><span>{#if name}<b><i>{name.slice(0, -cut)}</i>{name.slice(-cut)}</b>{:else}<b>Nobody knows</b>{/if}{#if done}<Icon name="check" size={13} />{/if}</span></div>{/key}
  {/if}
</div>

<style>
  .pic {
    position: relative;
    margin: calc(-1 * var(--s3)) 0 0;
  }
  .says {
    position: absolute;
    font-size: var(--t-sm);
    line-height: 1.3;
    pointer-events: none;
  }
  .says span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 7px 12px;
    border-radius: 14px;
    background: var(--raised);
    color: var(--t2);
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.1), 0 6px 18px rgb(0 0 0 / 0.08);
    white-space: nowrap;
  }
  .ask {
    translate: calc(-100% - 26px) -96%;
    animation: pop 0.45s 0.7s var(--ease) both;
  }
  .ask span {
    border-bottom-right-radius: 4px;
  }
  .me {
    max-width: 62%;
    translate: 0 -30%;
    animation: pop 0.45s 1.1s var(--ease) both;
  }
  .me span {
    max-width: 100%;
    border-top-left-radius: 4px;
    color: var(--warn-ink);
  }
  .me b {
    display: flex;
    min-width: 0;
    font-weight: 600;
  }
  .me i {
    overflow: hidden;
    font-style: normal;
    text-overflow: ellipsis;
  }
  .done .me span {
    color: var(--ok-ink, var(--ink));
  }
  .done .me {
    animation-delay: 0s;
  }
  @keyframes pop {
    from {
      opacity: 0;
      scale: 0.86;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .says {
      animation: none;
    }
  }
</style>
