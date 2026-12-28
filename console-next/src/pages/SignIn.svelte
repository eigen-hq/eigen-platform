<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { personName } from "$lib/say";
  import { holds, many, when } from "$lib/words";
  import Face from "../parts/Face.svelte";
  import Page from "../parts/Page.svelte";
  import Rows from "../parts/Rows.svelte";

  type Row = { username: string; name: string; last?: string };
  const security = read("/v0/security"), users = read("/v0/users"), policy = read("/v0/login-policy");
  let find = $state("");
  const people = (names: string[] | undefined) =>
    (names ?? []).map((n): Row => ({ username: n, name: personName(users.value, n), last: users.value?.find((u) => u.username === n)?.lastLogin })).filter((r) => holds(find, r.name));
  const s = $derived(security.value);
  const parts = $derived([
    { title: "Sign in with a password alone", items: people(s?.noSecondFactor) },
    { title: s ? `Not here for ${many(s.dormantAfterDays, "day")}` : "Not here for long", items: people(s?.dormant) },
    { title: "May change everything", items: people(s?.admins) },
    { title: "Programs that may change everything", items: people(s?.adminScripts) },
  ]);
  const p = $derived(policy.value);
</script>

{#snippet mark(r: Row)}<Face name={r.name} />{/snippet}

<Page
  of={[security, users, policy]}
  bind:find
  findLabel="Search people"
  note={p ? `Passwords have at least ${p.passwordMinLength} characters${p.secondFactorRequired ? ", and a phone is asked for too" : ""}` : ""}
>
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(r) => r.username}
    name={(r) => r.name}
    opens={false}
    columns={[{ label: "Last here", width: "w-32", text: (r) => when(r.last) || "Never" }]}
    empty={find ? "Nobody found" : "All good"}
  />
</Page>
