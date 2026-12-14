<script lang="ts">
  // One assistant's steps for this cell (E-140, E-423), one click deeper
  // from the picker: what to do in it, with the cell's values to copy, an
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

  let { client, cannot, url, signed }: { client?: Client; cannot?: Unsupported; url: string; signed: components["schemas"]["Assistant"][] | null } = $props();
  const steps = $derived(client?.steps(url) ?? []);
  // The sign-in of this assistant, by the name the sign-in page showed.
  const it = $derived(client ? signed?.find((a) => clientNamed(a.name)?.id === client.id) : undefined);
  const ask = $derived(client?.kind === "chat" ? "What happened on the cell this week?" : "Which apps run on the cell, and are they healthy?");
</script>

{#snippet text(parts: Inline[])}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "bold"}<b class="label">{@render text(x.parts)}</b>{:else if x.t === "code" && /[\s/:.]/.test(x.v)}<Copy value={x.v} />{:else if x.t === "code"}<code>{x.v}</code>{:else}{x.v}{/if}{/each}
{/snippet}

{#snippet file(f: File)}<CodeFile text={f.text} path={f.path} />{/snippet}

{#if cannot}
  <div class="head">
    <AppIcon title={cannot.name} mark={mark([cannot.logo])} size={48} />
    <span class="nm">{cannot.name}<small>Cannot connect to the cell yet</small></span>
  </div>
  <p class="why"><Icon name="lock" size={14} />{cannot.why}</p>
{:else if client}
  <div class="head">
    <AppIcon title={client.name} mark={mark([client.logo])} size={48} />
    <span class="nm">{client.name}<small>{client.where}</small></span>
    {#if client.docs}<a class="lk" href={client.docs} target="_blank" rel="noopener">Its own guide ›</a>{/if}
  </div>

  <ol class="steps">
    {#each steps as s, i (i)}
      <li>
        <span class="n">{i + 1}</span>
        <div class="st">
          <b>{s.title}</b>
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
        </div>
      </li>
    {/each}
    <li class:ok={!!it}>
      <span class="n">{#if it}<Icon name="check" size={14} />{:else}{steps.length + 1}{/if}</span>
      <div class="st">
        <b>Try it.</b>
        <p>Ask {client.name} <Copy value={ask} /></p>
        <p class="live" class:on={!!it} role="status">{#if it}<span class="dot"></span>{it.name} signed in {ago(it.since)}.{:else}<span class="dot agent"></span>Waiting for it to sign in …{/if}</p>
      </div>
    </li>
  </ol>

  <details class="more trouble">
    <summary><Icon name="caret" size={12} />When it does not connect</summary>
    <ul>
      {#if client.trouble}<li>{@render text(inline(client.trouble, []))}</li>{/if}
      <li>{@render text(inline("The sign-in page names an address you do not recognize: do not agree. A web assistant is named by the address it signs in at, such as `claude.ai` or `app.langdock.com`, never by the name it claims.", []))}</li>
      <li>{@render text(inline(`It finds no sign-in or says the server is unreachable: check that the address is exactly \`${url}\`.`, []))}</li>
      <li>It is connected but finds nothing: it has your rights. A person without a role sees only who they are and what is shared in Knowledge.</li>
    </ul>
  </details>
{/if}

<style>
  .head {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr) auto;
    gap: 14px;
    align-items: center;
    margin-bottom: var(--s4);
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
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  code {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: 0.92em;
  }
  .label {
    font-weight: 600;
  }
  /* The steps as one path: numbered stops on a line. */
  .steps {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 14px;
    padding-bottom: var(--s5);
  }
  .steps li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 15.25px;
    top: 34px;
    bottom: 2px;
    border-left: 1.5px solid var(--line);
  }
  .n {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .ok .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  .st {
    display: grid;
    gap: 8px;
    justify-items: start;
    min-width: 0;
    padding-top: 5px;
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .st > :global(*) {
    max-width: 100%;
  }
  .st :global(.box),
  .st :global(.file) {
    justify-self: stretch;
  }
  .st b {
    font-size: var(--t-body);
  }
  .st p {
    margin: 0;
    color: var(--t2);
    text-wrap: pretty;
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
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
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
