<script lang="ts">
  // How a call reaches an app (E-587): the callers, the call server the cell
  // runs for it, and the app that decides who joins. Light runs where they
  // get through; a still line is a way they do not get through yet.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Wires from "./Wires.svelte";

  let {
    callers,
    through,
    server,
    app,
    to,
    label,
  }: {
    /** Where callers come from, in a few words. */
    callers: string;
    /** The way from the callers, and whether they get through. */
    through: { text: string; ok: boolean };
    server: { title: string; note: string; mark?: Mark; ready: boolean };
    app: { title: string; mark?: Mark };
    /** What goes between the call server and the app. */
    to: string;
    label: string;
  } = $props();
</script>

<div class="cp" role="img" aria-label={label}>
  <Wires wires={[{ from: "callers", to: "server", state: through.ok ? "works" : "rest", both: true, dashed: !through.ok }, { from: "server", to: "app", state: server.ready ? "works" : "rest", both: true }]} />
  <span class="n" data-at="callers"><span class="mt neu"><Icon name="team" /></span><b>Callers</b><small>{callers}</small></span>
  <span class="l"><small>{through.text}</small></span>
  <span class="n hub" class:wait={!server.ready} data-at="server"><AppIcon title={server.title} mark={server.mark} size={32} /><b>{server.title}</b><small>{server.note}</small></span>
  <span class="l"><small>{to}</small></span>
  <span class="n" data-at="app"><AppIcon title={app.title} mark={app.mark} size={32} /><b>{app.title}</b><small>decides who joins</small></span>
</div>

<style>
  .cp {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(40px, 1fr) auto minmax(40px, 1fr) auto;
    align-items: center;
    gap: 8px;
    margin: var(--s3) 0;
  }
  .n {
    display: grid;
    justify-items: center;
    gap: 2px;
    text-align: center;
    font-size: var(--t-sm);
    min-width: 0;
  }
  .n .mt {
    width: 32px;
    height: 32px;
  }
  .n small,
  .l small {
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.3;
  }
  .hub {
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .hub.wait {
    box-shadow: inset 0 0 0 1px var(--warn);
  }
  .l {
    position: relative;
    display: grid;
    place-items: center;
    height: 36px;
    text-align: center;
  }
  .l small {
    position: relative;
    padding: 0 6px;
    transform: translateY(-16px);
  }
  @container sheet (max-width: 520px) {
    .cp {
      grid-template-columns: minmax(0, 1fr);
    }
    .l {
      justify-items: start;
      height: 36px;
      padding-left: calc(50% + 10px);
    }
    .l small {
      transform: none;
    }
  }
</style>
