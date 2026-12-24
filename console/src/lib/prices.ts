// The price list of the release (E-177) offers a price for a model the admin
// has not priced; a price the admin set is never replaced.
type Listed = { input: number; output: number };
type PriceList = Record<string, Record<string, Listed>>;

// listed is the list price of a model at the first of the cell's providers
// that has it: its own, or that of the name without the date of its version
// (as the API counts it).
export function listed(list: PriceList | undefined, model: string): Listed | undefined {
  const base = /^(.+)-(\d{4}-\d{2}-\d{2}|\d{8})$/.exec(model)?.[1];
  for (const of of Object.values(list ?? {})) {
    const p = of[model] ?? (base ? of[base] : undefined);
    if (p) return { input: p.input, output: p.output };
  }
  return undefined;
}

/** What a US dollar counts in each currency (getModelPrices). */
export type Rates = Record<string, number>;

/** v to four digits, as the API rounds a price it converts. */
const round = (v: number) => Number(v.toPrecision(4));

/** Moves the prices of the form from one currency to another. */
export function convert(prices: Record<string, { input: number | null; output: number | null }>, from: string, to: string, rates: Rates) {
  const r = (rates[to] ?? 1) / (rates[from] ?? 1);
  for (const p of Object.values(prices)) {
    if (p.input != null) p.input = round(p.input * r);
    if (p.output != null) p.output = round(p.output * r);
  }
}

// prefill fills the empty prices of the form from the list, which is in US
// dollars, and returns the models it filled.
export function prefill(
  prices: Record<string, { input: number | null; output: number | null }>,
  currency: string,
  list: PriceList | undefined,
  rates: Rates = { USD: 1 },
): string[] {
  const rate = rates[currency];
  if (!rate) return [];
  const filled: string[] = [];
  for (const [m, p] of Object.entries(prices)) {
    if (p.input != null || p.output != null) continue;
    const l = listed(list, m);
    if (!l) continue;
    p.input = round(l.input * rate);
    p.output = round(l.output * rate);
    filled.push(m);
  }
  return filled;
}

type Priced = { input?: number; output?: number };
const usd = (n: number) => n.toLocaleString("en", { minimumFractionDigits: 2, maximumFractionDigits: 3 });

/** What a model costs, in words; the lists are in US dollars. */
export const perMillion = (p: Priced) => `${usd(p.input ?? 0)} USD in, ${usd(p.output ?? 0)} USD out per million tokens`;

/** How much less a model costs than another, by what each writes; empty if it does not. */
export function cheaper(p: Priced, than?: Priced): string {
  if (p.output == null || !than?.output || p.output >= than.output) return "";
  return `${Math.round((1 - p.output / than.output) * 100)}% cheaper`;
}
