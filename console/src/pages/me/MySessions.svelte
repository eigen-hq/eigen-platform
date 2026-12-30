<script lang="ts">
  // Where the person is signed in (E-1143): this device first, then the
  // others, each with one tap to sign out there, or all of them at once.
  import { say } from "@cell/ui/keyboard";
  import type { IconName } from "@cell/ui/icons";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";

  type S = components["schemas"]["MySession"];
  let list = $state<S[] | null>(null);
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  let busy = $state(false);
  let out = $state("");
  const others = $derived(list?.filter((s) => !s.here) ?? []);

  async function run(doing: string, what: () => Promise<string>, again: () => void) {
    busy = true;
    try {
      out = await what();
      failed = null;
      if (out) say(out);
    } catch (error) {
      failed = { error, doing, again };
    } finally {
      busy = false;
    }
  }
  const read = async () => {
    list = must(await api.GET("/v0/me/sessions"));
    return "";
  };
  const load = () => void run("loading where you are signed in", read, load);
  $effect(() => load());
  const end = (s: S) =>
    void run("signing you out there", async () => {
      list = must(await api.DELETE("/v0/me/sessions/{id}", { params: { path: { id: s.id } } }));
      return `You are signed out on ${on(s)}.`;
    }, load);
  const endAll = () =>
    void run("signing you out everywhere else", async () => {
      must(await api.DELETE("/v0/me/sessions"));
      await read();
      return "You are signed out everywhere else.";
    }, load);

  const PHONES = ["iPhone", "iPad", "Android"];
  const name = (s: S) => ({ Windows: "Windows computer", Linux: "Linux computer", Android: "Android phone" })[s.system ?? ""] ?? s.system ?? (s.terminal ? "Terminal" : "A device I do not know");
  const on = (s: S) => (s.terminal && !s.system ? "the terminal" : s.system ? `the ${name(s)}` : "that device");
  const icon = (s: S): IconName => (PHONES.includes(s.system ?? "") ? "phone" : "login");
  const note = (s: S) => [s.terminal && s.system ? "Terminal" : s.browser, s.here ? "you are here now" : `last used ${ago(s.lastSeen)}`, s.stays ? "stays signed in" : ""].filter(Boolean).join(" · ");
</script>

<Section
  icon="login"
  title="Where you are signed in"
  statement={!list ? (failed ? "Your sign-ins did not load" : "Loading …") : others.length ? `Here and in ${plural(others.length, "other place")}` : "Only here"}
  caption={others.length ? "One you do not know? Sign out there, then choose a new password." : ""}
>
  {#if out}<Notice>{out} An app that is open there may take a while to notice.</Notice>{/if}
  {#each list ?? [] as s (s.id)}
    <Row icon={icon(s)} title={name(s)} note={note(s)}>
      {#snippet trail()}{#if !s.here}<button type="button" class="b" disabled={busy} aria-label="Sign out: {name(s)}, {note(s)}" onclick={() => end(s)}>Sign out</button>{/if}{/snippet}
    </Row>
  {/each}
  {#if others.length > 1}<p class="all"><button type="button" class="b" disabled={busy} onclick={endAll}>Sign out everywhere else</button></p>{/if}
  {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
</Section>

<style>
  .all {
    margin: var(--s3) 0 0;
  }
</style>
