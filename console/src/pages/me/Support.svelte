<script lang="ts">
  // Support from outside (E-392), one click deeper from Settings: their
  // accounts stay locked until an admin lets one in, at a level and for a
  // while; every call they make, reads too, is in the action record.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";

  let { admin }: { admin: boolean } = $props();

  type Account = components["schemas"]["SupportAccount"];
  type Level = "look" | "fix";
  const LEVELS: [Level, string][] = [
    ["look", "Look only"],
    ["fix", "Look and fix"],
  ];
  const levelHint: Record<Level, string> = { look: "Sees what a viewer sees, and the apps' logs and events.", fix: "Also restarts, backs up and restores apps. Never changes people, rights or settings." };
  const FOR: [number, string][] = [
    [60, "1 hour"],
    [240, "4 hours"],
    [480, "8 hours"],
    [1440, "1 day"],
    [4320, "3 days"],
  ];

  let support = $state<Account[] | null>(null);
  let failed = $state<unknown>(null);
  let said = $state<{ text: string; bad?: boolean } | null>(null);
  let actFailed = $state<unknown>(null);
  let form = $state<{ account: string; name: string; reason: string; level: Level; minutes: number } | null>(null);
  let busy = $state(false);
  const until = (iso?: string) => (iso ? new Date(iso).toLocaleString("en-GB", { weekday: "short", hour: "2-digit", minute: "2-digit" }) : "");
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";

  async function load() {
    try {
      support = must(await api.GET("/v0/support"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
  });

  function letIn(a: Account) {
    said = null;
    actFailed = null;
    form = { account: a.username, name: a.name || a.username, reason: a.open ? (a.reason ?? "") : "", level: a.level ?? "look", minutes: 240 };
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form || busy) return;
    const f = form;
    busy = true;
    said = null;
    actFailed = null;
    try {
      const a = must(await api.POST("/v0/support", { body: { account: f.account, reason: f.reason.trim(), level: f.level, minutes: f.minutes } }));
      // Only an agent's call is a proposal (202).
      if (!("username" in a)) throw new Error("the grant answered with a proposal");
      // The invite's outcome, first letter up: "an invite went to ..." or why none did.
      const invite = a.invite ? ` ${a.invite.charAt(0).toUpperCase()}${a.invite.slice(1)}.` : "";
      said = { text: `${a.name || a.username} is in until ${until(a.until)}, then locked again by itself.${invite}`, bad: !!a.invite && !a.invite.startsWith("an invite went") };
      form = null;
      await load();
    } catch (err) {
      actFailed = err;
    } finally {
      busy = false;
    }
  }
  async function end(a: Account) {
    if (busy) return;
    busy = true;
    said = null;
    actFailed = null;
    try {
      must(await api.POST("/v0/support/{name}/end", { params: { path: { name: a.username } } }));
      said = { text: `${a.name || a.username} is locked again and signed out.` };
      await load();
    } catch (err) {
      actFailed = err;
    } finally {
      busy = false;
    }
  }
</script>

<p class="says">People who help you from outside get in only when you let them, and only for a while. Everything they do is in the audit log.</p>
{#if said}<p class="said" class:bad={said.bad} role="status"><Icon name={said.bad ? "warn" : "check"} size={14} />{said.text}</p>{/if}
{#if failed}<Failure error={failed} doing="reading the support accounts" onretry={load} />{/if}
{#if actFailed && !form}<Failure error={actFailed} doing="changing support's access" />{/if}

{#if support}
  {#each support as a (a.username)}
    {#if form?.account === a.username}
      <form class="ed" onsubmit={save}>
        <div class="who"><span class="fa on">{initials(form.name)}</span><b>Let {form.name} in</b></div>
        {#if actFailed}<Failure error={actFailed} doing="letting {form.name} in" />{/if}
        <label>What should they look at?<textarea bind:value={form.reason} rows="2" required placeholder="The wiki is slow since Monday"></textarea></label>
        <div class="pick"><span class="cap2">What they may do</span><Seg label="What they may do" options={LEVELS} bind:value={form.level} /><small>{levelHint[form.level]}</small></div>
        <label>For how long<select bind:value={form.minutes}>{#each FOR as [m, text] (m)}<option value={m}>{text}</option>{/each}</select><small>Then they are locked again by themselves.</small></label>
        <div class="pact">
          <button class="b p" disabled={busy || !form.reason.trim()}>Let in</button>
          <button type="button" class="b" disabled={busy} onclick={() => ((form = null), (actFailed = null))}>Cancel</button>
        </div>
      </form>
    {:else}
      <Row title={a.name || a.username} note={a.open ? `${a.level === "fix" ? "Looks and fixes" : "Looks"} until ${until(a.until)}: ${a.reason}, let in by ${a.by}` : "Locked: signs in nowhere"}>
        {#snippet lead()}<span class="fa" class:on={a.open}>{#if a.open}<Icon name="key" size={14} />{:else}<Icon name="lock" size={14} />{/if}</span>{/snippet}
        {#snippet trail()}
          {#if admin}
            {#if a.open}<button class="b" disabled={busy} onclick={() => end(a)}>End now</button>{/if}
            <button class="b" disabled={busy} onclick={() => letIn(a)}>{a.open ? "Change" : "Let in"}</button>
          {/if}
        {/snippet}
      </Row>
    {/if}
  {:else}
    <p class="none">No one supports you from outside yet. Add the person under Team and put them in the group cell-support: they stay locked until you let them in here.</p>
  {/each}
{/if}

<style>
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .said.bad {
    color: var(--bad);
  }
  .none {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--mute);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .fa.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ed {
    display: grid;
    gap: 12px;
    padding: var(--s4);
    margin: 4px 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .ed label,
  .pick {
    display: grid;
    gap: 4px;
    color: var(--mute);
    justify-items: start;
  }
  .ed label {
    justify-items: stretch;
  }
  .ed small {
    font-size: var(--t-cap);
  }
  .ed textarea,
  .ed select {
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
  }
  .ed select {
    height: 36px;
    padding: 0 12px;
    justify-self: start;
  }
  .ed textarea {
    resize: vertical;
    line-height: 1.4;
  }
  .ed .pact {
    margin-top: 0;
  }
  .ed :global(.seg2) {
    background: var(--surface);
  }
</style>
