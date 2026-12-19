<script lang="ts">
  // Running it again (E-195, E-363): another branch, tag or commit, a new
  // version of the file, or new files. A new archive may name its folder anew.
  import { again, uploadProblem } from "../../lib/deploy";
  import Sheet from "../../ds/Sheet.svelte";
  import type { Install } from "./install.svelte";

  let { s, onclose }: { s: Install; onclose: () => void } = $props();
  const d = $derived(s.d!);
  const kind = $derived(again(d));
  // svelte-ignore state_referenced_locally
  const was = s.d!.input;
  let ref = $state(was.ref ?? "");
  let text = $state(was.text ?? "");
  let folder = $state(was.path ?? "");
  let file = $state<File | null>(null);
  const problem = $derived(file ? uploadProblem(file) : "");
  function send(e: SubmitEvent) {
    e.preventDefault();
    if (kind === "files") return void (file && s.upload(file, folder.trim()));
    void s.again({ ...(kind === "text" && text ? { text } : {}), ...(d.input.kind === "git" && ref.trim() !== (d.input.ref ?? "") ? { ref: ref.trim() } : {}) });
  }
</script>

<Sheet title="Run it again" icon="reset" {onclose}>
  <form onsubmit={send}>
    {#if kind === "files"}
      <label><span>New files, as .zip, .tar.gz or .tgz</span><input type="file" accept=".zip,.tar.gz,.tgz" onchange={(e) => (file = e.currentTarget.files?.[0] ?? null)} /></label>
      {#if problem}<p class="bad">{problem}</p>{/if}
      <label><span>Folder of the app in it, empty for the top</span><input bind:value={folder} autocomplete="off" spellcheck="false" /></label>
    {:else if d.input.kind === "git"}
      <label><span>Branch, tag or commit</span><input bind:value={ref} autocomplete="off" spellcheck="false" placeholder="the default branch" /></label>
    {:else if kind === "text"}
      <label><span>The new version of the file</span><textarea bind:value={text} rows="9" spellcheck="false"></textarea></label>
    {/if}
    <div class="acts"><button class="b p" type="submit" disabled={s.busy || (kind === "files" ? !file || !!problem : kind === "text" && !text.trim())}>Run again</button><button class="b" type="button" onclick={onclose}>Cancel</button><span>Nothing installs before you say so</span></div>
  </form>
</Sheet>

<style>
  form {
    display: grid;
    gap: var(--s4);
  }
  label {
    display: grid;
    gap: 6px;
  }
  span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  input,
  textarea {
    width: 100%;
    min-width: 0;
    min-height: 40px;
    padding: 9px 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: var(--t-sm);
    outline: 0;
    resize: vertical;
  }
  input:focus-visible,
  textarea:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .bad {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--bad);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .acts .b {
    height: 36px;
    padding: 0 18px;
  }
  .acts span {
    margin-left: 6px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
