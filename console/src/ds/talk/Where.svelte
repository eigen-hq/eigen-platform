<script lang="ts">
  // What a conversation is about, how it stands and its number (E-790): the
  // context stands around the messages, never in them.
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { pathOf } from "../../lib/item";
  import { logoKeys, mark } from "../../lib/logos";
  import { needsYou } from "../../lib/rights";
  import { itemPath } from "../../lib/route";
  import { waitsFor } from "../../lib/task";
  import { ago } from "../../lib/time";
  import { ask } from "../../shell/ask.svelte";
  import { signOf } from "../../shell/nav";
  import { onlyOwn, running, type Followed } from "./follow.svelte";
  import TaskNumber from "./TaskNumber.svelte";

  let { f, small = false }: { f: Followed; /** One line, where the place itself says what it is about. */ small?: boolean } = $props();

  const t = $derived(f.t!);
  const app = $derived(f.apps.find((a) => a.name === t.app));
  const item = $derived(t.about && t.about.operation !== "getApp" ? { title: t.about.title, href: pathOf(t.about) } : undefined);
  const on = $derived(item ?? (t.app ? { title: f.title(t.app), href: app && itemPath("/apps", app.name) } : { title: "Your IT", href: undefined }));
  const waits = $derived(!t.replyClosed && ((t.phase === "WaitingForInput" && !f.toAgent) || needsYou(t)));
  const thinkless = $derived(t.phase === "Pending" && !ask.brain);
  const stands = $derived(
    t.waits ? waitsFor(t) : thinkless ? "Waits for an AI" : running(t) ? "At work" : waits ? "Waits for you" : t.stopped ? "Stopped" : t.phase === "Failed" ? "Could not finish" : `Answered ${ago(t.finishedAt ?? t.createdAt)}`,
  );
</script>

<div class="wh" class:small>
  {#if !small}
    {#if app && !item}<AppIcon title={f.title(app.name)} mark={mark(logoKeys(app))} size={32} />{:else}<span class="ic"><Icon name={item?.href ? signOf(item.href) : "home"} size={17} /></span>{/if}
    <b>{#if on.href}<a href={on.href}>{on.title}</a>{:else}{on.title}{/if}</b>
  {/if}
  <span class="meta"><span class="st" class:bad={waits} class:agentv={running(t) && !t.waits && !thinkless}>{stands}</span>{#if !onlyOwn()}<TaskNumber value={t.name} />{/if}</span>
</div>

<style>
  .wh {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 0 12px;
    align-items: center;
    min-width: 0;
  }
  .wh > :first-child:not(.meta) {
    grid-row: span 2;
  }
  .wh.small {
    grid-template-columns: minmax(0, 1fr);
  }
  .ic {
    width: 32px;
    height: 32px;
    border-radius: 9px;
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  b a:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .meta {
    display: flex;
    gap: 10px;
    min-width: 0;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .st {
    flex: none;
  }
  .st.bad {
    color: var(--bad);
    font-weight: 600;
  }
</style>
