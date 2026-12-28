<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { personName } from "$lib/say";
  import { beside, stamp, when } from "$lib/words";
  import Face from "../parts/Face.svelte";
  import Fact from "../parts/Fact.svelte";
  import Part from "../parts/Part.svelte";
  import There from "../parts/There.svelte";

  const me = read("/v0/whoami"), users = read("/v0/users"), company = read("/v0/company"), signIn = read("/v0/me/sign-in"), sessions = read("/v0/me/sessions"), likes = read("/v0/me/preferences");
  const hour = (h: number | undefined) => (h === undefined ? "" : `${String(h).padStart(2, "0")}:00`);
  const language = new Intl.DisplayNames("en", { type: "language" });
</script>

<There of={[me, users, company, signIn, sessions, likes]}>
  {#if me.value && signIn.value && likes.value}
    {@const name = personName(users.value, me.value.username)}
    <div class="flex gap-4 px-1">
      <Face {name} own large />
      <div class="flex min-w-0 flex-1 flex-col justify-center gap-1">
        <p class="flex h-8 items-center text-xl font-semibold"><span class="truncate">{name}</span></p>
        <p class="flex h-8 items-center text-muted-foreground"><span class="truncate">{signIn.value.email}</span></p>
      </div>
    </div>
    <Fact label="Company" text={company.value?.name} />
    <Fact label="May do" text={me.value.role === "admin" ? "Change everything here" : "See everything here"} />
    <Part title="Sign-in">
      <Fact label="Signs in as" text={signIn.value.username} />
      <Fact label="Password" text={signIn.value.passwordSet ? `Set ${stamp(signIn.value.passwordSet)}` : undefined} />
      <Fact label="Phone" text={signIn.value.phones.map((p) => p.name).join(", ") || "None"} />
    </Part>
    <Part title="How agents work with you">
      <Fact label="Language" text={likes.value.language ? language.of(likes.value.language) : undefined} />
      <Fact label="Answers" text={beside(likes.value.length === "short" ? "Short" : likes.value.length === "long" ? "Long" : undefined, likes.value.words === "plain" ? "In plain words" : undefined)} />
      <Fact label="Quiet hours" text={likes.value.quietFrom !== undefined ? `${hour(likes.value.quietFrom)} to ${hour(likes.value.quietUntil)}` : undefined} />
      <Fact label="Time zone" text={likes.value.timeZone?.replaceAll("_", " ")} />
    </Part>
    <Part title="Where you are signed in">
      {#each sessions.value ?? [] as s (s.id)}
        <Fact label={s.here ? "Here" : when(s.lastSeen)} text={beside(s.browser && s.system ? `${s.browser} on ${s.system}` : "Another device", `since ${stamp(s.started)}`)} />
      {/each}
    </Part>
  {/if}
</There>
