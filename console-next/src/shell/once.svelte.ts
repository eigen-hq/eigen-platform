// What the platform says only once, such as a one-time password: it stands where it
// was made until the person has it, whatever is read anew meanwhile. Only in this
// page's memory: never in the address, a message or what the browser keeps.
export type Once = { title: string; text?: string; lines: { label: string; text: string }[] };

let all = $state.raw<Record<string, Once>>({});
/** By what it is about: "person/mira". */
export const onceOf = (about: string): Once | undefined => all[about];
export const once = (about: string, what: Once) => void (all = { ...all, [about]: what });
export const had = (about: string) => {
  const { [about]: _, ...rest } = all;
  all = rest;
};
