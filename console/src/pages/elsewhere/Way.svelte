<script lang="ts" module>
  /** The steps with a picture: what is on its way there and where it stops. */
  export const PICTURED = ["address", "reverse-dns", "mail-port", "ports", "backup-storage", "backup-server", "mailbox"];
</script>

<script lang="ts">
  // What one entry at another company changes (E-1880), to be seen instead
  // of read. Reverse DNS: they ask who is there, and with the wrong name the
  // mail stops at the glass. The domain: the browser asks where it is, and
  // the way ends. Port 25: the mail does not leave.
  import type { Step } from "../../lib/elsewhere";
  import { mark } from "../../lib/logos";
  import Icon from "@cell/ui/Icon.svelte";
  import Diorama, { type Top } from "../../ds/viz/Diorama.svelte";
  import { at, BOX, MAIL, PAGE, UP, wayAt } from "./wayplan";

  let { s, done, tries }: { s: Step; done: boolean; /** How often it was looked at. */ tries: number } = $props();

  let wide = $state(0);
  const l = $derived(wide ? wayAt(wide) : undefined);
  const web = $derived(s.step === "address"), port = $derived(s.step === "mail-port"), wall = $derived(s.step === "ports"), box = $derived(s.step.startsWith("backup-"));
  // Where only using it shows how it stands, the picture shows what it is for.
  const open = $derived(done || (!s.state && !wall));
  const scene = $derived(l && { l, open, what: web || wall ? PAGE : box ? BOX : MAIL, gap: web || !(s.state || wall), tints: web || wall ? ["#ffffff", "var(--app-mono)"] : ["var(--app-mono)", s.step === "reverse-dns" ? "#ffffff" : "#2f7fe0"], tries });
  const server = { icon: "server" as const };
  const tops = $derived.by((): Top[] => {
    if (!l) return [];
    const [from, to]: Partial<Top>[] = web || wall ? [{ icon: "globe", ink: "#2f7fe0" }, server] : [server, box ? { icon: "db" } : s.step !== "reverse-dns" ? { icon: "mail" } : { mark: mark(["gmail"]), title: "Gmail", ink: "#ea4335" }];
    return [{ key: "from", size: l.tile, ...from }, { key: "to", size: l.tile, ...to }];
  });
  // Too long for a phone, it is cut in its middle: its end says whose name it is.
  const name = $derived((done ? s.asks?.should : s.asks?.now?.join(", ")) ?? ""), cut = $derived(/^[\d.:]+$/.test(name) ? name.length : name.split(".").slice(-2).join(".").length);
  const px = ([x, y]: [number, number]) => `left:${x.toFixed(1)}px;top:${y.toFixed(1)}px`;
</script>

<div class="pic" bind:clientWidth={wide} style:height="{l?.high ?? 300}px" class:done class:web>
  {#if l && scene}
    <Diorama label={s.says ?? s.why} high={l.high} data={scene} kind="way" {tops} firm lift={0} />
    {#if port}{#key done}<div class="says ask" class:shut={!done && s.state !== "unknown"} style={px(at(l, wide, l.to - l.a / 2, UP * l.k, -l.deep / 2))} aria-hidden="true"><span>{#if done}Port 25 is open<Icon name="check" size={13} />{:else if s.state === "unknown"}Is port 25 open?{:else}Port 25 is closed{/if}</span></div>{/key}
    {:else if !s.state}<div class="says ask" style={px(at(l, wide, l.to - l.a / 2, UP * l.k, -l.deep / 2))} aria-hidden="true"><span>{#if wall}Firewall{:else if box}Away from your server{:else}Your mailbox{/if}</span></div>
    {:else if s.asks}
      <div class="says ask" style={px(web ? [at(l, wide, l.from, 0, -l.b / 2)[0], l.high * 0.13] : at(l, wide, l.to - l.a / 2, UP * l.k, -l.deep / 2))} aria-hidden="true"><span>{s.asks.question}</span></div>
      {#key done}<div class="says me" style={px(at(l, wide, web ? l.to - l.a * 0.6 : l.from + l.a * 0.42, 0, web ? l.deep * 0.72 : l.b / 2))} aria-hidden="true"><span>{#if name}<b><i>{name.slice(0, -cut)}</i>{name.slice(-cut)}</b>{:else}<b>Nobody knows</b>{/if}{#if done}<Icon name="check" size={13} />{/if}</span></div>{/key}
    {/if}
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
  .web .ask {
    translate: -30% 0;
  }
  .web .ask span {
    border-radius: 14px 14px 14px 4px;
  }
  .shut span {
    color: var(--warn-ink);
    font-weight: 600;
  }
  .web .me {
    translate: -50% 0;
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
