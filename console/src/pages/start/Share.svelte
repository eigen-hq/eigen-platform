<script lang="ts">
  // Share an entry of the knowledge or change one's own (E-147): a text, a
  // link or both, who reads it, and the day to look at it again. A sheet
  // over Knowledge, its fields as the design's forms are.
  import { untrack } from "svelte";
  import { api, must, type Caller } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { asStored, bytes, storedBody, trimSpace, utf8 } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { boxOf, keep, recall } from "../../lib/draft";
  import { groupName } from "../../lib/groupname";
  import Sheet from "../../ds/Sheet.svelte";

  type Entry = components["schemas"]["ContextEntry"];
  type App = components["schemas"]["App"];
  // updatedAt: the version a change starts from, so a stale one is refused.
  type Form = { id: string; title: string; body: string; ref: string; app: string; readers: string[]; reviewBy: string; updatedAt: string };
  // The component is there while the form is open; entry is what it changes.
  let { me, apps, appsFailed, entry, onclose, onsaved }: { me: Caller; apps: App[]; appsFailed: string; entry?: Entry; onclose: () => void; onsaved: (e: Entry) => void } = $props();

  const MAX = 20000; // bytes of a body, as the API allows
  const e0 = untrack(() => entry);
  let busy = $state(false);
  let actFailed = $state<unknown>(null);
  // Single people, by username, comma separated; those the entry was
  // shared with stay the accounts read (E-161).
  const known: Record<string, string> = e0?.names ?? {};
  const start: { form: Form; people: string } = {
    form: e0
      ? { id: e0.id, title: e0.title, body: e0.body ?? "", ref: e0.ref ?? "", app: e0.app ?? "", readers: [...e0.readers], reviewBy: e0.reviewBy ?? "", updatedAt: e0.updatedAt }
      : { id: "", title: "", body: "", ref: "", app: "", readers: ["*"], reviewBy: "", updatedAt: "" },
    people: (e0?.readers ?? []).filter((r) => known[r]).map((r) => known[r]).join(", "),
  };
  // What someone wrote stays until it is shared or closed, also when the page loads again (E-1056).
  const key = untrack(() => boxOf(me.username, "share", e0?.id ?? "")), kept = recall(key), untouched = JSON.stringify(start);
  const { form: from, people: names } = kept ? (JSON.parse(kept) as typeof start) : start;
  const form = $state<Form>(from);
  let people = $state(names);
  $effect(() => {
    const now = JSON.stringify({ form, people });
    keep(key, now === untouched ? "" : now);
  });
  // Groups to share with are the person's own, and those the entry was
  // shared with when opened, so one unchecked can be checked again.
  const groups = $derived([...new Set([...me.groups, ...(e0?.readers ?? []).filter((r) => r.startsWith("group:")).map((r) => r.slice(6))])]);
  // Everyone and groups exclude each other: picking a group narrows who reads it.
  const pick = (r: string, on: boolean) => {
    form.readers = !on ? form.readers.filter((x) => x !== r) : r === "*" ? ["*"] : [...form.readers.filter((x) => x !== "*"), r];
  };
  const size = $derived(bytes(storedBody(form.body)));
  // Characters, as the API counts them: code points, not UTF-16 units.
  const titleLength = $derived([...trimSpace(form.title)].length);
  const refBytes = $derived(bytes(trimSpace(form.ref)));
  const title = (app: string) => apps.find((a) => a.name === app)?.title ?? app;
  const close = () => {
    if (busy) return;
    keep(key, "");
    onclose();
  };
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    const { id, updatedAt, ...body } = asStored(form);
    // Everyone includes them.
    const named = body.readers.includes("*") ? [] : people.split(",").map((p) => p.trim()).filter(Boolean).map((p) => Object.keys(known).find((r) => known[r] === p) ?? `user:${p}`);
    body.readers = [...body.readers.filter((r) => !r.startsWith("user:")), ...named];
    busy = true;
    actFailed = null;
    try {
      const saved = must(id ? await api.PUT("/v0/context/{id}", { params: { path: { id } }, body: { ...body, updatedAt } }) : await api.POST("/v0/context", { body }));
      keep(key, "");
      onsaved(saved);
    } catch (err) {
      actFailed = err;
    } finally {
      busy = false;
    }
  }
  // A text file becomes the body; its name the title, if there is none.
  async function file(e: Event & { currentTarget: HTMLInputElement }) {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    if (!f) return;
    busy = true; // nothing is saved meanwhile
    try {
      const text = await utf8(f);
      // Counted as the API stores it: a trailing newline does not count.
      if (bytes(storedBody(text)) > MAX) {
        actFailed = `${f.name} has more than ${MAX.toLocaleString("en")} bytes: put it where the team keeps documents and link it.`;
        return;
      }
      form.body = text;
      if (!form.title.trim()) form.title = f.name.replace(/\.(md|markdown|txt)$/i, "");
      actFailed = null;
    } catch (err) {
      actFailed = err;
    } finally {
      busy = false;
    }
  }
</script>

<Sheet title={form.id ? "Change what you shared" : "Share something"} icon="know" mid asks={false} onclose={close}>
  <p class="sh-p">A text, a link to where the rest lives, or both. You alone change or delete it.</p>
  <form class="frm" onsubmit={save}>
    <fieldset disabled={busy}>
      {#if actFailed}<Failure error={actFailed} doing={form.id ? "saving the change to what you shared" : "sharing it"} />{/if}
      <label>Title
        <input bind:value={form.title} required placeholder="e.g. How we restore a deleted file" />
        {#if titleLength > 200}<small class="bad">At most 200 characters; this has {titleLength}.</small>{/if}
      </label>
      <label>About
        <select bind:value={form.app}>
          <option value="">The whole cell</option>
          {#each apps as a (a.name)}<option value={a.name}>{a.title || a.name}</option>{/each}
          {#if form.app && !apps.some((a) => a.name === form.app)}<option value={form.app}>{title(form.app)}</option>{/if}
        </select>
        {#if appsFailed}<small>I could not list your apps just now. It works without one too.</small>{/if}
      </label>
      <div class="fl">
        <span class="lr"><label for="k-body">Text</label><label class="lk load"><input type="file" accept=".md,.markdown,.txt,text/plain,text/markdown" onchange={file} />Load a text file</label></span>
        <textarea id="k-body" bind:value={form.body} rows="9" placeholder="Steps, rules, the decision and why. Markdown stays as it is."></textarea>
        <small class:bad={size > MAX}>{size.toLocaleString("en")} of {MAX.toLocaleString("en")} bytes; link a longer document below</small>
      </div>
      <label>Link
        <input inputmode="url" bind:value={form.ref} placeholder="https://..." />
        {#if refBytes > 2048}<small class="bad">At most 2,048 bytes; this has {refBytes.toLocaleString("en")}.</small>{/if}
      </label>
      <label>Review by
        <input type="date" bind:value={form.reviewBy} />
        <small>Optional. From that day the entry shows as due for a look, to you and its readers.</small>
      </label>
      <fieldset>
        <legend>Who reads it besides you</legend>
        <label class="tick"><input type="checkbox" checked={form.readers.includes("*")} onchange={(e) => pick("*", e.currentTarget.checked)} />Everyone in the cell</label>
        {#each groups as g (g)}
          <label class="tick"><input type="checkbox" checked={form.readers.includes(`group:${g}`)} onchange={(e) => pick(`group:${g}`, e.currentTarget.checked)} />{groupName(g)}<small>and its teams</small></label>
        {/each}
        {#if !form.readers.includes("*")}
          <label>People<input bind:value={people} placeholder="Usernames, comma separated" autocomplete="off" /></label>
        {/if}
        <small>{form.readers.some((r) => !r.startsWith("user:")) || people.trim() ? "Their assistants read it too." : "Nobody: only you read it."}{me.role === "admin" ? " Agents read it if it is for everyone or cell-admins, or while they work for someone who reads it; their task's transcript is open to every admin." : ""}</small>
      </fieldset>
      <div class="acts">
        <button type="submit" class="b p" disabled={busy || !titleLength || titleLength > 200 || (!storedBody(form.body) && !trimSpace(form.ref)) || size > MAX || refBytes > 2048}>{form.id ? "Save the change" : "Share"}</button>
        <button type="button" class="b" disabled={busy} onclick={close}>Cancel</button>
      </div>
    </fieldset>
  </form>
</Sheet>

<style>
  .frm > fieldset {
    gap: 12px;
  }
  .lr {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  .load {
    position: relative;
    font-size: var(--t-cap);
    color: var(--link);
  }
  textarea#k-body {
    height: auto;
  }
  .load:focus-within {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .lr .load input {
    position: absolute;
    opacity: 0;
    width: 1px;
    height: 1px;
  }
  .tick small {
    color: var(--mute);
  }
</style>
