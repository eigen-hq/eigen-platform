<script lang="ts">
  // One agent in a drawer (E-201): its model, its added instructions,
  // how many tasks it works on at once and which of its changes wait for
  // a person where they would apply themselves (E-205), and the kinds of
  // task and tools taken from it (E-224). A model counts from its next
  // call, the rest from its next task.
  import { fastModel } from "../lib/aimodels";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { rightDoes } from "../lib/rights";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";

  type Agent = components["schemas"]["Agent"];
  let { agent, title, appTitle, onclose, onsaved }: { agent: Agent; title: string; appTitle: (app: string) => string; onclose: () => void; onsaved: (a: Agent) => void } = $props();

  const MAX = 8192;
  const values = (a: Agent) => ({
    model: a.model ?? "",
    instructions: a.instructions,
    maxTasks: a.maxTasks ?? 3,
    askUpdate: !!a.askFirst?.includes("update"),
    askRestart: !!a.askFirst?.includes("restart"),
    withoutKinds: [...(a.withoutKinds ?? [])].sort(),
    // A tool a release dropped shows no switch but stays switched off.
    withoutTools: [...(a.withoutTools ?? [])].sort(),
  });
  const same = (x: string[], y: string[]) => x.join() === [...y].sort().join();
  // now with only what this drawer switched: on taken out, off added.
  const over = (now: string[] | undefined, was: string[], is: string[]) => [
    ...new Set([...(now ?? []).filter((x) => !was.includes(x) || is.includes(x)), ...is.filter((x) => !was.includes(x))]),
  ];
  const toggle = (list: string[], v: string, on: boolean) => (on ? list.filter((x) => x !== v) : [...list, v]);
  // listApps reads as "list apps", listMCPTools as "list mcp tools".
  const words = (id: string) => id.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase();
  const KINDS: Record<string, string> = { diagnose: "Diagnose problems", package: "Package apps", ask: "Answer questions", request: "Prepare what staff ask for", alert: "Sort out what apps did" };
  type Kind = "update" | "restart";
  const asks = (f: { askUpdate: boolean; askRestart: boolean }): Kind[] => [...(f.askUpdate ? (["update"] as const) : []), ...(f.askRestart ? (["restart"] as const) : [])];
  // A save sends what changed since the drawer opened or last saved, not
  // since the roster last refreshed: another admin's change stays.
  // svelte-ignore state_referenced_locally
  let base = $state(values(agent));
  // svelte-ignore state_referenced_locally
  let form = $state(values(agent));
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  let busy = $state(false);
  // The cell's usual and fast model (E-485), by what answers each now; any
  // other is typed: a price list holds retired ones too.
  let models = $state<components["schemas"]["Models"] | null>(null);
  $effect(() => {
    api
      .GET("/v0/models")
      .then((m) => (models = must(m)))
      .catch(() => {}); // Only the hint.
  });
  const LEVELS = ["", "fast"];
  // svelte-ignore state_referenced_locally
  let other = $state(!LEVELS.includes(agent.model ?? ""));
  function pickModel(v: string) {
    other = v === "other";
    form.model = other ? (LEVELS.includes(base.model) ? "" : base.model) : v;
  }

  const body = $derived({
    ...(form.model.trim() !== base.model && { model: form.model.trim() }),
    ...(form.instructions !== base.instructions && { instructions: form.instructions }),
    ...(form.maxTasks !== base.maxTasks && { maxTasks: form.maxTasks }),
    ...((form.askUpdate !== base.askUpdate || form.askRestart !== base.askRestart) && { askFirst: asks(form) }),
    ...(!same(base.withoutKinds, form.withoutKinds) && { withoutKinds: form.withoutKinds as components["schemas"]["Task"]["kind"][] }),
    ...(!same(base.withoutTools, form.withoutTools) && { withoutTools: form.withoutTools }),
  });
  const changed = $derived(Object.keys(body).length > 0);

  // What it was given for good when it asked (E-462): taken back at once,
  // apart from the form.
  // svelte-ignore state_referenced_locally
  let rights = $state(agent.rights ?? []);
  async function takeBack(r: { tool: string; app: string }) {
    busy = true;
    note = null;
    try {
      const a = must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent.name, tool: r.tool }, query: r.app ? { app: r.app } : {} } }));
      rights = a.rights ?? [];
      note = { text: `Taken back: ${rightDoes(r, appTitle)}. Its next call is refused, also in a running task.` };
      onsaved(a);
    } catch (err) {
      note = { text: err instanceof Error ? err.message : String(err), bad: true };
    } finally {
      busy = false;
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    note = null;
    try {
      // The lists go whole: what this drawer switched, laid over what the
      // cell holds now, so another admin's switch since stays.
      const send: typeof body & { version?: string } = { ...body };
      if (send.withoutKinds || send.withoutTools) {
        const now = must(await api.GET("/v0/agents")).find((x) => x.name === agent.name);
        if (send.withoutKinds) send.withoutKinds = over(now?.withoutKinds, base.withoutKinds, form.withoutKinds) as typeof send.withoutKinds;
        if (send.withoutTools) send.withoutTools = over(now?.withoutTools, base.withoutTools, form.withoutTools);
        send.version = now?.version;
      }
      const a = must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: agent.name } }, body: send }));
      note = { text: "Saved. A kind or tool switched off is refused from its next call, also in a running task. The agent is offered its tools anew from its next task, a model counts from its next model call, the rest from its next task." };
      base = values(a);
      form = values(a);
      onsaved(a);
    } catch (err) {
      note = { text: err instanceof Error ? err.message : String(err), bad: true };
    } finally {
      busy = false;
    }
  }
</script>

<Drawer title="Edit {title}" subtitle="Its model, what it is told, what it does and how much at once." {onclose}>
  <form class="form" onsubmit={save}>
    {#if note}<p class="note" class:fail={note.bad} role="status">{note.text}</p>{/if}
    <label class="field">Model
      <select value={other ? "other" : form.model} onchange={(e) => pickModel(e.currentTarget.value)} disabled={busy}>
        <option value="">Usual: thinks things through{models?.model ? ` (${models.model})` : ""}</option>
        <option value="fast">Fast: short, simple work, cheaper{models?.model ? ` (${fastModel(models)})` : ""}</option>
        <option value="other">Another model</option>
      </select>
      <small>{other ? "It stays on this one when the cell changes its provider." : "Both follow the cell's providers, set under Organization, Models."}</small>
    </label>
    {#if other}
      <label class="field">Its name
        <input class="mono" bind:value={form.model} required maxlength="128" pattern="[A-Za-z0-9._:\/@\-]+" placeholder="anthropic/claude-sonnet-5-5" disabled={busy} />
        <small>A provider's model as provider/model, or a model the cell runs (cell- and its name); while a budget is set, it needs a price under Organization, Budget.</small>
      </label>
    {/if}
    <label class="field">Instructions
      <textarea bind:value={form.instructions} maxlength={MAX} rows="6" placeholder="Added to what it is told for every task: e.g. Answer in German; restarts only after 18:00." disabled={busy}></textarea>
      <small>{form.instructions.length} of {MAX} characters</small>
    </label>
    <label class="field">Tasks at once
      <input type="number" bind:value={form.maxTasks} min="1" max="20" required disabled={busy} />
      <small>1 to 20. More runs work in parallel and spends faster.</small>
    </label>
    <fieldset class="field asks">
      <legend>Ask first</legend>
      <label><input type="checkbox" bind:checked={form.askUpdate} disabled={busy} /> Updates</label>
      <label><input type="checkbox" bind:checked={form.askRestart} disabled={busy} /> Restarts</label>
      <small>What the cell can undo applies itself when an admin or the cell asked for the task: restarts, resources, safe settings, a new version of an app without data. Ticked, it waits for a person. A new version of an app with data, access, removals and restores always wait.</small>
    </fieldset>
    <fieldset class="field asks">
      <legend>Takes</legend>
      {#each agent.kinds as k (k)}
        <label><input type="checkbox" checked={!form.withoutKinds.includes(k)} onchange={(e) => (form.withoutKinds = toggle(form.withoutKinds, k, e.currentTarget.checked))} disabled={busy} /> {KINDS[k] ?? k}</label>
      {/each}
      <small>Unticked, it takes no new task of that kind: one addressed to it is refused, others go to another agent that takes them, or wait.</small>
    </fieldset>
    {#if rights.length}
      <fieldset class="field asks">
        <legend>Given when it asked</legend>
        <ul class="rights">
          {#each rights as r (`${r.tool}/${r.app}`)}
            <li><span><strong>{rightDoes(r, appTitle)}</strong><small>{r.app ? "Given" : "In tasks about the whole cell, given"} by {r.by} {ago(r.at)}</small></span><Button kind="outline" size="sm" disabled={busy} onclick={() => takeBack(r)}>Take back</Button></li>
          {/each}
        </ul>
        <small>Rights an admin gave it for good, past its tools below and the app of its task. With one about an app it also reads that app.</small>
      </fieldset>
    {/if}
    {#if agent.allTools?.length}
      <fieldset class="field asks">
        <legend>Tools <span class="count">{agent.allTools.length - form.withoutTools.filter((t) => agent.allTools?.includes(t)).length} of {agent.allTools.length} on</span></legend>
        <div class="tools">
          {#each agent.allTools as t (t)}
            <label class:off={form.withoutTools.includes(t)}><input type="checkbox" checked={!form.withoutTools.includes(t)} onchange={(e) => (form.withoutTools = toggle(form.withoutTools, t, e.currentTarget.checked))} disabled={busy} /> {words(t)}</label>
          {/each}
        </div>
        <small>Each tool is one call of the platform API. Unticked, the agent is not offered it and the API refuses it. A release keeps what you switched off.</small>
      </fieldset>
    {/if}
    <div class="buttons">
      <Button type="submit" disabled={!changed || busy}>{busy ? "Saving" : "Save"}</Button>
      <Button kind="plain" disabled={busy} onclick={onclose}>Close</Button>
    </div>
  </form>
</Drawer>

<style>
  .form {
    display: grid;
    gap: 16px;
  }
  .field small {
    color: var(--color-muted);
  }
  .asks {
    display: grid;
    gap: 6px;
    border: 0;
    margin: 0;
    padding: 0;
  }
  .asks label {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .count {
    color: var(--color-muted);
    font-weight: normal;
    margin-left: 6px;
  }
  .rights {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    border-block: 1px solid var(--color-line);
  }
  .rights li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 0;
  }
  .rights li + li {
    border-top: 1px solid var(--color-line);
  }
  .rights strong,
  .rights small {
    display: block;
  }
  .rights strong {
    font-weight: 500;
  }
  .tools {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 4px 12px;
    max-height: 260px;
    overflow: auto;
    margin: 6px 0;
  }
  .tools label {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .tools .off {
    color: var(--color-muted);
  }
  .field textarea {
    resize: vertical;
    font-family: inherit;
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  .note {
    margin: 0;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
</style>
