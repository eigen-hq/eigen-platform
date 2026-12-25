// Counting in German: the plural of a noun is no "s", so its words hold both
// forms where the code names only one: plural(n, "Agent|Agenten").
export * from "../../../src/lib/text.ts";

export const plural = (n: number, one: string, many?: string) => {
  const [a = "", b = a] = one.split("|");
  return `${n} ${n === 1 ? a : (many ?? b)}`;
};
