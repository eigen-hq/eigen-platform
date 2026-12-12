<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  let { admin }: { admin: boolean } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // Support from outside (E-392): their accounts stay locked until an admin
  // lets one in, at a level and for a while; every call they make, reads
  // too, is in the action record.
  type SupportAccount = components["schemas"]["SupportAccount"];
  const SUPPORT_LEVELS = [
    ["look", "Look only"],
    ["fix", "Look and fix"],
  ] as const satisfies readonly (readonly ["look" | "fix", string])[];
  const supportLevelHint = { look: "Sees what a viewer sees, and the apps' logs and events.", fix: "Also restarts, backs up and restores apps. Never changes people, rights or settings." };
  const SUPPORT_FOR = [
    [60, "1 hour"],
    [240, "4 hours"],
    [480, "8 hours"],
    [1440, "1 day"],
    [4320, "3 days"],
  ] as const;
  let support = $state<SupportAccount[] | null>(null);
  let supportFailed = $state("");
  let supportNote = $state<{ text: string; bad?: boolean } | null>(null);
  let supportForm = $state<{ account: string; name: string; reason: string; level: "look" | "fix"; minutes: number } | null>(null);
  let supportBusy = $state(false);
  const until = (iso?: string) => (iso ? new Date(iso).toLocaleString("en", { weekday: "short", hour: "2-digit", minute: "2-digit" }) : "");
  async function loadSupport() {
    try {
      support = must(await api.GET("/v0/support"));
      supportFailed = "";
    } catch (e) {
      supportFailed = msg(e);
    }
  }
  function letIn(a: SupportAccount) {
    supportNote = null;
    supportForm = { account: a.username, name: a.name || a.username, reason: a.open ? (a.reason ?? "") : "", level: a.level ?? "look", minutes: 240 };
  }
  async function saveLetIn(e: SubmitEvent) {
    e.preventDefault();
    if (!supportForm || supportBusy) return;
    const f = supportForm;
    supportBusy = true;
    supportNote = null;
    try {
      const a = must(await api.POST("/v0/support", { body: { account: f.account, reason: f.reason.trim(), level: f.level, minutes: f.minutes } }));
      // Only an agent's call is a proposal (202).
      if (!("username" in a)) throw new Error("the grant answered with a proposal");
      // The invite's outcome, first letter up: "an invite went to ..." or why none did.
      const invite = a.invite ? ` ${a.invite.charAt(0).toUpperCase()}${a.invite.slice(1)}.` : "";
      supportNote = { text: `${a.name || a.username} is in until ${until(a.until)}, then locked again by itself.${invite}`, bad: !!a.invite && !a.invite.startsWith("an invite went") };
      supportForm = null;
      await loadSupport();
    } catch (err) {
      supportNote = { text: msg(err), bad: true };
    } finally {
      supportBusy = false;
    }
  }
  async function endSupportNow(a: SupportAccount) {
    if (supportBusy) return;
    supportBusy = true;
    supportNote = null;
    try {
      must(await api.POST("/v0/support/{name}/end", { params: { path: { name: a.username } } }));
      supportNote = { text: `${a.name || a.username} is locked again and signed out.` };
      await loadSupport();
    } catch (err) {
      supportNote = { text: msg(err), bad: true };
    } finally {
      supportBusy = false;
    }
  }

  $effect(() => {
    loadSupport();
  });
</script>

<section class="sec" aria-labelledby="h-support">
  <div class="sec-head">
    <h2 id="h-support">Support from outside</h2>
    <span>people who help you from outside get in only when you let them, and only for a while</span>
    <span class="end"><GuideHelp slug="support" here="/organization" {admin} /></span>
  </div>
  {#if supportNote && !supportForm}<p class="note" class:fail={supportNote.bad} role="status">{supportNote.text}</p>{/if}
  {#if supportFailed}<p class="fail" role="alert">{supportFailed}</p>{/if}
  {#if support}
    <ul class="list">
      {#each support as a (a.username)}
        <li>
          <div class="person row">
            <Tile icon={a.open ? "key" : "lock"} size={30} />
            <span class="who"><strong>{a.name || a.username}</strong><small>{a.open ? `${a.reason} · let in by ${a.by}` : "Locked: signs in nowhere"}</small></span>
            <span class="in">
              {#if a.open}<Tag tone="warn">{a.level === "fix" ? "Looks and fixes" : "Looks"} until {until(a.until)}</Tag>{:else}<Tag>Locked</Tag>{/if}
            </span>
            <span class="acts">
              {#if admin}
                {#if a.open}<Button kind="warn" size="sm" disabled={supportBusy} onclick={() => endSupportNow(a)}>End now</Button>{/if}
                <Button kind="plain" size="sm" onclick={() => letIn(a)}>{a.open ? "Change" : "Let in"}</Button>
              {/if}
            </span>
          </div>
        </li>
      {:else}
        <li class="empty">No one supports you from outside yet. Add the person as a person, then put them in the group cell-support: they stay locked until you let them in here, and everything they do is in the audit log.</li>
      {/each}
    </ul>
  {/if}
</section>

{#if supportForm}
  <Drawer title={`Let ${supportForm.name} in`} subtitle="They get in until the time is up, then they are locked again by themselves. Everything they do is in the audit log." onclose={() => (supportForm = null)}>
    <form class="form" onsubmit={saveLetIn}>
      {#if supportNote?.bad}<p class="fail" role="alert">{supportNote.text}</p>{/if}
      <label class="field">What should they look at?<textarea bind:value={supportForm.reason} rows="3" required placeholder="e.g. the wiki is slow since Monday"></textarea></label>
      <div class="field">What they may do<span><Segmented label="What they may do" options={SUPPORT_LEVELS} bind:value={supportForm.level} /></span><small>{supportLevelHint[supportForm.level]}</small></div>
      <label class="field">For how long<select bind:value={supportForm.minutes}>{#each SUPPORT_FOR as [m, text] (m)}<option value={m}>{text}</option>{/each}</select></label>
      <div class="buttons"><Button type="submit" disabled={supportBusy || !supportForm.reason.trim()}>Let in</Button><Button kind="plain" onclick={() => (supportForm = null)}>Cancel</Button></div>
    </form>
  </Drawer>
{/if}

<style>
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .person {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .in {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .in {
    flex: 0 1 auto;
    justify-content: flex-end;
  }
  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .field small {
    color: var(--color-muted);
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  @media (max-width: 860px) {
    .person {
      flex-wrap: wrap;
    }
    .in {
      justify-content: flex-start;
    }
    .acts {
      flex-basis: 100%;
      flex-wrap: wrap;
      margin-left: 30px;
    }
  }
  /* Phones: the name takes its own line, chips and actions go below it. */
  @media (max-width: 720px) {
    .person {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 8px 12px;
    }
    .person > :global(:first-child) {
      grid-column: 1;
      grid-row: 1;
    }
    .who {
      grid-column: 2;
      grid-row: 1;
      align-self: center;
    }
    .in,
    .acts {
      grid-column: 2;
      justify-content: flex-start;
      margin-left: 0;
    }
    .acts {
      grid-column: 1 / -1;
      flex-wrap: wrap;
      gap: 4px 2px;
      margin-left: -10px;
    }
    .acts :global(button),
    .acts :global(a) {
      min-height: 32px;
    }
    .buttons {
      flex-wrap: wrap;
    }
  }
</style>
