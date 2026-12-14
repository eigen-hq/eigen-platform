<script lang="ts">
  // Today's outgoing mail as one bar (E-552): what was delivered and what
  // came back, side by side.
  let { sent, bounced }: { sent: number; bounced: number } = $props();
  const ok = $derived(Math.max(0, sent - bounced));
</script>

<div class="mf" role="img" aria-label="{sent} mails out today, {bounced} came back">
  <div class="mf-r">
    <span class="mf-l">Out <b>{sent}</b></span>
    <span class="mf-b">
      {#if sent}<i class="mfa" style:flex={ok}></i>{#if bounced}<i class="mfs" style:flex={bounced}></i>{/if}{:else}<i class="mfz"></i>{/if}
    </span>
  </div>
  <div class="mf-k"><span><i class="mfa"></i>{ok} delivered</span><span><i class={bounced ? "mfs" : "mfz"}></i>{bounced} came back</span></div>
</div>

<style>
  .mf {
    display: grid;
    gap: 4px;
    margin-top: var(--s4);
  }
  .mf-r {
    display: grid;
    grid-template-columns: 58px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
  }
  .mf-l {
    font-size: var(--t-cap);
    color: var(--mute);
    display: flex;
    align-items: baseline;
    gap: 6px;
  }
  .mf-l b {
    font-size: var(--t-lead);
    font-weight: 600;
    color: var(--ink);
  }
  .mf-b {
    display: flex;
    gap: 2px;
    height: 12px;
    border-radius: var(--r-xs);
    overflow: hidden;
  }
  .mf-b i,
  .mf-k i {
    background: var(--ink);
  }
  .mf-b i.mfs,
  .mf-k i.mfs {
    background: var(--bad);
  }
  .mf-b i.mfz {
    flex: 1;
    background: var(--tint2);
  }
  .mf-k {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 16px;
    font-size: var(--t-cap);
    color: var(--mute);
    padding-left: 70px;
  }
  .mf-k span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .mf-k i {
    width: 8px;
    height: 8px;
    border-radius: var(--r-2);
  }
  .mf-k i.mfz {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
</style>
