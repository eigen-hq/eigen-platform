// Where the platform writes the person (E-780), shared by the settings card,
// its sheet and the agent's offer.
import { api, must } from "./api/client";
import type { components } from "./api/schema";
import { mark, type Mark } from "./logos";

export type MailAddress = components["schemas"]["MyMailAddress"];

/** Changes the address; with a code, confirms it. The answer has waiting while a code is on its way. */
export const setMailAddress = async (address: string, code?: string): Promise<MailAddress> =>
  must(await api.PUT("/v0/me/mail-address", { body: code ? { address, code } : { address } }));

/** Mail goes to their mailbox in the cell. */
export const atMailbox = (v: MailAddress) => !!v.mailbox && same(v.address, v.mailbox);

export const same = (a = "", b = "") => a.trim().toLowerCase() === b.trim().toLowerCase();

const PROVIDERS: [RegExp, string][] = [
  [/@(gmail|googlemail)\.com$/i, "gmail"],
  [/@(proton\.me|protonmail\.com|pm\.me)$/i, "protonmail"],
  [/@gmx\.[a-z.]+$/i, "gmx"],
];
/** The logo of the mail service people know an address by; none for any other. */
export function mailLogo(address: string): Mark | undefined {
  const key = PROVIDERS.find(([is]) => is.test(address))?.[1];
  return key ? mark([key]) : undefined;
}

/** What one types of a code: digits, at most six. */
export const digits = (s: string) => s.replace(/\D/g, "").slice(0, 6);
