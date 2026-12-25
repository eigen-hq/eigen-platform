// Who did something, by the name people know. The API names an account as it
// signs in: an agent's is cell-agent-<name>.<uid>, the platform's own
// cell-operator. Nobody reads those outside Details.

/** The agent whose account this is: "ops". Undefined for every other account. */
export const agentOf = (account: string | undefined): string | undefined => /^cell-agent-([^.]+)/.exec(account ?? "")?.[1];

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
/** An agent by name, on its own: "Ops agent". */
export const agentLabel = (name: string) => `${cap(agentOf(name) ?? name)} agent`;

let look = (account: string) => account;
/** names.svelte.ts tells it what people are called; without that, the username stays. */
export const tellPeople = (f: typeof look) => (look = f);
/** A person by the name colleagues know: "Anna Weber". */
export const personName = (account: string) => look(account);

type Kind = "person" | "agent" | "operator" | "machine" | "Human" | "Agent" | "Operator";
// Without a kind the account tells it.
function named(account: string, kind: Kind | undefined, agent: (name: string) => string, platform: string): string {
  if (kind === "agent" || kind === "Agent" || (!kind && agentOf(account))) return agent(agentLabel(account));
  if (kind === "operator" || kind === "Operator" || (!kind && /^cell-(operator|api)$/.test(account))) return platform;
  return personName(account);
}
/** After "by": "the Ops agent", "the platform", "Anna Weber". */
export const byWhom = (account: string, kind?: Kind) => named(account, kind, (a) => `the ${a}`, "the platform");
/** At the start of a sentence: "The Ops agent". A person's own name stays as it is. */
export const Whom = (account: string, kind?: Kind) => named(account, kind, (a) => `The ${a}`, "The platform");
