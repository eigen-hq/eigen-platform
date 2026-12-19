<script lang="ts">
  // Senders the cell stopped (E-541): who, the line that ends and the mail
  // that waits. Let them send, or lock the person whose mailbox spammed. A
  // decided sender stays with what was done, until closed.
  import { api, must } from "../../../lib/api/client";
  import { Doing } from "../../../lib/doing.svelte";
  import { initials } from "../../../lib/mailview";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Need from "../../../ds/page/Need.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  type Held = { address: string; at?: string; why: string; by?: string; evidence?: string[] };
  let { held, onchanged, onlimit }: { held: Held[]; onchanged: () => unknown; /** Give a sender a limit of its own. */ onlimit: (address: string) => void } = $props();

  const doing = new Doing(() => onchanged());
  const local = (a: string) => a.split("@")[0] ?? a;
  let locking = $state("");
  let settled = $state<{ address: string; says: string; released: boolean }[]>([]);
  const settle = (address: string, released: boolean) =>
    doing.act(`s/${address}`, async () => {
      locking = "";
      const path = { params: { path: { address } } };
      const says = released ? (must(await api.POST("/v0/mail/senders/{address}/release", path)).says ?? `${address} sends again. What waited goes out now.`) : (must(await api.POST("/v0/mail/senders/{address}/lock", path)).says ?? `${address} is locked, and the waiting mail is gone.`);
      settled = [...settled, { address, says, released }];
      return says;
    });
</script>

{#if held.length || settled.length}
  <Need>
    {#each settled as d (d.address)}
      <Row icon="check" title={d.address} note={d.says}>
        {#snippet trail()}{#if d.released}<button class="b" onclick={() => onlimit(d.address)}>Give it a limit of its own</button>{/if}<button class="b" onclick={() => (settled = settled.filter((x) => x !== d))}>Close</button>{/snippet}
      </Row>
    {/each}
    {#each held as h (h.address)}
      {@const k = `s/${h.address}`}
      <div class="hold">
        <span class="fa">{initials(local(h.address))}</span>
        <span class="ln" aria-hidden="true"></span>
        <span class="pile" aria-hidden="true"><Icon name="mail" size={18} /></span>
        <span class="nm"><b>{local(h.address)}</b><small>{h.why ? `${h.why.replace(/\.$/, "")}, ` : ""}{ago(h.at)}</small></span>
        <span class="acts">
          <button class="b" disabled={doing.busy === k} onclick={() => settle(h.address, true)}>Let it send</button>
          <button class="b" disabled={doing.busy === k} onclick={() => (locking = locking === h.address ? "" : h.address)}>Lock the mailbox</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(`About the held sender ${h.address}: `, "Mail")}>Ask</button>{/if}
        </span>
      </div>
      {#if locking === h.address}
        <div class="cfm">
          <span>They cannot sign in any more, and the waiting mail is deleted.</span>
          <button class="b p" disabled={doing.busy === k} onclick={() => settle(h.address, false)}>Lock</button>
          <button class="b" onclick={() => (locking = "")}>Cancel</button>
        </div>
      {/if}
      {#if h.evidence?.length}<Tech cells={[...h.evidence.map((e, i): [string, string] => [i ? `Seen (${i + 1})` : "Seen", e]), ...(h.by ? [["Held by", h.by] as [string, string]] : [])]} />{/if}
      {#if doing.tried[k]}<div class="tfail"><Failure error={doing.tried[k].error} onretry={doing.tried[k].again} /></div>{/if}
    {/each}
  </Need>
{/if}

<style>
  .tfail {
    margin: 8px 0;
  }
  .cfm {
    margin-top: var(--s3);
  }
  .hold {
    display: grid;
    grid-template-columns: 36px 64px 36px minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px;
    padding: 10px 0;
  }
  .fa {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .ln {
    height: 2px;
    background: var(--bad);
  }
  .pile {
    display: grid;
    place-items: center;
    width: 36px;
    height: 30px;
    border-radius: 6px;
    color: var(--bad);
    box-shadow: inset 0 0 0 2px var(--bad), 4px -4px 0 -1px var(--surface), 4px -4px 0 0 var(--bad);
  }
  .nm {
    display: grid;
    padding-left: 12px;
    font-size: var(--t-sm);
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  @container sheet (max-width: 760px) {
    .hold {
      grid-template-columns: 36px 40px 36px minmax(0, 1fr);
    }
    .acts {
      grid-column: 1 / -1;
    }
  }
</style>
