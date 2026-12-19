// What a model costs, as the budgets need it: which prices are missing for
// the models someone with a limit calls, and which the release's list knows.
import { prefill } from "../../lib/prices";

export type PriceField = { input: number | null; output: number | null };
export type Prices = Record<string, PriceField>;

/**
 * Whether a model counts without a price of its own: one in the cell costs
 * no tokens (E-211, E-230), and a dated name has the price of its base, as
 * the API counts it.
 */
export function covered(m: string, prices: Prices): boolean {
  if (m.startsWith("cell-")) return true;
  const base = /^(.+)-(\d{4}-\d{2}-\d{2}|\d{8})$/.exec(m)?.[1];
  const p = base ? prices[base] : undefined;
  return p?.input != null && p.output != null;
}

/** The models of bound that have no full price yet. */
export const lacking = (prices: Prices, bound: Iterable<string>): string[] =>
  [...new Set(bound)].filter((m) => !covered(m, prices) && (prices[m]?.input == null || prices[m]?.output == null));

/** Fills the empty prices from the release's list (E-177), never one set; which it filled. */
export const prefilled = prefill;
