<script lang="ts">
  // An install that stopped at packages known as malicious (E-463): the files
  // that bring each package in, the gate that held it and the app it never
  // reached; what it does in words, and the ways on side by side: the agent
  // replaces it, the person takes it out, or an admin calls it a false
  // alarm. Once the agent replaced them, its edits one click deeper.
  import { again, type Deploy } from "../../lib/deploy";
  import { badPackages, findName, openFinds, registryKeys, reportUrl, type Check } from "../../lib/malware";
  import { fileMark, mark, type Mark as M } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Mark from "../../lib/ui/Mark.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Wires from "../../ds/viz/Wires.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Alarm from "./Alarm.svelte";
  import Choice from "./Choice.svelte";
  import Limits from "./Limits.svelte";
  import Todo from "./Todo.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let {
    d,
    title,
    logo,
    check,
    busy,
    onreplace,
    onaccept,
    onfile,
    onwork,
    oncancel,
  }: {
    d: Deploy;
    title: string;
    logo?: M;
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
  const many = $derived(open.length > 1);
  let alarm = $state(false);
  let edits = $state(false);
  const stoppedAt = $derived(d.history.findLast((h) => h.stage === "WaitingForYou")?.at ?? check.at);
</script>

{#if open.length}
  <Todo bad label="Stopped" when={ago(stoppedAt)} icon="shield" question="It brings {badPackages(open.length)}." sub="Nothing of it ran in your cell.">
    {#each open as f (f.key)}
      <div class="fd">
        <Wires wires={[{ from: "files", to: "bad", color: "var(--bad)" }, { from: "bad", to: "stop", color: "var(--bad)" }, { from: "stop", to: "app", state: "rest", dashed: true }]} />
        <span class="fls" data-at="files">
          {#each f.files.slice(0, 3) as p}
            {@const m = fileMark(p)}
            {#if onfile && !f.image}<button class="fl" onclick={() => onfile(p)}>{#if m}<Mark mark={m} size={14} />{:else}<Icon name="files" size={14} />{/if}{p.split("/").pop()}</button>{:else}<span class="fl">{#if m}<Mark mark={m} size={14} />{:else}<Icon name="files" size={14} />{/if}{p.split("/").pop()}</span>{/if}
          {/each}
          {#if f.files.length > 3}<span class="mo">+{f.files.length - 3}</span>{/if}
        </span>
        <span class="pk"><span data-at="bad"><AppIcon title={f.ecosystem} mark={mark(registryKeys(f.ecosystem))} size={56} state="need" /></span><b>{findName(f)}</b></span>
        <i class="stop" data-at="stop"><Icon name="shield" size={16} /></i>
        <span class="to" data-at="app"><AppIcon {title} mark={logo} size={56} /></span>
      </div>
      <p class="does">{f.does}{#if reportUrl(f)}{" "}<a class="lk" href={reportUrl(f)} target="_blank" rel="noopener noreferrer">Report ›</a>{/if}</p>
    {/each}

    {#if working}
      <Row title={r!.state === "asking" ? many ? "I have a question about them" : "I have a question about it" : r!.edits.length ? "My changes go into the source" : "I look for a replacement"} note={r!.state === "asking" ? (r!.status ?? "") : ""}>
        {#snippet lead()}<Mascot mood={r!.state === "asking" ? "ask" : "think"} size={32} ring />{/snippet}
        {#snippet trail()}<button class="b" class:p={r!.state === "asking"} onclick={onwork}>{r!.state === "asking" ? "Answer it" : "See my work"}</button>{/snippet}
      </Row>
    {:else}
      {#if r?.state === "failed"}
        <Row icon="warn" title={many ? "I could not replace them" : "I could not replace it"} note={r.status ?? ""}>
          {#snippet trail()}<button class="b" onclick={onwork}>See my work</button>{/snippet}
        </Row>
      {/if}
      <div class="ways">
        {#if inSource && !r}<Choice pick icon="spark" title={many ? "I swap them" : "I swap it"} note="For {many ? 'others that do' : 'one that does'} the same job. Your repository stays as it is." go="Replace it" disabled={busy} onclick={onreplace} />{/if}
        <Choice icon="x" title={built && !inSource ? "Use another image" : many ? "Take them out yourself" : "Take it out yourself"} note={built && !inSource ? `Build it without ${many ? "them" : "it"}, or take an older version.` : "From these files and the lock file, then deploy it again."} go="Cancel this deploy" disabled={busy} onclick={oncancel} />
        {#if !alarm}<Choice icon="shield" title="Continue with it" note="Only if you are sure the report is wrong." go="It is a false alarm" disabled={busy} onclick={() => (alarm = true)} />{/if}
      </div>
      {#if alarm}<Alarm finds={open} verb="Continue with it" {busy} {onaccept} oncancel={() => (alarm = false)} />{/if}
    {/if}
    {#snippet buttons()}<Limits {check} title="What was checked" /><a class="b q" href="/guide/malware">What to do, step by step</a>{/snippet}
  </Todo>
{:else if r?.state === "made"}
  <Todo label="Cleaned" when={ago(check.at)} mood="happy" done question={check.found.length > 1 ? "The malicious packages are out." : "The malicious package is out."} sub={check.found.length > 1 ? "Your repository still has them: make the same change there." : "Your repository still has it: make the same change there."}>
    {#if r.why}<div class="said"><Prose text={r.why} /></div>{/if}
    {#snippet buttons()}<button class="b" onclick={() => (edits = true)}>{r.edits.length === 1 ? "See the change" : `See the ${r.edits.length} changes`}</button>{/snippet}
  </Todo>
{:else if check.decision && check.found.length}
  <section class="dsec passed"><Fence><Row icon="shield" title="{check.decision.by} let {badPackages(check.found.length)} through {ago(check.decision.at)}" note={check.decision.reason} /></Fence></section>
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
  .fd {
    position: relative;
    display: flex;
    gap: clamp(28px, 7%, 80px);
    align-items: center;
    justify-content: center;
    padding: var(--s5) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fls {
    display: grid;
    gap: 6px;
    justify-items: end;
    min-width: 0;
  }
  .fl {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    height: 30px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  button.fl {
    cursor: pointer;
  }
  button.fl:hover {
    box-shadow: inset 0 0 0 1px var(--ink);
  }
  .mo {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* As far as it got. */
  .stop {
    position: relative;
    display: grid;
    place-items: center;
    flex: none;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--bad);
    color: #fff;
  }
  .pk {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 8px;
    max-width: 180px;
    text-align: center;
  }
  .pk b {
    position: relative;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .to {
    opacity: 0.4;
  }
  /* Level with the package, above its name. */
  .stop,
  .to {
    margin-bottom: 26px;
  }
  .does,
  .said {
    margin: 0;
    max-width: 68ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .ways {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
    gap: var(--s3);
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
  @container sec (max-width: 560px) {
    .fd {
      flex-direction: column;
      gap: 26px;
    }
    .stop,
    .to {
      margin: 0;
    }
    .fls {
      justify-items: center;
    }
  }
</style>
