<script lang="ts">
  // One assistant's steps for this cell (E-140, E-423), drawn as the window
  // it opens in: what to do there, with the cell's values to copy, an
  // install link where it has one, its config file to paste, and the last
  // step lighting up as soon as it signs in. What to do when it fails is
  // one click further.
  import type { components } from "../../lib/api/schema";
  import { clientNamed, type Client, type File, type Unsupported } from "../../lib/clients";
  import { mark } from "../../lib/logos";
  import { inline, type Inline } from "../../lib/prose";
  import { ago } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import CodeFile from "../guide/CodeFile.svelte";
  import Copy from "../guide/Copy.svelte";
  import Step from "./Step.svelte";

  let { client, cannot, url, signed }: { client?: Client; cannot?: Unsupported; url: string; signed: components["schemas"]["Assistant"][] | null } = $props();
  // Nothing picked yet: what every assistant has in common, in plain words.
  const ANY: Client = {
    id: "",
    name: "Any assistant",
    kind: "other",
    logo: "",
    where: "Pick yours to see where to click",
    steps: (url) => [
      { title: "Give it this address.", text: "In its settings, under connectors, plugins or MCP servers:", copy: { value: url, label: "address" } },
      { title: "Sign in.", text: "It opens the cell's sign-in page. Sign in with your cell account and agree once." },
    ],
  };
  const c = $derived(client ?? ANY);
  const steps = $derived(c.steps(url));
  // The sign-in of this assistant, by the name the sign-in page showed.
  const it = $derived(signed?.find((a) => clientNamed(a.name)?.id === c.id));
  const ask = $derived(c.kind === "editor" || c.kind === "cli" ? "Which apps run on the cell, and are they healthy?" : "What happened on the cell this week?");
</script>

{#snippet text(parts: Inline[])}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "bold"}<b class="label">{@render text(x.parts)}</b>{:else if x.t === "code" && /[\s/:.]/.test(x.v)}<Copy value={x.v} />{:else if x.t === "code"}<code>{x.v}</code>{:else}{x.v}{/if}{/each}
{/snippet}

{#snippet file(f: File)}<CodeFile text={f.text} path={f.path} />{/snippet}

{#if cannot}
  <div class="win">
    <div class="head">
      <AppIcon title={cannot.name} mark={mark([cannot.logo])} size={44} />
      <span class="nm">{cannot.name}<small>Cannot connect to the cell yet</small></span>
    </div>
    <p class="why"><Icon name="lock" size={14} />{cannot.why}</p>
  </div>
{:else}
  <div class="win">
    <div class="head">
      {#if !c.logo}<span class="any"><Icon name="plus" size={18} /></span>{:else}<AppIcon title={c.name} mark={mark([c.logo])} size={44} />{/if}
      <span class="nm">{c.name}<small>{c.where}</small></span>
      {#if c.docs}<a class="lk" href={c.docs} target="_blank" rel="noopener">Its own guide ›</a>{/if}
    </div>

    <ol class="steps">
      {#each steps as s, i (c.id + i)}
        <Step n={i + 2} title={s.title} done={!!it}>
          {#if s.text}<p>{@render text(inline(s.text, []))}</p>{/if}
          {#if s.install}<a class="b p" href={s.install.href}><Icon name="go" size={14} />{s.install.label}</a>{/if}
          {#if s.copy}<Copy value={s.copy.value} box label={s.copy.label} />{/if}
          {#if s.file}{@render file(s.file)}{/if}
          {#if s.alt}
            <details class="more">
              <summary><Icon name="caret" size={12} />{s.alt.how ?? "Or add it by hand"}</summary>
              {@render file(s.alt)}
            </details>
          {/if}
        </Step>
      {/each}
      <Step n={steps.length + 2} title={it ? "It works in your name." : "Try it."} done={!!it}>
        <p>Ask it <Copy value={ask} /></p>
        <p class="live" class:on={!!it} role="status">{#if it}{it.name} signed in {ago(it.since)}.{:else}<span class="dot agent"></span>Waiting for it to sign in …{/if}</p>
      </Step>
    </ol>
  </div>

  <details class="more trouble">
    <summary><Icon name="caret" size={12} />When it does not connect</summary>
    <ul>
      {#if c.trouble}<li>{@render text(inline(c.trouble, []))}</li>{/if}
      <li>{@render text(inline("The sign-in page names an address you do not recognize: do not agree. A web assistant is named by the address it signs in at, such as `claude.ai` or `app.langdock.com`, never by the name it claims.", []))}</li>
      <li>{@render text(inline(`It finds no sign-in or says the server is unreachable: check that the address is exactly \`${url}\`.`, []))}</li>
      <li>It is connected but finds nothing: it has your rights. A person without a role sees only who they are and what is shared in Knowledge.</li>
    </ul>
  </details>
{/if}

<style>
  .win {
    padding: 18px 20px 20px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .win :global(:is(.box, .file)) {
    background: var(--surface);
  }
  .win :global(:is(.box, .fh) .b) {
    background: var(--bg-page);
  }
  .win :global(li:not(.ok) .n) {
    background: var(--surface);
  }
  .head {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto;
    gap: 14px;
    align-items: center;
    margin-bottom: var(--s4);
    padding-bottom: var(--s4);
    border-bottom: 1px solid var(--hl);
  }
  .any {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 10px;
    border: 1.5px dashed var(--line);
    color: var(--mute);
  }
  .head .nm {
    font-size: var(--t-lead);
    font-weight: 600;
    min-width: 0;
  }
  .head small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .head .lk {
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .why {
    display: flex;
    gap: 10px;
    align-items: baseline;
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  code {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: 0.92em;
  }
  .label {
    font-weight: 600;
  }
  .live {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--mute) !important;
  }
  .live.on {
    color: var(--ink) !important;
    font-weight: 500;
  }
  .live .dot.agent {
    background: var(--grad);
    animation: pulse var(--pulse) ease-in-out infinite;
  }
  .b {
    text-decoration: none;
  }
  .more summary {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 0;
    font-size: var(--t-cap);
    color: var(--mute);
    cursor: pointer;
    list-style: none;
  }
  .more summary::-webkit-details-marker {
    display: none;
  }
  .more summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d1) var(--ease);
  }
  .more[open] summary :global(svg) {
    rotate: 0deg;
  }
  .more[open] summary {
    margin-bottom: 8px;
  }
  .trouble {
    margin-top: var(--s3);
    padding: 0 20px;
  }
  .trouble ul {
    margin: 0;
    padding-left: 18px;
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
</style>
