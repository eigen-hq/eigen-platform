<script lang="ts">
  // How a task of the guide stands in this cell, where the platform can
  // tell (E-409): an assistant signed in, a backup target set, how mail is
  // sent, the model providers, the machines, the people. Read with the
  // viewer's rights; what they may not read shows nothing.
  import { api, must } from "../lib/api/client";
  import { plural } from "../lib/text";
  import Tile from "../lib/ui/Tile.svelte";
  import type { IconName } from "../lib/ui/icons";

  let { slug, live = false }: { slug: string; live?: boolean } = $props();
  type State = { ok: boolean; icon: IconName; text: string; more?: string };
  let state = $state<State | null>(null);

  async function read(): Promise<State | null> {
    switch (slug) {
      case "assistant": {
        const n = must(await api.GET("/v0/me/assistants")).signedIn;
        return n ? { ok: true, icon: "check", text: `Connected: ${plural(n, "assistant", "assistants")} signed in with your account` } : { ok: false, icon: "spark", text: "No assistant signed in with your account yet", more: "It shows here as soon as one signs in." };
      }
      case "backups":
      case "restore": {
        const t = must(await api.GET("/v0/backup-target"));
        return t.configured ? { ok: true, icon: "check", text: `Backups go to ${t.where ?? t.bucket ?? t.host ?? "the backup target"}` } : { ok: false, icon: "alert", text: "No backup target yet: no app is backed up", more: "Set one up first." };
      }
      case "mail":
      case "mailboxes":
      case "mail-domain": {
        const m = must(await api.GET("/v0/mail"));
        if (!m.configured) return { ok: false, icon: "mail", text: "The cell sends no mail yet", more: "Invites come back as links to hand over." };
        return { ok: true, icon: "check", text: m.own ? "The cell sends mail with its own mail server" : `The cell sends mail through ${m.host ?? "another mail server"}` };
      }
      case "models":
      case "cell-models":
      case "model-keys":
      case "budget": {
        const m = must(await api.GET("/v0/models"));
        const n = m.providers?.length ?? 0;
        return n ? { ok: true, icon: "check", text: `${plural(n, "model provider", "model providers")}, the first serves ${m.model ?? "the cell's model"}` } : { ok: false, icon: "alert", text: "No model provider yet: agent tasks wait" };
      }
      case "machines":
      case "placement": {
        const ns = must(await api.GET("/v0/nodes"));
        const ready = ns.filter((n) => n.ready).length;
        return { ok: ready === ns.length, icon: ready === ns.length ? "check" : "alert", text: `${plural(ns.length, "machine", "machines")}, ${ready === ns.length ? "all ready" : `${ready} ready`}` };
      }
      case "people":
      case "groups":
      case "roles": {
        const us = must(await api.GET("/v0/users"));
        return { ok: true, icon: "users", text: `${plural(us.length, "account", "accounts")} in the cell` };
      }
    }
    return null;
  }

  $effect(() => {
    void slug;
    let gone = false;
    const run = () =>
      read()
        .then((s) => !gone && (state = s))
        .catch(() => !gone && (state = null)); // not theirs to read: nothing to show
    run();
    // The assistant's state follows the person as they connect one.
    const t = live && slug === "assistant" ? setInterval(run, 4000) : undefined;
    return () => {
      gone = true;
      clearInterval(t);
    };
  });
</script>

{#if state}
  <div class="state" class:ok={state.ok} role="status">
    <Tile icon={state.icon} tone={state.ok ? "ok" : "neutral"} size={26} />
    <span><strong>{state.text}</strong>{#if state.more}<small>{state.more}</small>{/if}</span>
  </div>
{/if}

<style>
  .state {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .ok {
    background: var(--color-ok-tile);
    box-shadow: none;
  }
  span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  strong {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
</style>
