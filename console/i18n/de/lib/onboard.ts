// The first hour in German (src/lib/onboard.ts): what a person said stands
// in German quotes, „so“.
import * as source from "../../../src/lib/onboard.ts";
export * from "../../../src/lib/onboard.ts";

const quotes = (s: string) => s.replace(/“([^“”]*)”/g, "„$1“");

export const quoted = (words: string[]) => quotes(source.quoted(words));
export const because = (a: source.PlanApp) => quotes(source.because(a));
