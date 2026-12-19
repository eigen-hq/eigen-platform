<script lang="ts">
  // Anything an app comes as becomes a deploy (E-186): a link to a
  // repository or an image, an archive of its files, or a Compose file or
  // manifest. I read it, say what I found and go on on the deploy's page.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { repo, type GitAccess } from "../../lib/adapted";
  import { fileKind, linkKind, made, uploadProblem, type Deploy } from "../../lib/deploy";
  import { size } from "../../lib/files";
  import { sourceMark } from "../../lib/logos";
  import { MAX_CHARS } from "../../lib/package";
  import { itemPath } from "../../lib/route";
  import { utf8 } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mark from "../../lib/ui/Mark.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Access from "./Access.svelte";
  import Here from "./Here.svelte";

  let { start = "link", onnavigate }: { /** What is picked first. */ start?: "link" | "archive" | "file"; onnavigate: (href: string) => void } = $props();
  // A finger chooses; only a pointer drops.
  const touch = matchMedia("(pointer: coarse)").matches;
  let what = $state<"link" | "archive" | "file">(untrack(() => start));
  let link = $state("");
  let ref = $state("");
  let folder = $state("");
  let more = $state(false);
  let archive = $state<File | null>(null);
  let text = $state("");
  let as = $state<"detect" | "compose" | "manifest">("detect");
  let busy = $state(false);
  let failed = $state<unknown>(null);

  const kind = $derived(linkKind(link));
  // A private repository asks for access before it is read (E-499).
  let closed = $state("");
  const locked = $derived(!!closed && closed === link.trim());
  function opened(a: GitAccess) {
    if (a.url.startsWith("ssh:") !== /^(ssh:|[\w.-]+@)/.test(link.trim())) link = a.url;
    closed = "";
    send();
  }
  // What the link reads as, said back while it is typed: the host's mark
  // and the repository, the image and its tag, or a name to look up.
  const seen = $derived.by(() => {
    const l = link.trim();
    if (!l) return null;
    if (kind === "git") {
      const { host, path } = /^https?:\/\/[^/]+\/?$/i.test(l) ? { host: l.replace(/^https?:\/\/|\/$/gi, ""), path: "" } : repo(l);
      const name = { "github.com": "GitHub", "gitlab.com": "GitLab", "codeberg.org": "Codeberg" }[host.toLowerCase()] ?? host;
      return { mark: sourceMark("git", l), text: path ? `A repository on ${name}: ${path}` : `A link to ${name}` };
    }
    if (kind === "image") {
      const at = l.lastIndexOf(":") > l.lastIndexOf("/") ? l.lastIndexOf(":") : -1;
      const base = at > 0 ? l.slice(0, at) : l;
      const registry = /^[^/]+[.:][^/]*\//.test(base) ? base.split("/")[0] : "Docker Hub";
      return { mark: sourceMark("image"), text: `An image from ${registry}, ${at > 0 ? `tag ${l.slice(at + 1)}` : "its latest tag"}` };
    }
    return { mark: undefined, text: "A name: the catalog's app of that name, else I find it and propose it" };
  });
  // A file dropped anywhere on the form: an archive or a Compose file or manifest.
  let over = $state(false);
  async function drop(e: DragEvent) {
    e.preventDefault();
    over = false;
    const f = e.dataTransfer?.files[0];
    if (!f) return;
    // Any archive goes to the upload, which says which kinds it takes;
    // anything else must be a Compose file or manifest, read as UTF-8.
    if (/\.(zip|tar|tar\.\w+|tgz|gz|bz2|xz|7z|rar)$/i.test(f.name)) {
      what = "archive";
      archive = f;
      failed = null;
    } else {
      what = "file";
      await load(f);
    }
  }
  const problem = $derived(what === "archive" && archive ? uploadProblem(archive) : what === "file" && [...text].length > MAX_CHARS ? "The file is longer than 65,536 characters." : "");
  const ready = $derived(!problem && (what === "link" ? !!link.trim() : what === "archive" ? !!archive : !!text.trim()));

  let picked = $state("");
  async function pick(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (f) await load(f);
  }
  async function load(f: File) {
    try {
      text = await utf8(f);
      picked = f.name;
      failed = null;
    } catch (err) {
      failed = err;
    }
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    send();
  }
  async function send() {
    if (busy || !ready) return;
    busy = true;
    failed = null;
    try {
      let d: Deploy;
      const path = folder.trim() || undefined;
      if (what === "archive" && archive) {
        const file = archive;
        d = must(await api.POST("/v0/deploys/upload", { params: { query: { file: file.name, path } }, body: "", bodySerializer: () => file, headers: { "Content-Type": "application/octet-stream" } }));
      } else if (what === "link" && kind === "name") {
        // A name (E-355): the catalog's app of that name, else Ops finds it
        // and proposes its deploy for the person to approve.
        const wanted = link.trim();
        const hit = must(await api.GET("/v0/catalog")).find((e) => [e.name, e.title].some((x) => x?.toLowerCase() === wanted.toLowerCase()));
        if (hit) d = made(must(await api.POST("/v0/deploys", { body: { kind: "catalog", catalog: hit.name } })));
        else if (/^[a-z0-9][a-z0-9_-]*$/.test(wanted) && !must(await api.GET("/v0/models")).configured) {
          // No agent to ask: a lowercase word is an image of Docker Hub.
          d = made(must(await api.POST("/v0/deploys", { body: { kind: "image", url: wanted } })));
        } else {
          const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: `Install ${wanted}: find the app and propose its deploy.` } }));
          onnavigate(itemPath("/agents", t.name));
          return;
        }
      } else if (what === "link") {
        const url = link.trim();
        if (kind === "git" && must(await api.GET("/v0/git-access", { params: { query: { url } } })).read === "private") {
          closed = url;
          return;
        }
        d = made(must(await api.POST("/v0/deploys", { body: kind === "git" ? { kind, url, ref: ref.trim() || undefined, path } : { kind: "image", url } })));
      } else {
        d = made(must(await api.POST("/v0/deploys", { body: { kind: as === "detect" ? fileKind(text) : as, text } })));
      }
      onnavigate(itemPath("/deploys", d.name));
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
</script>

<form
  class="own"
  class:over
  onsubmit={submit}
  ondragover={(e) => {
    if (e.dataTransfer?.types.includes("Files")) {
      e.preventDefault();
      over = true;
    }
  }}
  ondragleave={(e) => {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) over = false;
  }}
  ondrop={drop}
>
  <Seg bind:value={what} label="What you have" options={[["link", "A link"], ["archive", "Its files"], ["file", "A Compose file"]]} />
  {#if what === "link"}
    <label class="box" class:has={!!seen}>
      <span class="ld" aria-hidden="true">{#if seen?.mark}<Mark mark={seen.mark} size={18} />{:else}<Icon name={kind === "name" && link.trim() ? "spark" : "search"} size={18} />{/if}</span>
      <input bind:value={link} autocomplete="off" spellcheck="false" placeholder="Mattermost, a repository or an image" aria-label="The app's name, its repository or its image" aria-describedby="own-seen" />
    </label>
    <p class="seen" id="own-seen" aria-live="polite">{seen ? seen.text : "Paste a link, type a name, or drop a file here."}</p>
    <Here text={link} />
    {#if link.trim() && kind === "git" && !locked}
      {#if more}
        <div class="pair">
          <label class="ln"><span>Branch, tag or commit</span><input class="fi tt" bind:value={ref} autocomplete="off" spellcheck="false" placeholder="the default branch" /></label>
          <label class="ln"><span>Folder of the app</span><input class="fi tt" bind:value={folder} autocomplete="off" spellcheck="false" placeholder="the top" /></label>
        </div>
      {:else}<button type="button" class="lk sm" onclick={() => (more = true)}>Another branch or folder ›</button>{/if}
    {/if}
  {:else if what === "archive"}
    <label class="zone" class:has={!!archive}>
      <span class="mt neu"><Icon name={archive ? "files" : "clip"} /></span>
      {#if archive}<b>{archive.name}</b><small>{size(archive.size)}. {touch ? "Choose" : "Drop or choose"} another to replace it.</small>
      {:else}<b>{touch ? "Choose the app's files" : "Drop the app's files here"}</b><small>A .zip, .tar.gz or .tgz up to 100 MB{touch ? "" : ", or choose it"}</small>{/if}
      <input class="pick" type="file" accept=".zip,.tar.gz,.tgz" onchange={(e) => (archive = e.currentTarget.files?.[0] ?? null)} />
    </label>
    <label class="ln"><span>Folder of the app, empty for the top</span><input class="fi tt" bind:value={folder} autocomplete="off" spellcheck="false" placeholder="the top" /></label>
  {:else}
    <label class="zone slim" class:has={!!picked}>
      <span class="mt neu"><Icon name="files" /></span>
      {#if picked}<b>{picked}</b><small>Read below. {touch ? "Choose" : "Drop or choose"} another to replace it.</small>
      {:else}<b>{touch ? "Choose a Compose file or App manifest" : "Drop a Compose file or App manifest here"}</b><small>or {touch ? "" : "choose it, or "}paste it below</small>{/if}
      <input class="pick" type="file" accept=".yml,.yaml,text/yaml" onchange={pick} />
    </label>
    <label class="ln"><span>Its text</span><textarea class="fi tt" bind:value={text} rows="7" spellcheck="false" placeholder={"services:\n  wiki:\n    image: ..."}></textarea></label>
    {#if text.trim()}
      <Seg bind:value={as} label="Read it as" options={[["detect", fileKind(text) === "compose" ? "Compose (found)" : "App manifest (found)"], ["compose", "Compose"], ["manifest", "App manifest"]]} />
    {/if}
  {/if}
  {#if problem}<p class="bad">{problem}</p>{/if}
  <div class="go2">
    <button type="submit" class="b p" disabled={busy || !ready}>{busy ? "Sending …" : what === "link" && kind === "name" ? "Find it" : "Read it"}</button>
    <span class="hint">Nothing is installed before you say Install.</span>
  </div>
  {#if failed}<Failure error={failed} doing="reading it" onretry={send} />{/if}
</form>
{#if locked}<div class="lock"><Access url={link.trim()} onread={opened} /></div>{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .own {
    display: grid;
    gap: var(--s3);
    justify-items: start;
    border-radius: var(--r-md);
    transition: box-shadow var(--d1) var(--ease);
  }
  .own > :global(*) {
    max-width: 100%;
  }
  .own.over {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .box {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    height: var(--h-l);
    padding: 0 16px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .box:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ld {
    display: inline-flex;
    color: var(--mute);
  }
  .box input {
    flex: 1;
    min-width: 0;
    height: 100%;
    border: 0;
    background: none;
    outline: 0;
    font: inherit;
    font-size: var(--t-body);
    color: var(--ink);
  }
  .seen {
    margin: -4px 0 0 16px;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .own > :global([aria-live]) {
    width: 100%;
  }
  .pair {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 8px;
    width: 100%;
  }
  .ln {
    display: grid;
    gap: 4px;
    width: 100%;
  }
  .ln span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fi {
    width: 100%;
    min-width: 0;
    height: 36px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-size: var(--t-sm);
    outline: 0;
  }
  textarea.fi {
    height: auto;
    padding: 10px 12px;
    resize: vertical;
  }
  .fi:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .zone {
    position: relative;
    width: 100%;
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: var(--s5);
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--hl);
    text-align: center;
    cursor: pointer;
  }
  .zone.slim {
    padding: var(--s4);
  }
  .zone:hover,
  .zone:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .zone .mt {
    width: 36px;
    height: 36px;
    margin-bottom: 6px;
  }
  .zone b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .zone small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pick {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0 0 0 16px;
    font: inherit;
    font-size: var(--t-cap);
    cursor: pointer;
  }
  .bad {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--bad);
  }
  .go2 {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .go2 .b {
    height: 36px;
    padding: 0 18px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .hint {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lock {
    margin-top: var(--s3);
  }
  @media (max-width: 560px) {
    .pair {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
