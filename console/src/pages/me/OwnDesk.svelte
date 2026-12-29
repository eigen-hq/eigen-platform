<script lang="ts">
  // What the person's own assistant does by itself, what it remembers and
  // which files it has (E-1615). A new routine is said to it in words; the
  // rest is changed right here.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { size } from "../../lib/files";
  import { often } from "../../lib/routine";
  import { saveAnswer } from "../../lib/save";
  import { ago, whenAt } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import type { Note } from "./notes";
  import Slip from "./Slip.svelte";

  type S = components["schemas"];
  let { name, cell }: { name: string; cell: string } = $props();

  let routines = $state<S["Routine"][] | null>(null);
  let notes = $state<S["AssistantNote"][] | null>(null);
  let files = $state<S["AssistantFile"][] | null>(null);
  let skills = $state<S["AssistantSkill"][]>([]);
  let lost = $state<unknown>(null);
  // Forgotten here, and back with one press as long as the page is open.
  let gone = $state<S["AssistantNote"][]>([]);
  async function load(from = api) {
    try {
      // One that runs an older version cannot say what it learned; the rest shows all the same.
      const [k, r, n, f] = await Promise.all([from.GET("/v0/me/assistant/skills").then(must).catch(() => []), from.GET("/v0/me/assistant/routines").then(must), from.GET("/v0/me/assistant/notes").then(must), from.GET("/v0/me/assistant/files").then(must)]);
      routines = r;
      if (untrack(() => !busy)) notes = n;
      files = f;
      skills = k;
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  upToDate(load, { every: 15_000 });

  type Where = "routines" | "files" | "skills";
  let busy = $state("");
  let sure = $state("");
  let failed = $state<{ what: string; where: Where; error: unknown; again: () => void } | null>(null);
  async function act(id: string, where: Where, what: string, run: () => Promise<unknown>) {
    busy = id;
    failed = null;
    try {
      await run();
      sure = "";
    } catch (error) {
      failed = { what, where, error, again: () => act(id, where, what, run) };
    }
    busy = "";
  }

  const title = ({ name }: S["Routine"]) => (/^morning brief$/i.test(name) ? "Morning brief" : /^weekly review$/i.test(name) ? "Weekly review" : /^through the day$/i.test(name) ? "Through the day" : name);
  const at = (id: string) => ({ params: { path: { id } } });
  let started = $state("");
  const runNow = (r: S["Routine"]) =>
    act(`run-${r.id}`, "routines", "starting it", async () => {
      must(await api.POST("/v0/me/assistant/routines/{id}/run", at(r.id)));
      started = r.id;
      say("Started.");
    });
  const pause = (r: S["Routine"]) =>
    act(`pause-${r.id}`, "routines", r.paused ? "starting it again" : "pausing it", async () => {
      const now = must(await api.PATCH("/v0/me/assistant/routines/{id}", { ...at(r.id), body: { paused: !r.paused } }));
      routines = routines!.map((x) => (x.id === now.id ? now : x));
    });
  const remove = (r: S["Routine"]) =>
    act(`remove-${r.id}`, "routines", "removing it", async () => {
      must(await api.DELETE("/v0/me/assistant/routines/{id}", at(r.id)));
      routines = routines!.filter((x) => x.id !== r.id);
    });
  function when(r: S["Routine"]): string {
    const words = r.once ? "" : often(r.schedule);
    if (r.paused) return words ? `Paused · ${words}` : "Paused";
    if (started === r.id) return "It is at it now";
    if (r.failed) return words ? `The last one did not work · ${words}` : "The last one did not work";
    return words || (r.next ? `Next ${whenAt(r.next)}` : r.schedule);
  }

  const keep = async (text: string) => void (notes = must(await api.POST("/v0/me/assistant/notes", { body: { text } })));
  const correct = async (n: S["AssistantNote"], text: string) => void (notes = must(await api.PATCH("/v0/me/assistant/notes/{id}", { ...at(n.id), body: { text } })));
  async function forget(n: S["AssistantNote"]) {
    notes = must(await api.DELETE("/v0/me/assistant/notes/{id}", at(n.id)));
    gone = [...gone, n];
  }
  async function restore(n: S["AssistantNote"]) {
    notes = must(await api.POST("/v0/me/assistant/notes", { body: { text: n.text, about: n.about } }));
    gone = gone.filter((g) => g !== n);
  }
  const slip = (n: S["AssistantNote"], retiredAt?: string): Note => ({ id: n.id, text: n.text, kind: "fact", scope: { kind: "person" }, writer: name, writerKind: "agent", createdAt: "", ...(retiredAt ? { retiredAt } : {}) }) as Note;
  const now = new Date().toISOString();
  const FOLD = 8;
  let all = $state(false);
  let allFiles = $state(false);

  // The heading it wrote over it, else its short name: "wochenbericht-weber".
  const HEAD = /^\s*# +(.+?)\s*$/m;
  const called = (k: S["AssistantSkill"]) => HEAD.exec(k.text)?.[1] ?? (k.name[0]?.toUpperCase() ?? "") + k.name.slice(1).replace(/[-_]+/g, " ");
  const how = (k: S["AssistantSkill"]) => k.text.replace(HEAD, "").replace(/^#+ +(.+?)\s*$/gm, "\n**$1**\n").trim();
  let read = $state("");
  const unlearn = (k: S["AssistantSkill"]) =>
    act(`skill-${k.name}`, "skills", "forgetting it", async () => {
      must(await api.DELETE("/v0/me/assistant/skills/{name}", { params: { path: { name: k.name } } }));
      skills = skills.filter((x) => x.name !== k.name);
    });

  const file = (f: S["AssistantFile"]) => ({ params: { path: { name: f.name } } });
  const open = (f: S["AssistantFile"]) =>
    act(`open-${f.name}`, "files", `downloading ${f.name}`, async () => {
      const r = await api.GET("/v0/me/assistant/files/{name}", { ...file(f), parseAs: "blob" });
      saveAnswer(r.response, must(r) as unknown as Blob, f.name);
    });
  const drop = (f: S["AssistantFile"]) =>
    act(`drop-${f.name}`, "files", `deleting ${f.name}`, async () => {
      must(await api.DELETE("/v0/me/assistant/files/{name}", file(f)));
      files = files!.filter((x) => x.name !== f.name);
    });
</script>

{#snippet trouble(where: Where)}{#if failed?.where === where}<div class="fl"><Failure error={failed.error} doing={failed.what} onretry={failed.again} /></div>{/if}{/snippet}

{#if lost && !routines}
  <div class="dwrap gap"><section class="dsec"><Failure error={lost} doing="loading what it does and remembers" onretry={() => load()} /></section></div>
{:else if routines && notes && files}
  <div class="dgrid gap">
    <Section icon="clock" title="By itself" wide={!files.length} statement={routines.length ? "What it does regularly" : "Nothing regular yet"}>
      {#each routines as r (r.id)}
        <Row icon={r.once ? "bell" : "past"} title={title(r)} note={when(r)} off={r.paused}>
          {#snippet trail()}
            {#if sure === r.id}
              <button class="b bad" disabled={!!busy} onclick={() => remove(r)}>{busy === `remove-${r.id}` ? "Removing …" : "Yes, remove"}</button><button class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}
              {#if !r.paused && !r.once}<button class="b" disabled={!!busy || started === r.id} onclick={() => runNow(r)}>Run now</button>{/if}
              <button class="b" disabled={!!busy} onclick={() => pause(r)}>{r.paused ? "Resume" : "Pause"}</button>
              <button class="b ic" disabled={!!busy} aria-label="Remove {title(r)}" title="Remove" onclick={() => (sure = r.id)}><Icon name="x" size={14} /></button>
            {/if}
          {/snippet}
        </Row>
      {/each}
      {@render trouble("routines")}
      <a class="lk more" href="https://start.{cell}/ask">Ask {name} for another one ›</a>
    </Section>

    {#if files.length}<Section icon="files" title="Files" statement={files.length === 1 ? "One file" : `${files.length} files`}>
      {#each allFiles ? files : files.slice(0, 5) as f (f.name)}
        <Row icon="write" title={f.name} note={`${size(f.size)} · ${ago(f.at)}`}>
          {#snippet trail()}
            {#if sure === f.name}
              <button class="b bad" disabled={!!busy} onclick={() => drop(f)}>{busy === `drop-${f.name}` ? "Deleting …" : "Yes, delete"}</button><button class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}
              <button class="b" disabled={!!busy} aria-label="Download {f.name}" onclick={() => open(f)}>{busy === `open-${f.name}` ? "One moment …" : "Download"}</button>
              <button class="b ic" disabled={!!busy} aria-label="Delete {f.name}" title="Delete" onclick={() => (sure = f.name)}><Icon name="x" size={14} /></button>
            {/if}
          {/snippet}
        </Row>
      {/each}
      {#if files.length > 5}<button type="button" class="lk more" onclick={() => (allFiles = !allFiles)}>{allFiles ? "Fewer" : `${files.length - 5} more ›`}</button>{/if}
      {@render trouble("files")}
    </Section>{/if}

    {#if skills.length}<Section icon="spark" title="What it learned" wide statement={skills.length === 1 ? "One way of working" : `${skills.length} ways of working`}>
      {#each skills as k (k.name)}
        <Row icon="check" title={called(k)} note={k.about}>
          {#snippet trail()}
            {#if sure === `skill-${k.name}`}
              <button class="b bad" disabled={!!busy} onclick={() => unlearn(k)}>{busy === `skill-${k.name}` ? "Forgetting …" : "Yes, forget"}</button><button class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}
              <button class="b" aria-expanded={read === k.name} onclick={() => (read = read === k.name ? "" : k.name)}>Details</button>
              <button class="b ic" disabled={!!busy} aria-label="Forget {called(k)}" title="Forget" onclick={() => (sure = `skill-${k.name}`)}><Icon name="x" size={14} /></button>
            {/if}
          {/snippet}
        </Row>
        {#if read === k.name}<div class="how"><Prose text={how(k)} /></div>{/if}
      {/each}
      {@render trouble("skills")}
      <a class="lk more" href="https://start.{cell}/ask">Tell {name} how to do it differently ›</a>
    </Section>{/if}

    <Section icon="bk" title="Its memory" wide statement={notes.length ? `What ${name} remembers` : "Nothing remembered yet"}>
      <div class="slips">
        {#each all ? notes : notes.slice(0, FOLD) as n (n.id)}<Slip bare n={slip(n)} onsave={(t) => correct(n, t)} onforget={() => forget(n)} />{/each}
        {#each gone as n (n)}<Slip bare n={slip(n, now)} onrestore={() => restore(n)} />{/each}
        <Slip label="Something to remember" hint="I write to customers formally." onsave={keep} />
      </div>
      {#if notes.length > FOLD}<button type="button" class="lk more" onclick={() => (all = !all)}>{all ? "Fewer" : `${notes.length - FOLD} more ›`}</button>{/if}
    </Section>
  </div>
{/if}

<style>
  .gap {
    margin-top: var(--s4);
    padding-bottom: 0;
  }
  .how {
    margin: 0 0 var(--s4);
    padding: var(--s4);
    border-radius: var(--r-md, 12px);
    background: var(--fill, rgb(127 127 127 / 8%));
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .slips {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
    gap: var(--s4);
    margin-top: var(--s3);
  }
  .more {
    display: inline-block;
    margin-top: var(--s4);
    padding: 0;
    font-size: var(--t-sm);
  }
  .fl {
    margin-top: var(--s3);
  }
  .b.ic {
    padding: 0 10px;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
    box-shadow: none;
  }
</style>
