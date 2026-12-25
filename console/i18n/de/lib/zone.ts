// Cities and time zones in German (src/lib/zone.ts). The zones carry English
// names; here one reads "Wien" and "Zürich", and finds them by these names.
import * as source from "../../../src/lib/zone.ts";
export * from "../../../src/lib/zone.ts";

const CITY: Record<string, string> = {
  // Europe
  Athens: "Athen", Belgrade: "Belgrad", Brussels: "Brüssel", Bucharest: "Bukarest", Busingen: "Büsingen", Copenhagen: "Kopenhagen", Kiev: "Kiew", Kyiv: "Kiew", Lisbon: "Lissabon",
  Luxembourg: "Luxemburg", Moscow: "Moskau", Prague: "Prag", Rome: "Rom", Tirane: "Tirana", Vatican: "Vatikan", Vienna: "Wien", Warsaw: "Warschau", Zurich: "Zürich",
  Astrakhan: "Astrachan", Volgograd: "Wolgograd",
  // Africa
  "Addis Ababa": "Addis Abeba", Algiers: "Algier", Asmera: "Asmara", Cairo: "Kairo", Djibouti: "Dschibuti", Khartoum: "Khartum", Mogadishu: "Mogadischu", "Sao Tome": "São Tomé", Tripoli: "Tripolis",
  // America
  Bogota: "Bogotá", Cayman: "Kaimaninseln", Curacao: "Curaçao", Godthab: "Nuuk", Havana: "Havanna", Jamaica: "Jamaika", "Mexico City": "Mexiko-Stadt", "Sao Paulo": "São Paulo",
  // Asia
  Ashgabat: "Aschgabat", Baghdad: "Bagdad", Bishkek: "Bischkek", Calcutta: "Kalkutta", Damascus: "Damaskus", Dushanbe: "Duschanbe", "Ho Chi Minh": "Ho-Chi-Minh-Stadt", "Hong Kong": "Hongkong", Kamchatka: "Kamtschatka",
  Karachi: "Karatschi", Kathmandu: "Kathmandu", Katmandu: "Kathmandu", Kolkata: "Kalkutta", Krasnoyarsk: "Krasnojarsk", Muscat: "Maskat", Nicosia: "Nikosia", Novosibirsk: "Nowosibirsk", Pyongyang: "Pjöngjang", Qatar: "Katar",
  Rangoon: "Rangun", Riyadh: "Riad", Saigon: "Ho-Chi-Minh-Stadt", Sakhalin: "Sachalin", Singapore: "Singapur", Taipei: "Taipeh", Tashkent: "Taschkent", Tbilisi: "Tiflis", Tehran: "Teheran", Tokyo: "Tokio",
  Ulaanbaatar: "Ulan Bator", Vladivostok: "Wladiwostok", Yakutsk: "Jakutsk", Yekaterinburg: "Jekaterinburg", Yerevan: "Eriwan",
  // Islands
  Azores: "Azoren", Canary: "Kanaren", "Cape Verde": "Kap Verde", Christmas: "Weihnachtsinsel", Easter: "Osterinsel", Faeroe: "Färöer", Fiji: "Fidschi", Maldives: "Malediven", Reunion: "Réunion",
};
const REGION: Record<string, string> = {
  Africa: "Afrika", America: "Amerika", Antarctica: "Antarktis", Arctic: "Arktis", Asia: "Asien", Atlantic: "Atlantik", Australia: "Australien", Europe: "Europa", Indian: "Indischer Ozean", Pacific: "Pazifik",
};
const OF: Record<string, string> = { Berlin: "Berliner Zeit", Wien: "Wiener Zeit", Zürich: "Zürcher Zeit" };

const said = (name: string) => CITY[name] ?? name;
export const city = (zone: string) => said(source.city(zone));

/** "Berliner Zeit", "Ortszeit New York" or plain "UTC". */
export const zoneTime = (zone: string) => (city(zone) === "UTC" ? "UTC" : (OF[city(zone)] ?? `Ortszeit ${city(zone)}`));

type Zone = ReturnType<typeof source.describe>;
const inGerman = (z: Zone): Zone => ({ ...z, city: said(z.city), region: z.region.replace(/^\w+/, (x) => REGION[x] ?? x) });

export const describe = (id: string, at = new Date()) => inGerman(source.describe(id, at));

let all: Zone[] | undefined;
export const zones = (at = new Date()) => (all ??= source.zones(at).map(inGerman).sort((a, b) => a.city.localeCompare(b.city, "de")));

export function span(...window: Parameters<typeof source.span>) {
  const s = source.span(...window), zone = window[2];
  return { ...s, there: s.there.replace(source.zoneTime(zone), zoneTime(zone)) };
}
