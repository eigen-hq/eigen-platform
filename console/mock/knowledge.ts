// What the made-up company knows: a maker of cargo bikes with 40 people. Its
// apps and its people put it into the context index; what belongs together
// is linked as the API does it (E-466), by what the texts say.
// MOCK_ENTRIES=5 or 2000 (server.ts) shows the cloud with few or many entries.
import type { components } from "../src/lib/api/schema";

type Entry = Omit<components["schemas"]["ContextEntry"], "mine" | "links" | "moreLinks">;
export type Known = Entry & { refs?: string[] };
type Kind = NonNullable<Entry["kind"]>;

const DAY = 86_400_000;

// [the app's id of it, kind, title, text, author, days ago, ids it refers to]
type Row = [string, Kind, string, string, string, number, string?];

const orders: Row[] = [
  ["c-1", "company", "Nordwind Logistics", "Parcel service in the north, 60 bikes in use. Fleet contract since 2023, pays within 14 days.", "lea", 2, "p-1 p-2"],
  ["c-2", "company", "Lindenhof Catering", "Delivers lunch to offices with six bikes. Wants cooled boxes.", "lea", 9, "p-3"],
  ["c-3", "company", "Stadtwerke Ahrfeld", "Public utility, buys through tenders only. Needs a delivery note per depot.", "lea", 4, "p-4"],
  ["c-4", "company", "Grüne Kiste", "Organic vegetable boxes, 14 bikes, strong in spring.", "lea", 15, "p-5"],
  ["c-5", "company", "Hafen Apotheke", "Pharmacy with two bikes for home deliveries.", "lea", 31, "p-6"],
  ["c-6", "company", "Möbel Tarn", "Furniture shop, rents two heavy bikes per season.", "lea", 48],
  ["c-7", "company", "Kindergarten Sonnenhof", "One bike for outings with six children.", "lea", 60],
  ["c-8", "company", "Rahmenbau Vogt", "Our supplier of frames, 12 weeks lead time.", "lea", 12, "p-7"],
  ["c-9", "company", "Akkutec Systems", "Our supplier of batteries and chargers.", "lea", 3, "p-8"],
  ["p-1", "person", "Katrin Osei", "Head of fleet at Nordwind Logistics. katrin.osei@nordwind.example", "lea", 6],
  ["p-2", "person", "Malte Fink", "Accounts payable at Nordwind Logistics. malte.fink@nordwind.example", "lea", 40],
  ["p-3", "person", "Sofia Lindner", "Owner of Lindenhof Catering. sofia@lindenhof.example", "lea", 9],
  ["p-4", "person", "Bernd Aulich", "Procurement at Stadtwerke Ahrfeld. b.aulich@sw-ahrfeld.example", "lea", 33],
  ["p-5", "person", "Yusuf Demir", "Operations at Grüne Kiste. yusuf@gruenekiste.example", "lea", 21],
  ["p-6", "person", "Helen Brock", "Pharmacist, calls before noon. h.brock@hafenapo.example", "lea", 31],
  ["p-7", "person", "Georg Vogt", "Owner of Rahmenbau Vogt. vogt@rahmenbau.example", "lea", 44],
  ["p-8", "person", "Ines Calder", "Key account at Akkutec Systems. ines.calder@akkutec.example", "lea", 3],
  ["ORD-3118", "document", "20 K2 bikes for Nordwind", "Nordwind Logistics orders 20 bikes of type K2 with box L, delivery in three lots until March.", "lea", 5, "c-1"],
  ["ORD-3097", "document", "Cooled boxes for Lindenhof", "Six cooling inserts for Lindenhof Catering, first of their kind.", "lea", 11, "c-2"],
  ["ORD-3102", "document", "Tender Ahrfeld, 8 bikes", "Stadtwerke Ahrfeld accepted our offer. Four depots, one delivery note each.", "lea", 8, "c-3"],
  ["ORD-3085", "document", "Spring fleet Grüne Kiste", "Four more K2 bikes and spare batteries before April.", "lea", 18, "c-4"],
  ["ORD-3060", "document", "Second bike for the pharmacy", "One K1 with a locked box for Hafen Apotheke.", "lea", 32, "c-5"],
  ["ORD-3051", "document", "Season rental Möbel Tarn", "Two heavy bikes from April to September.", "lea", 50, "c-6"],
  ["ORD-3044", "document", "Bike for the Sonnenhof", "One family bike with six seats and rain cover.", "lea", 61, "c-7"],
  ["PO-870", "document", "Frames, first quarter", "140 frames K2 from Rahmenbau Vogt, delivery in weeks 3 and 7.", "jonas", 13, "c-8"],
  ["PO-874", "document", "Batteries, first quarter", "160 batteries of 14 Ah from Akkutec Systems, new cell type.", "jonas", 4, "c-9"],
  ["PO-861", "document", "Winter tyres", "80 pairs with spikes, for Nordwind Logistics and Grüne Kiste.", "jonas", 26, "c-1 c-4"],
  ["ORD-3121", "document", "Four bikes for the Stadtwerke, blue", "Asked for after ORD-3102, waits for the price of the blue frame.", "lea", 2, "c-3"],
];

const paperless: Row[] = [
  ["V-2023-11", "document", "Fleet contract Nordwind", "Frame contract with Nordwind Logistics: price per bike, 48 hours to repair, three years. Signed by katrin.osei@nordwind.example.", "jonas", 70],
  ["V-2025-04", "document", "Supply contract Vogt", "Rahmenbau Vogt delivers frames at fixed prices until the end of 2027. Penalty for late lots.", "jonas", 90],
  ["V-2025-09", "document", "Supply contract Akkutec", "Akkutec Systems guarantees 800 charge cycles per battery and takes faulty lots back.", "jonas", 82],
  ["V-2024-02", "document", "Workshop lease", "Lease of the hall in Werftstrasse until 2029, notice nine months before.", "jonas", 160],
  ["INV-2041", "document", "Invoice Nordwind, first lot", "EUR 64,200 for the first lot of ORD-3118. Due in 14 days.", "jonas", 3],
  ["INV-2036", "document", "Invoice Lindenhof", "EUR 4,740 for ORD-3097. Half paid in advance.", "jonas", 9],
  ["INV-2033", "document", "Invoice Ahrfeld", "EUR 25,600 for ORD-3102, one line per depot.", "jonas", 7],
  ["INV-2019", "document", "Invoice Hafen Apotheke", "EUR 3,190 for ORD-3060. Paid.", "jonas", 29],
  ["INV-2008", "document", "Invoice Möbel Tarn", "Rental of ORD-3051, monthly.", "jonas", 47],
  ["ER-551", "document", "Bill Akkutec, January lot", "First half of PO-874, EUR 38,400. Hold until the recall is settled.", "jonas", 2],
  ["ER-547", "document", "Bill Vogt, week 3", "70 frames of PO-870, EUR 41,300.", "jonas", 10],
  ["ER-530", "document", "Insurance 2026", "Liability for products up to five million. Recalls are covered from the second week.", "jonas", 41],
  ["Z-12", "document", "Test report K2 brake", "TÜV report: the brake of the K2 passes with 250 kg load.", "jonas", 120],
  ["Z-15", "document", "ISO 9001 certificate", "Valid until October, audit in September.", "jonas", 150],
  ["V-2025-12", "document", "Offer of the insurance for the fleet", "Cover for bikes in use at Nordwind Logistics, EUR 9 per bike and month.", "jonas", 21],
  ["L-77", "document", "Letter of the authority", "The office for product safety asks for a report on BIKE-214 within ten days.", "jonas", 1],
];

const outline: Row[] = [
  ["doc-12", "document", "Onboarding", "Day one: account, laptop, tour of the workshop. Week one: ride every bike we sell.", "jonas", 40, "doc-91 doc-14 doc-20"],
  ["doc-14", "document", "Working hours and holidays", "Core time is ten to three. Holidays go into the shared calendar two weeks before.", "lea", 55],
  ["doc-20", "document", "Who decides what", "Up to EUR 500 everyone, up to 5,000 the team lead, above that Jonas Keller.", "jonas", 38, "doc-91"],
  ["doc-31", "document", "Recall plan", "Who calls whom when a part is unsafe: stop the stock, write to the customers, fill in the form of the authority.", "mira", 6, "doc-33"],
  ["doc-33", "document", "How we answer a complaint", "Answer within one working day, name a person, offer a loan bike for repairs over 48 hours.", "lea", 34],
  ["doc-35", "document", "Warranty", "Three years on the frame, two on the battery, wear parts not at all. See https://outline.localhost/doc/doc-33", "lea", 45],
  ["doc-40", "document", "Price list 2026", "K1 from EUR 3,190, K2 from 4,280, box L 390. Fleet discount from ten bikes.", "lea", 14, "doc-41"],
  ["doc-41", "document", "Discounts", "Ten bikes 5 percent, twenty 9 percent, more only with Jonas Keller.", "lea", 30],
  ["doc-50", "document", "Brand guidelines", "The logo stands alone. Photos show bikes at work, in rain too.", "lea", 12],
  ["doc-52", "document", "Trade fair checklist", "Book the stand by November, bring four bikes, two of them to ride.", "lea", 16, "doc-50 doc-40"],
  ["doc-60", "document", "Privacy of customer data", "Customer data stays in orders. No lists by mail. Delete after ten years.", "anna", 75],
  ["doc-61", "document", "Passwords", "Every password lives in Vaultwarden. Nobody sends one by mail or chat.", "anna", 66],
  ["doc-70", "document", "Quality goals", "Fewer than one return per 50 bikes. Audit for ISO 9001 in September.", "mira", 28, "doc-31"],
  ["doc-72", "document", "Meeting rules", "An agenda the day before, notes the same day, no meeting on Friday afternoon.", "lea", 87],
  ["doc-75", "document", "How we name things", "Customers as in orders, files with the order number first, for example ORD-3118.", "lea", 68],
  ["doc-78", "document", "Suppliers, how we choose them", "Two offers from EUR 5,000 on, a visit before the first contract. See https://outline.localhost/doc/doc-20", "jonas", 57],
];

const forgejo: Row[] = [
  ["BIKE-214", "ticket", "Battery of the K2 cuts out in the cold", "Below minus five degrees the new cells of Akkutec Systems shut down. Seen at Nordwind Logistics, four bikes.", "mira", 1, "BIKE-216 BIKE-209"],
  ["BIKE-216", "ticket", "Read the cell temperature over the charger", "Firmware 2.4 sends it, so we can find the weak lots of PO-874.", "mira", 2],
  ["BIKE-209", "ticket", "Warm up the battery before the start", "Firmware heats for 90 seconds when it is below zero. Needed by ORD-3118.", "tom", 4, "BIKE-216"],
  ["BIKE-198", "ticket", "Cooling insert draws too much power", "The insert of ORD-3097 halves the range. Try the smaller compressor.", "mira", 10],
  ["BIKE-190", "ticket", "Rattle at the box hinge", "Rubber washer under the hinge, from lot week 7 on.", "tom", 19],
  ["BIKE-187", "ticket", "Brake lever for small hands", "Asked for by Kindergarten Sonnenhof.", "mira", 52],
  ["BIKE-181", "ticket", "Rust under the bottle holder", "Frames of PO-870 get a second coat. Georg Vogt agreed.", "tom", 24],
  ["BIKE-175", "ticket", "Display unreadable in the sun", "Black on white, larger digits.", "tom", 58],
  ["WEB-88", "ticket", "Order form loses the delivery address", "When a customer goes back one step. Two complaints this week.", "mira", 7],
  ["WEB-85", "ticket", "Show the price list from the wiki", "The shop reads the prices of 2026 by itself.", "mira", 13],
  ["WEB-79", "ticket", "Photos of the trade fair", "New pictures on the front page.", "tom", 22],
  ["OPS-31", "ticket", "Orders app is slow on Monday mornings", "The report of the week runs at eight. Move it to the night.", "anna", 5],
  ["OPS-29", "ticket", "Scanner does not reach Paperless", "The scanner in the office got a new address.", "anna", 17],
  ["OPS-25", "ticket", "Second copy of the contracts", "Paperless is not in the second backup yet.", "anna", 36],
  ["BIKE-170", "ticket", "Blue for the frames", "The coating plant can do RAL 5015 from 20 frames on. For ORD-3121.", "tom", 3],
  ["WEB-75", "ticket", "Loan bikes in the calendar", "Yusuf Demir should see when a loan bike is free.", "mira", 25],
];

const meet: Row[] = [
  ["m-61", "document", "Call with Nordwind, December", "Katrin Osei wants the cold problem solved before the second lot. Holds INV-2041 until then. We send a technician on Monday.", "lea", 1],
  ["m-60", "document", "Battery recall, first meeting", "BIKE-214 affects about 90 batteries. Ines Calder checks the lot numbers. We follow the recall plan https://outline.localhost/doc/doc-31", "mira", 1],
  ["m-58", "document", "Weekly, calendar week 49", "Orders are up, the workshop needs one more person, the Ahrfeld delivery is on time.", "jonas", 3],
  ["m-57", "document", "Handover Ahrfeld", "Bernd Aulich wants the keys per depot and a short training. Part of ORD-3102.", "lea", 8],
  ["m-55", "document", "Tasting at Lindenhof", "Sofia Lindner shows how the boxes are filled. Four degrees must hold for three hours.", "lea", 12],
  ["m-52", "document", "Weekly, calendar week 48", "Price list is final. Trade fair in February: Mira Schulz builds the test track.", "jonas", 10],
  ["m-49", "document", "Visit at Vogt", "Georg Vogt shows the new coating. The frames of week 7 get it first. Protocol for PO-870.", "jonas", 24],
  ["m-44", "document", "Budget 2026", "New lathe in March, second van only if the fleet orders come.", "jonas", 35],
  ["m-40", "document", "Grüne Kiste, spring plans", "Yusuf Demir expects 400 boxes more per week. Wants loan bikes in April.", "lea", 20],
  ["m-36", "document", "Audit, what is open", "Three points for Z-15: calibration, training records, returns.", "mira", 42],
  ["m-33", "document", "Retrospective autumn", "The order form costs us time: WEB-88 first, the rest after the fair.", "mira", 27],
];

const nextcloud: Row[] = [
  ["f-204", "document", "Photos battery test", "Pictures of the cold chamber, minus ten degrees. Belongs to BIKE-214.", "mira", 2],
  ["f-203", "document", "Lot numbers Akkutec", "Table of all batteries with the bike each went into.", "mira", 1],
  ["f-201", "document", "Letter to customers, draft", "Dear customer, the battery of your K2 may switch off in the cold. Please keep it inside until we swap it.", "lea", 1],
  ["f-196", "document", "Offer Nordwind second fleet", "Another 30 bikes from summer for Nordwind Logistics, 9 percent off.", "lea", 14],
  ["f-190", "document", "Delivery notes Ahrfeld", "One per depot, four files for ORD-3102.", "lea", 7],
  ["f-184", "document", "Drawing cooling insert", "Version C for ORD-3097, aluminium, 14 litres.", "mira", 15],
  ["f-177", "document", "Trade fair stand", "Plan of the stand, six by four metres, test track along the wall.", "mira", 17],
  ["f-170", "document", "Job ad mechanic", "Workshop mechanic, full time, from February.", "lea", 6],
  ["f-165", "document", "Training records", "Who was trained on what, needed for the audit.", "mira", 43],
  ["f-160", "document", "Photo shooting autumn", "48 pictures, rights cleared for web and print.", "lea", 49],
  ["f-151", "document", "Assembly manual K2", "32 pages, step 14 changed after BIKE-190.", "tom", 18],
  ["f-150", "document", "Assembly manual K1", "28 pages.", "tom", 88],
  ["f-141", "document", "Floor plan workshop", "With the place for the new lathe.", "tom", 34],
  ["f-133", "document", "Calibration of tools", "List of torque wrenches, next date in August.", "tom", 46],
  ["f-130", "document", "Emergency plan of the hall", "Two exits, the meeting point is at the harbour gate.", "jonas", 115],
  ["f-128", "document", "Summer party", "Photos and the list of who brought what.", "lea", 132],
];

const bookstack: Row[] = [
  // A page as the connector brings it (E-479): Markdown made of the wiki's HTML.
  ["pg-40", "document", "Travel policy", "Tags: Policy, Owner: Jonas Keller\n\n## Before you book\n\nTrains up to four hours, planes only with a reason. Ask your team lead from **EUR 500** on.\n\n- Second class, with a seat\n- Hotels up to EUR 120 a night\n- Book through the travel desk, see [Who decides what](https://outline.localhost/doc/doc-20)\n\n## On the way\n\nKeep every receipt. A photo is enough. Meals are paid by the day, EUR 28 for a full one.\n\n1. Open the form in the first week after the trip\n2. Add the photos of the receipts\n3. Name the customer, such as Nordwind Logistics\n\n## When something goes wrong\n\nMissed the last train? Take a hotel near the station and write to the office in the morning. Nobody sleeps on a platform to save money. If you are ill on the way, call the insurance first: the number is on the back of the card, and they speak English and German.\n\n## A bike on the way\n\nWho visits a customer with one of our bikes packs it as in Pack a bike for the truck. The battery travels apart, with the sheet of the maker. On a train it needs a ticket of its own, which we pay.\n\n## After the trip\n\nThe money comes with the next salary. If it does not, ask Lea Hoffmann, and have the number of the form ready. Trips that a customer pays go on the invoice of the order, so write down the order's number from the start.", "app:bookstack", 3, "pg-30"],
  ["pg-10", "document", "Swap a battery", "Key to off, two bolts, slide to the left. Note the lot number in orders.", "app:bookstack", 5, "pg-12"],
  ["pg-12", "document", "Store batteries", "Dry, 10 to 20 degrees, at half charge, never on top of each other.", "app:bookstack", 26],
  ["pg-14", "document", "Build a K2 wheel", "36 spokes, 1,100 newton. Takes 40 minutes.", "app:bookstack", 71],
  ["pg-15", "document", "Bleed the brake", "From the caliper up. Mineral oil only.", "app:bookstack", 64],
  ["pg-16", "document", "Mount the box", "Four bolts, 12 newton metres, washer under the hinge since BIKE-190.", "app:bookstack", 18, "pg-17"],
  ["pg-17", "document", "Torque table", "All bolts of K1 and K2 on one page.", "app:bookstack", 80],
  ["pg-20", "document", "Final check before delivery", "Brake, light, play in the headset, display, test ride of two kilometres.", "app:bookstack", 30, "pg-15 pg-17"],
  ["pg-22", "document", "Update the firmware", "With the service cable and a laptop, seven minutes. Version 2.4 for the cold.", "app:bookstack", 3, "pg-10"],
  ["pg-25", "document", "Accident in the workshop", "First aid box at the gate. Write it into the book, tell Jonas Keller the same day.", "app:bookstack", 100],
  ["pg-28", "document", "Coat a frame", "Degrease, two coats, 180 degrees for 20 minutes. Agreed with Rahmenbau Vogt.", "app:bookstack", 22],
  ["pg-30", "document", "Pack a bike for the truck", "Handlebar turned, battery out, two straps. Stadtwerke Ahrfeld wants no foil.", "app:bookstack", 39],
];

const memos: Row[] = [
  ["n-1", "document", "Sofia called", "Sofia Lindner asks whether the second insert comes before Christmas.", "lea", 2],
  ["n-2", "document", "Idea: rental for the winter", "Cafes do not ride in January. Lend their bikes to parcel services.", "lea", 23],
  ["n-3", "document", "Spare parts for the van", "Tubes, chains, two brakes, a charger.", "tom", 9],
  ["n-4", "document", "Ask Vogt about blue", "A frame in blue for Stadtwerke Ahrfeld, what does it cost?", "lea", 13],
  ["n-5", "document", "Helen Brock pays cash", "Helen Brock wants to pay the repair in cash.", "lea", 30],
  ["n-6", "document", "Lunch on Thursday", "The whole team, from Lindenhof Catering.", "jonas", 6],
  ["n-7", "document", "Georg wants to visit", "Georg Vogt comes on the 14th, show him the cold chamber.", "jonas", 4],
  ["n-8", "document", "Book for the waiting room", "One about cargo bikes of the thirties.", "lea", 51],
];

const handbook: Row[] = [
  ["h-1", "document", "Sick leave", "Call your team lead before nine. A note from the doctor from day three.", "jonas", 110],
  ["h-2", "document", "Parental leave", "Tell us three months before. Lea Hoffmann helps with the forms.", "lea", 105],
  ["h-3", "document", "Your first week", "The plan of the week, with the tour and the first ride.", "lea", 41],
  ["h-4", "document", "A bike for everyone", "Each colleague gets a bike of ours at cost price.", "jonas", 130],
  ["h-5", "document", "Training budget", "EUR 800 a year for each of us, ask your team lead.", "jonas", 95],
];

// What people share themselves: [title, text, owner, readers, days, app, link].
const shared: [string, string, string, string, number, string?, string?][] = [
  ["Travel booking", "We book through the travel desk of the bank. The rules are in https://outline.localhost/doc/doc-91", "lea", "*", 24],
  ["Who to ask about batteries", "Mira Schulz knows the cells, ines.calder@akkutec.example the lots. Never open one yourself.", "mira", "*", 2],
  ["How we restore a deleted file", "First look in the bin of Nextcloud. After 30 days ask Anna: it comes from the backup of the night.", "anna", "*", 27, "nextcloud"],
  ["Folders in Nextcloud", "One folder per customer, named as in orders. Drafts stay in your own folder.", "lea", "*", 54, "nextcloud"],
  ["Uploads over 50 MB", "Videos go into the shared folder, not into a mail. The limit is set on purpose.", "anna", "*", 63, "nextcloud"],
  ["Scan a contract", "Scan to the folder Inbox, Paperless files it. Give it the number of the order.", "jonas", "*", 33, "paperless"],
  ["Why the report runs at night", "It reads every order of the year and slows the app down, see OPS-31.", "anna", "*", 4, "orders"],
  ["Close the month in orders", "On the last day after four: check open deliveries, then press Close.", "lea", "*", 37, "orders"],
  ["Emergency numbers", "Fire 112. Landlord, electrician and the alarm company are on the door of the hall.", "jonas", "*", 140],
  ["Wi-Fi for guests", "Network Gast, the password is on the board at the entrance.", "anna", "*", 98],
  ["Nordwind wants monthly reports", "Katrin Osei gets the list of repairs on the first of each month.", "lea", "*", 19],
  ["The cold problem in one page", "What we know: BIKE-214, about 90 batteries, no danger, they only switch off. Letter goes out on Friday.", "mira", "*", 1],
  ["Suppliers at a glance", "Rahmenbau Vogt for frames, Akkutec Systems for batteries, everything else through the shop in town.", "jonas", "*", 29],
  ["Parking for customers", "Two places at the gate, the rest at the harbour.", "jonas", "*", 125],
  ["Friday test rides", "Customers ride on Fridays from two to four. Tom Brandt takes the bikes out.", "lea", "*", 56],
  ["Cold chamber, how to use it", "Book it in the calendar, gloves are at the door. Notes of the last run are with BIKE-214.", "mira", "*", 3],
  ["Reading the week's report", "Returns first, then open deliveries. Ask Anna Weber when a number looks odd.", "anna", "*", 44, "reports"],
];

const body = (s: string, domain: string) => s.replaceAll("outline.localhost", `outline.${domain}`);

/** The company's entries at `now`, ids from `first` on, oldest with the lowest. */
export function knowledge(now: number, domain: string, first: number, many?: number): Known[] {
  const at = (days: number) => new Date(now - days * DAY - 3_600_000).toISOString();
  const apps: Record<string, Row[]> = { orders, paperless, outline, forgejo, meet, nextcloud, bookstack, memos, handbook };
  const out: Omit<Known, "id">[] = [
    ...Object.entries(apps).flatMap(([app, rows]) =>
      rows.map(([id, kind, title, text, owner, days, refs]) => ({ app, externalId: id, kind, title, body: body(text, domain), owner, readers: app === "bookstack" ? ["*", "check"] : ["*"], ref: `https://${app}.${domain}/doc/${id}`, createdAt: at(days + 3), updatedAt: at(days), refs: refs?.split(" ") })),
    ),
    ...shared.map(([title, text, owner, readers, days, app, ref]) => ({ title, body: body(text, domain), owner, readers: [readers], app, ref, createdAt: at(days + 1), updatedAt: at(days) })),
  ];
  const most = many ?? out.length;
  // Few entries: the newest, from several apps.
  if (most < out.length) out.sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  // Many entries: the company's over and over, each round by itself.
  const all = Array.from({ length: most }, (_, i) => {
    const e = out[i % out.length]!;
    const round = Math.floor(i / out.length);
    if (!round) return e;
    const again = (s: string) => s.replace(/\b([A-Z]{2,}-\d+)\b/g, `$1${round}`);
    return { ...e, title: `${again(e.title)} (${round + 1})`, body: again(e.body ?? ""), externalId: e.externalId && (/^[A-Z]/.test(e.externalId) ? `${e.externalId}${round}` : `${e.externalId}-${round}`), refs: e.refs?.map((r) => (/^[A-Z]/.test(r) ? `${r}${round}` : `${r}-${round}`)), ref: e.ref && `${e.ref}-${round}` };
  });
  return all
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt))
    .map((e, i) => ({ id: String(first + i), ...e }))
    .reverse();
}

export type Tie = { from: string; to: string; kind: "refs" | "address" | "number" | "person" | "connected"; key: string };

/** What the texts link, as the API's rules find it (E-466), without its finer points. */
export function ties(entries: Known[], domain: string): Tie[] {
  const is = new Map<string, Known[]>();
  const put = (k: string, e: Known) => is.set(k, [...(is.get(k) ?? []), e]);
  for (const e of entries) {
    if (e.externalId) put(`refs:${e.app ?? ""}/${e.externalId}`, e);
    if (e.ref) put(`address:${e.ref}`, e);
    put(`address:https://console.${domain}/knowledge/${e.id}`, e);
    if (/^[A-Z][A-Z0-9]+-\d{2,}$/.test(e.externalId ?? "")) put(`number:${e.externalId}`, e);
    if (e.kind === "person" || e.kind === "company") {
      if (/\S \S/.test(e.title)) put(`person:${e.title}`, e);
      const mails = e.kind === "person" ? [...(e.body ?? "").matchAll(/[\w.+-]+@[\w-]+(\.[\w-]+)+/g)] : [];
      if (mails.length === 1) put(`person:${mails[0]![0]}`, e);
    }
  }
  const named = [...is.keys()].filter((k) => k.startsWith("person:")).map((k) => k.slice(7));
  const out: Tie[] = [];
  for (const e of entries) {
    const text = `${e.title}\n${e.body ?? ""}`;
    const guide = e.kind === "guide";
    const keys = [
      ...(e.refs ?? []).map((r) => `refs:${e.app ?? ""}/${r}`),
      ...(guide ? [] : [
        ...[...text.matchAll(/https?:\/\/\S+/g)].map((m) => `address:${m[0].replace(/[.,)]+$/, "")}`),
        ...[...text.matchAll(/\b[A-Z][A-Z0-9]+-\d{2,}\b/g)].map((m) => `number:${m[0]}`),
        ...named.filter((n) => text.includes(n)).map((n) => `person:${n}`),
      ]),
    ];
    for (const k of new Set(keys))
      for (const to of is.get(k) ?? []) {
        const [kind, key] = [k.slice(0, k.indexOf(":")) as Tie["kind"], k.slice(k.indexOf(":") + 1)];
        if (to.id !== e.id) out.push({ from: e.id, to: to.id, kind, key });
      }
  }
  return out;
}
