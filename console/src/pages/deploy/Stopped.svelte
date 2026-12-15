<script lang="ts">
  // A deploy that stopped at packages known as malicious (E-463), as a
  // to-do with the red edge: what they are, what they do, which files bring
  // them in, and the ways on: the agent replaces them, the person takes them
  // out, or an admin calls it a false alarm. Once the agent replaced them,
  // its edits one click deeper.
  import { again, type Deploy } from "../../lib/deploy";
  import { badPackages, findName, openFinds, registryKeys, reportUrl, type Check } from "../../lib/malware";
  import { fileMark, mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Mark from "../../lib/ui/Mark.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Alarm from "./Alarm.svelte";
  import Limits from "./Limits.svelte";
  import Todo from "./Todo.svelte";

  let {
    d,
    check,
    busy,
    onreplace,
    onaccept,
    onfile,
    onwork,
    oncancel,
  }: {
    d: Deploy;
    check: Check;
    busy: boolean;
    onreplace: () => void;
    onaccept: (body: { reason: string; accepts: string[] }) => void;
    onfile?: (path: string) => void;
    onwork: () => void;
    oncancel: () => void;
  } = $props();

  const open = $derived(openFinds(check));
  const inSource = $derived(open.some((f) => !f.image));
  const r = $derived(check.replacement);
  const working = $derived(r?.state === "working" || r?.state === "asking");
  const built = $derived(open.some((f) => f.image));
  let alarm = $state(false);
  let edits = $state(false);
  const stoppedAt = $derived(d.history.findLast((h) => h.stage === "WaitingForYou")?.at ?? check.at);
</script>

{#if open.length}
  <Todo bad label="Stopped" when={ago(stoppedAt)} icon="shield" question="It brings {badPackages(open.length)}." sub={built ? "It is not installed: nothing of it runs in your cell." : "Nothing was built, and nothing of it ran in your cell."}>
    {#each open as f (f.key)}
      <div class="fd">
        <Row title={findName(f)} note={f.does}>
          {#snippet lead()}<AppIcon title={f.ecosystem} mark={mark(registryKeys(f.ecosystem))} size={32} />{/snippet}
          {#snippet trail()}{#if reportUrl(f)}<a class="lk" href={reportUrl(f)} target="_blank" rel="noopener noreferrer">Report ›</a>{/if}{/snippet}
        </Row>
        <div class="by">
          <span>{f.image ? "Inside the image, in" : "Brought in by"}</span>
          {#each f.files.slice(0, 3) as p (p)}
            {@const m = fileMark(p)}
            {#if onfile && !f.image}<button class="fl" onclick={() => onfile(p)}>{#if m}<Mark mark={m} size={12} />{/if}{p.split("/").pop()}</button>{:else}<span class="fl">{#if m}<Mark mark={m} size={12} />{/if}{p.split("/").pop()}</span>{/if}
          {/each}
          {#if f.files.length > 3}<span>and {f.files.length - 3} more</span>{/if}
        </div>
      </div>
    {/each}

    {#if working}
      <Row title={r!.state === "asking" ? "I have a question about it" : r!.edits.length ? "My changes go into the source" : "I look for a replacement"} note={r!.state === "asking" ? (r!.status ?? "") : r!.edits.length ? "Then the packages are checked again." : "I read how the app uses the package and pick one that does the same job."}>
        {#snippet lead()}<span class="ag"><i></i></span>{/snippet}
        {#snippet trail()}<button class="b" class:p={r!.state === "asking"} onclick={onwork}>{r!.state === "asking" ? "Answer it" : "See my work"}</button>{/snippet}
      </Row>
    {:else}
      <div class="ways">
        {#if r?.state === "failed"}
          <Row icon="warn" title="I could not replace it" note={r.status ?? ""}>
            {#snippet trail()}<button class="b" onclick={onwork}>See my work</button>{/snippet}
          </Row>
        {:else if inSource && !r}
          <Row icon="spark" title="Let me replace it (my pick)" note="I find the package that was meant or one that does the same job, change the cell's copy of the source, and check again. You see every change; your own repository stays as it is.">
            {#snippet trail()}<button class="b p" disabled={busy} onclick={onreplace}>Replace it</button>{/snippet}
          </Row>
        {/if}
        <Row icon="x" title={built && !inSource ? "Use another image or version" : "Take it out yourself"} note="{built && !inSource ? 'The package is inside the image: build it without, or take a version from before the report.' : 'Remove it from these files and from the lock file.'} Then deploy it again{again(d) === 'none' && d.input.kind !== 'catalog' ? '' : ' from here'}.">
          {#snippet trail()}<button class="b" disabled={busy} onclick={oncancel}>Cancel this deploy</button>{/snippet}
        </Row>
        <Row icon="shield" title="Go on with it" note="Only when you are sure the report does not fit. An admin decides this here.">
          {#snippet trail()}{#if !alarm}<button class="b" disabled={busy} onclick={() => (alarm = true)}>It is a false alarm</button>{/if}{/snippet}
        </Row>
        {#if alarm}<Alarm finds={open} verb="Go on with it" {busy} {onaccept} oncancel={() => (alarm = false)} />{/if}
      </div>
    {/if}
    <Limits {check} title="What was checked" />
    {#snippet buttons()}<a class="b q" href="/guide/malware">What to do, step by step</a>{/snippet}
  </Todo>
{:else if r?.state === "made"}
  <Todo label="Cleaned" when={ago(check.at)} mood="happy" done question="The malicious package is out." sub="I replaced it in the cell's copy of the source, and the check found no other.">
    {#if r.why}<div class="said"><Prose text={r.why} /></div>{/if}
    <Row icon="warn" title="Your repository still has it" note="Make the same change there, or the next version brings the package back." />
    {#snippet buttons()}<button class="b" onclick={() => (edits = true)}>{r.edits.length === 1 ? "See the change" : `See the ${r.edits.length} changes`}</button>{/snippet}
  </Todo>
{:else if check.decision && check.found.length}
  <section class="dsec passed"><Row icon="shield" title="{check.decision.by} let {badPackages(check.found.length)} through {ago(check.decision.at)}" note={check.decision.reason} /></section>
{/if}

{#if edits && r}
  <Sheet title="My changes to the source" icon="tools" wide onclose={() => (edits = false)}>
    {#each r.edits as e, i (i)}
      <p class="ep tt">{e.path}</p>
      {#if e.remove}<p class="said">Removed: the build makes a new one.</p>
      {:else}<pre class="tt"><span class="mi">{(e.find ?? "").split("\n").map((l) => `- ${l}`).join("\n")}</span>{#if e.replace}{"\n"}<span class="pl">{e.replace.split("\n").map((l) => `+ ${l}`).join("\n")}</span>{/if}</pre>{/if}
    {/each}
  </Sheet>
{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .fd + .fd {
    border-top: 1px solid var(--hl);
  }
  .by {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: -2px 0 var(--s2) 44px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fl {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 24px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
  }
  button.fl {
    cursor: pointer;
  }
  button.fl:hover {
    box-shadow: inset 0 0 0 1px var(--ink);
  }
  .ways {
    margin-top: var(--s2);
    border-top: 1px solid var(--hl);
  }
  .ways :global(.b),
  .fd :global(.b) {
    height: 30px;
    padding: 0 12px;
  }
  .ag {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--grad);
  }
  .ag i {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--surface);
    animation: pulse var(--pulse) ease-in-out infinite;
  }
  .said {
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
    margin: 0 0 var(--s2);
  }
  .passed {
    padding: var(--s3) var(--s5);
  }
  .ep {
    margin: var(--s3) 0 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  pre {
    margin: 0;
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .mi {
    color: var(--bad);
  }
  .pl {
    color: var(--ok);
  }
</style>
