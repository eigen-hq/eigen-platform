<script lang="ts">
  // What an app printed for people when it started (E-413): a setup token,
  // a first admin's password. The platform finds it by rule in the app's
  // log, so nobody has to read logs to get into a new app. Hidden until
  // asked for; the app's own words about it one click deeper.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  type Value = components["schemas"]["PrintedValue"];

  let { app, title, url }: { app: string; title: string; url?: string } = $props();

  let values = $state<Value[]>([]);
  let shown = $state<Record<string, boolean>>({});
  let copied = $state("");
  let failed = $state("");

  // A new app prints once it starts: read again every 10 s until it has.
  $effect(() => {
    const name = app;
    let gone = false;
    let t: ReturnType<typeof setTimeout> | undefined;
    const read = () =>
      api
        .GET("/v0/apps/{name}/printed-values", { params: { path: { name } } })
        .then((r) => {
          if (gone) return;
          values = must(r).values;
          failed = "";
          if (!values.length) t = setTimeout(read, 10000);
        })
        .catch((e) => !gone && (failed = `What ${title} printed could not be read: ${e instanceof Error ? e.message : String(e)}`));
    read();
    return () => {
      gone = true;
      clearTimeout(t);
    };
  });

  async function copy(v: string) {
    try {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => copied === v && (copied = ""), 1600);
    } catch (e) {
      failed = `Copying failed: ${e instanceof Error ? e.message : String(e)}. Show the value and copy it by hand.`;
    }
  }
  // "adminPassword", "token": a name as the person reads it.
  const named = (l: string) => {
    const s = l.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ");
    return s.charAt(0).toUpperCase() + s.slice(1).toLowerCase();
  };
</script>

{#if values[0]}
  {@const first = values[0]}
  <section class="printed" aria-labelledby="h-printed">
    <Tile icon="key" size={30} />
    <div class="body">
      <h2 id="h-printed">{values.length === 1 ? `${title} printed ${/^[aeiou]/i.test(first.label) ? "an" : "a"} ${named(first.label).toLowerCase()} for you` : `${title} printed ${values.length} values for you`}</h2>
      <p class="lead">Apps print a setup token or a first password when they start. Enter it where {title} asks for it. Only admins see it here; agents never get it.</p>
      <ul>
        {#each values as v (v.value)}
          <li>
            <div class="row">
              <span class="label">{named(v.label)}</span>
              <code class="value" class:hidden={!shown[v.value]} aria-label={shown[v.value] ? undefined : `${named(v.label)}, hidden`}>{shown[v.value] ? v.value : "•".repeat(16)}</code>
              <span class="acts">
                <Button kind="outline" size="sm" onclick={() => (shown[v.value] = !shown[v.value])} aria-pressed={!!shown[v.value]}>
                  <Icon name="eye" size={14} stroke={2} />{shown[v.value] ? "Hide" : "Show"}
                </Button>
                <Button kind="outline" size="sm" onclick={() => copy(v.value)}>
                  <Icon name={copied === v.value ? "check" : "copy"} size={14} stroke={2} />{copied === v.value ? "Copied" : "Copy"}
                </Button>
              </span>
            </div>
            <details>
              <summary>What {title} says about it</summary>
              <pre>{#each v.context.split(v.value) as part, i (i)}{#if i > 0}<mark>{shown[v.value] ? v.value : "•".repeat(16)}</mark>{/if}{part}{/each}</pre>
              <small>From the log of {v.pod}, container {v.container}, as it started.</small>
            </details>
          </li>
        {/each}
      </ul>
    </div>
    {#if url}<Button href={url} external>Open {title}<Icon name="external" size={14} stroke={2} /></Button>{/if}
  </section>
{/if}
{#if failed}<p class="fail" role="alert">{failed}</p>{/if}

<style>
  .printed {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px 16px;
    margin-top: 32px;
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .body {
    flex: 1 1 320px;
    min-width: 0;
  }
  h2 {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .lead {
    margin: 0;
    color: var(--color-muted);
  }
  ul {
    display: grid;
    gap: 10px;
    margin: 14px 0 0;
    padding: 0;
    list-style: none;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .label {
    min-width: 7em;
    color: var(--color-text);
    font-weight: 500;
  }
  .value {
    flex: 1 1 14em;
    min-width: 0;
    padding: 6px 10px;
    border-radius: var(--radius-tile);
    background: var(--color-bg);
    border: 1px solid var(--color-hairline);
    font-family: var(--font-mono);
    font-size: 14px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .value.hidden {
    color: var(--color-muted);
    letter-spacing: 0.08em;
  }
  .acts {
    display: inline-flex;
    gap: 6px;
  }
  details {
    margin-top: 8px;
  }
  summary {
    width: fit-content;
    color: var(--color-muted);
    cursor: pointer;
  }
  summary:hover {
    color: var(--color-ink);
  }
  pre {
    margin: 8px 0 4px;
    padding: 10px 12px;
    border-radius: var(--radius-tile);
    background: var(--color-bg);
    border: 1px solid var(--color-hairline);
    font-family: var(--font-mono);
    font-size: 12.5px;
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--color-text);
  }
  mark {
    padding: 1px 3px;
    border-radius: 4px;
    background: var(--color-hover);
    color: var(--color-ink);
    font-weight: 600;
  }
  small {
    color: var(--color-muted);
  }
  .fail {
    margin: 16px 0 0;
    color: var(--color-warn-text);
  }
</style>
