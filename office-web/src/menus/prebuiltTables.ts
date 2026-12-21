// A spreadsheet's Insert › Prebuilt tables, as Google Sheets' tables side
// sheet has them: its categories, each with its tables, and each table's
// columns as the original makes them — a column's kind (a dropdown with its
// options, a date, money), the options its first rows are filled with, and a
// foot that sums. A workbook keeps an Excel table (a list object): the
// heading in the category's colour, each dropdown a list validation with its
// options' colours as fills, each kind of value its number format, the foot
// a total row. A person's, a place's and a file's chip, which a workbook has
// no way to keep, is a column of words; the original's tables made for its
// AI (=AI formulas) are left out with its assistant.
import { together, type Call } from "../engineCalls";
import { t, type MessageKey } from "../i18n";
import { sheetFormats } from "./sheetLocale";

type Engine = (command: string, params?: object) => Promise<unknown>;

/** A column's kind: a dropdown is its options, each with the fill the original's chip has (RRGGBB). */
type Kind = "text" | "person" | "place" | "file" | "date" | "dateTime" | "money" | "number" | "percent" | "rating" | [string, string][];
type Column = [name: string, kind: Kind];
export type Prebuilt = { name: string; icon: "tasks" | "calendar" | "person" | "people" | "money" | "trend"; columns: Column[]; sums?: string[] };
export type Category = { label: MessageKey; heading: string; tables: Prebuilt[] };

// The original's chips' fills, by how they look (check-colors: data — they are written into the file).
const blue = "BFE1F6", yellow = "FFE5A0", red = "FFCFC9", green = "D4EDBC", purple = "E6CFF2", lilac = "C6C9F5"; // check-colors: data
const orange = "FFC8AA", grey = "E6E6E6", teal = "C6E7E3", navy = "A9B8D8", sand = "E8DCCB", pink = "F8C9E6"; // check-colors: data
const status: [string, string][] = [["notStarted", blue], ["inProgress", yellow], ["blocked", red], ["done", green]];
const priority: [string, string][] = [["P0", teal], ["P1", navy], ["P2", lilac], ["P3", green]];
const four = (word: string, fills = [navy, lilac, teal, blue]): [string, string][] => fills.map((fill, at) => [`${word}#${at + 1}`, fill]);
const teams = four("team", [lilac, navy, teal, blue]);
const note: Column = ["notes", "text"];

export const categories: Category[] = [
  { label: "prebuilt.events", heading: "5B3F86", tables: [ // check-colors: data
    { name: "eventTasks", icon: "tasks", columns: [["task", "text"], ["status", status], ["owner", "person"], ["stage", [["preEvent", lilac], ["dayOf", purple], ["postEvent", lilac]]], ["dueDate", "date"], note] },
    { name: "eventSchedule", icon: "calendar", columns: [["activity", "text"], ["activityType", four("activity", [blue, lilac, purple])], ["startTime", "dateTime"], ["endTime", "dateTime"], ["location", "place"], ["owner", "person"], note] },
    { name: "eventAttendeeList", icon: "person", columns: [["name", "person"], ["address", "place"], ["phone", "text"], ["rsvpStatus", [["accepted", green], ["awaitingResponse", yellow], ["declined", red]]], note] },
    { name: "eventVendorList", icon: "person", columns: [["vendor", "text"], ["contact", "person"], ["vendorType", [["venue", lilac], ["food", purple], ["activity", lilac], ["transport", blue]]], ["address", "place"], ["phone", "text"], ["website", "text"], note] },
    { name: "eventBudget", icon: "money", columns: [["expenseDetails", "text"], ["category", [["venue", lilac], ["food", purple], ["activity", lilac], ["transport", blue]]], ["budget", "money"], ["cost", "money"], ["transactionDate", "date"], ["paidBy", "person"], note] },
  ] },
  { label: "prebuilt.customers", heading: "B7403B", tables: [ // check-colors: data
    { name: "customerContacts", icon: "person", columns: [["name", "person"], ["company", "text"], ["account", four("account", [grey, sand, navy, sand])], ["role", "text"],
      ["department", [["hr", purple], ["sales", red], ["marketing", pink], ["R&D", lilac], ["finance", purple], ["engineering", orange]]], ["phone", "text"], note] },
    { name: "customerOpportunities", icon: "people", columns: [["opportunity", "text"], ["name", "person"], ["stage", [["prospect", red], ["pitching", orange], ["qualifiedLead", purple], ["proposalSent", lilac], ["closed", red]]],
      ["expectedValue", "money"], ["relationshipOwner", "person"], ["probability", "percent"], note] },
  ] },
  { label: "prebuilt.projects", heading: "4A5C4E", tables: [ // check-colors: data
    { name: "projectTasks", icon: "tasks", columns: [["task", "text"], ["priority", priority], ["owner", "person"], ["status", status], ["startDate", "date"], ["endDate", "date"], ["keyNotes", "text"], ["deliverables", "file"], note] },
    { name: "projectResources", icon: "people", columns: [["name", "person"], ["role", "text"], ["status", [["fullTime", green], ["partTime", yellow], ["onLeave", blue]]], ["hoursWeek", "number"], ["totalHours", "number"], ["allocatedHours", "number"], ["capacity", "percent"], note] },
    { name: "officeHours", icon: "trend", columns: [["meetingDate", "dateTime"], ["category", [["topicA", navy], ["topicB", green], ["topicC", navy]]], ["description", "text"], ["attendees", "person"],
      ["status", [["notStarted", blue], ["met", green], ["inProgress", yellow], ["postponed", orange], ["cancelled", red]]], ["docs", "file"], note] },
  ] },
  { label: "prebuilt.travel", heading: "3E4C7A", tables: [ // check-colors: data
    { name: "travelItinerary", icon: "calendar", columns: [["startDate", "date"], ["endDate", "date"], ["activity", "text"], ["location", "place"], ["category", [["travel", blue], ["dining", green], ["freeTime", lilac]]], ["people", "person"], note] },
    { name: "travelBudget", icon: "money", columns: [["date", "date"], ["cost", "text"], ["totalCost", "money"], ["status", [["paid", green], ["unpaid", red]]], ["groupMembers", "person"], ["costPerPerson", "money"], ["paidBy", "person"], note] },
    { name: "transportation", icon: "trend", columns: [["traveler", "person"], ["startLocation", "place"], ["destination", "place"], ["details", "text"], ["departure", "dateTime"], ["arrival", "dateTime"],
      ["status", [["booked", green], ["notBooked", red]]], note] },
  ] },
  { label: "prebuilt.roadmap", heading: "3B4673", tables: [ // check-colors: data
    { name: "productPrioritization", icon: "trend", columns: [["feature", "text"], ["category", four("category", [navy, lilac, blue, lilac])], ["status", [["notStarted", blue], ["inProgress", yellow], ["blocked", red], ["launched", green]]], ["owner", "person"],
      ["size", [["XS", blue], ["S", sand], ["M", sand], ["L", navy], ["XL", navy], ["XXL", grey]]], ["launch", [["q1", blue], ["q2", green], ["q3", lilac], ["q4", navy]]], note] },
    { name: "productTeamList", icon: "person", columns: [["teamMember", "person"], ["team", teams], ["role", "text"], ["status", [["free", green], ["hasBandwidth", yellow], ["allocated", blue]]], note] },
  ] },
  { label: "prebuilt.inventory", heading: "5F6B78", tables: [ // check-colors: data
    { name: "inventoryTracker", icon: "trend", columns: [["itemID", "text"], ["itemName", "text"], ["type", four("category", [grey, sand, navy, sand])], ["price", "money"], ["stock", "number"],
      ["status", [["inStock", green], ["temporarilyUnavailable", yellow], ["reorder", pink], ["outOfStock", red]]], note] },
    { name: "inventoryVendorList", icon: "person", columns: [["vendor", "text"], ["vendorType", four("type", [sand, navy, sand])], ["contact", "person"], ["address", "place"], ["website", "text"],
      ["reliability", [["5Stars", teal], ["4Stars", navy], ["3Stars", green], ["2Stars", blue], ["1Star", green]]], note] },
    { name: "purchaseOrders", icon: "tasks", sums: ["cost"], columns: [["priority", [["P0", grey], ["P1", sand], ["P2", navy], ["P3", sand]]], ["order", "text"], ["category", four("category", [teal, navy, green, blue])],
      ["status", [["ordered", yellow], ["approved", orange], ["shipped", blue], ["delivered", green]]], ["orderDate", "date"], ["arrivalDate", "date"], ["cost", "money"], ["assignee", "person"], note] },
    { name: "salesOrders", icon: "tasks", sums: ["price"], columns: [["priority", [["P0", grey], ["P1", sand], ["P2", navy], ["P3", sand]]], ["order", "text"],
      ["product", [["productA", teal], ["productB", navy], ["productC", green], ["productD", blue]]], ["status", [["received", red], ["accepted", pink], ["inProgress", yellow], ["shipped", blue], ["delivered", green]]],
      ["orderDate", "date"], ["price", "money"], ["salesChannel", [["online", blue], ["inStore", navy], ["phone", lilac]]], ["assignee", "person"], note] },
  ] },
  { label: "prebuilt.recruiting", heading: "3B6B53", tables: [ // check-colors: data
    { name: "recruitingCandidates", icon: "person", columns: [["candidate", "person"], ["stage", [["hired", blue], ["interviewing", teal], ["decisionNeeded", navy], ["notHired", navy]]], ["role", "text"], ["team", teams],
      ["resume", "file"], ["interviewer", "person"], ["score", "rating"], note] },
    { name: "openRoles", icon: "trend", columns: [["priority", priority], ["position", "text"], ["team", teams], ["location", "place"], ["status", [["hiring", green], ["closed", red]]], ["postedDate", "date"], ["daysSincePosted", "number"], note] },
    { name: "hiringBudget", icon: "money", sums: ["availableBudget"], columns: [["position", "text"], ["status", [["hiring", green], ["closed", red]]], ["availableBudget", "money"], ["startDate", "date"], note] },
  ] },
  { label: "prebuilt.team", heading: "5A63C7", tables: [ // check-colors: data
    { name: "teamGoals", icon: "people", columns: [["goal", "text"], ["priority", priority], ["owner", "person"], ["status", [["delayed", red], ["atRisk", yellow], ["onTrack", green]]], ["startDate", "date"], ["endDate", "date"],
      ["relatedFiles", "file"], note] },
    { name: "teamBudget", icon: "money", sums: ["incomeActual", "incomePlanned", "expensesActual", "expensesPlanned", "monthEndBudget"],
      columns: [["month", Array.from({ length: 12 }, (_, at): [string, string] => [`month#${at + 1}`, [blue, teal, teal, blue, lilac, green][at % 6]])], ["incomeActual", "money"], ["incomePlanned", "money"],
        ["expensesActual", "money"], ["expensesPlanned", "money"], ["status", [["underBudget", green], ["onBudget", yellow], ["overBudget", red]]], ["monthEndBudget", "money"], ["approved", "person"], ["relatedFiles", "file"], note] },
    { name: "teamResourcePlanning", icon: "person", columns: [["name", "person"], ["role", "text"], ["hoursWeek", "number"], ["totalHours", "number"], ["allocatedHours", "number"], ["capacity", "percent"], note] },
  ] },
  { label: "prebuilt.marketing", heading: "9B3B47", tables: [ // check-colors: data
    { name: "contentTracker", icon: "trend", columns: [["content", "text"], ["type", [["email", blue], ["socialMedia", pink], ["TV", red], ["blogPost", lilac], ["all", pink]]], ["details", "text"], ["owner", "person"],
      ["status", [["new", blue], ["inProgress", yellow], ["inReview", orange], ["published", pink], ["stopped", red], ["paused", green]]], ["postedDate", "date"], ["file", "file"], note] },
    { name: "campaignTracker", icon: "trend", columns: [["campaign", "text"], ["type", four("type", [blue, pink, red])], ["owner", "person"], ["status", [["planning", yellow], ["development", blue], ["inReview", pink], ["pending", orange], ["published", green]]],
      ["startDate", "date"], ["endDate", "date"], ["assets", "file"], note] },
    { name: "campaignResults", icon: "trend", columns: [["campaign", "text"], ["status", [["past", blue], ["current", pink], ["upcoming", red]]], ["cost", "money"], ["impressions", "number"], ["conversions", "number"],
      ["nextStep", [["analyze", blue], ["pause", pink], ["stop", red], ["continue", green]]], note] },
  ] },
];

/**
 * A word of the tables in the screens' language: a key of theirs ("notStarted"), one numbered ("team#2"), a month
 * ("month#1", as the language names it), or one the same in every language ("P0", "XS").
 */
export function say(word: string): string {
  const numbered = /^(.+)#(\d+)$/u.exec(word);
  if (numbered?.[1] === "month") return new Intl.DateTimeFormat(document.documentElement.lang || undefined, { month: "long" }).format(new Date(2000, Number(numbered[2]) - 1, 1));
  if (numbered) return `${say(numbered[1])} ${numbered[2]}`;
  return /^[a-z0-9]/u.test(word) ? t(`pb.${word}` as MessageKey) : word;
}

/** The number formats each kind of value is shown in, as the original's read in the workbook's locale (sheetLocale.ts): money its currency's. */
const formatsNow = (): Partial<Record<Exclude<Kind, unknown[]>, string>> => {
  const { date, tableDateTime, currency } = sheetFormats();
  return { date, dateTime: tableDateTime, money: currency, number: "#,##0", percent: "0%" };
};
const letters = (n: number) => {
  let word = "";
  for (let at = n + 1; at > 0; at = Math.floor((at - 1) / 26)) word = String.fromCharCode(65 + ((at - 1) % 26)) + word;
  return word;
};
const at = (cell: string) => {
  const [, column = "A", row = "1"] = /^([A-Z]+)(\d+)$/u.exec(cell) ?? [];
  return { column: [...column].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1, row: Number(row) };
};

/** Puts the table in from the cell chosen, as the original's Insert does: fourteen rows to fill, thirteen above a foot that sums. */
export async function insertPrebuilt(run: Engine, table: Prebuilt, category: Category): Promise<void> {
  type Inspected = { activeCell?: string; activeSheet?: number; sheets?: { name: string; tables?: { name: string }[] }[] };
  const { activeCell = "A1", activeSheet = 0, sheets = [] } = ((await run("document.inspect").catch(() => null)) ?? {}) as Inspected;
  const sheet = sheets[activeSheet]?.name;
  const start = at(activeCell);
  const rows = table.sums ? 13 : 14;
  const cell = (column: number, row: number) => `${letters(start.column + column)}${start.row + row}`;
  const values = [table.columns.map(([name]) => say(name)), ...Array.from({ length: rows }, (_, row) =>
    table.columns.map(([, kind]) => (Array.isArray(kind) && row < kind.length ? say(kind[row][0]) : "")))];
  const range = `${cell(0, 0)}:${cell(table.columns.length - 1, rows)}`;
  const taken = new Set(sheets.flatMap(({ tables = [] }) => tables.map(({ name }) => name)));
  const named = say(table.name).replace(/[^\p{L}\p{N}]+/gu, "_");
  let name = named;
  for (let n = 2; taken.has(name); n += 1) name = `${named}_${n}`;
  await together({ execute: run }, [["range.setValues", { sheet, range: cell(0, 0), values, parse: false }], ["insert.table", { sheet, range, header: true, style: "TableStyleLight1", name }],
    ["selection.set", { range: cell(0, 0) }]]);
  // What only looks as the original's is done where the engine takes it, the table itself being put in all the same, and in its sheet whatever sheet is shown by then.
  const calls: Call[] = [];
  const formats = formatsNow();
  const soft = (command: string, params: object) => void calls.push([command, { sheet, ...params }]);
  soft("home.fillColor", { range: `${cell(0, 0)}:${cell(table.columns.length - 1, 0)}`, color: `#${category.heading}` });
  soft("home.fontColor", { range: `${cell(0, 0)}:${cell(table.columns.length - 1, 0)}`, color: "#FFFFFF" }); // check-colors: data
  for (const [column, [header, kind]] of table.columns.entries()) {
    const body = `${cell(column, 1)}:${cell(column, rows)}`;
    // Wide enough for its heading and the dropdown's mark beside it, as the original's columns are.
    soft("home.columnWidth", { cols: `${letters(start.column + column)}:${letters(start.column + column)}`, width: Math.max(120, say(header).length * 13 + 56) });
    if (Array.isArray(kind)) {
      soft("data.validation", { range: body, type: "list", formula1: kind.map(([word]) => say(word)).join(","), dropdown: true });
      for (const [word, fill] of kind) soft("home.conditionalFormat", { range: body, rule: { type: "cellIs", operator: "equal", value: say(word), style: { fill: `#${fill}` } } });
    } else if (formats[kind]) soft("home.numberFormat", { range: body, code: formats[kind] });
  }
  if (table.sums) {
    soft("table.totalRow", { table: name, on: true });
    // The original's foot sums those columns alone, with no word before them.
    for (const [column] of table.columns) soft("table.totalFunction", { table: name, column: say(column), function: table.sums.includes(column) ? "sum" : "none" });
    if (!table.sums.includes(table.columns[0][0])) soft("range.setValues", { range: cell(0, rows + 1), values: [[""]], parse: false });
  }
  await together({ execute: (command, params) => run(command, params).catch(() => undefined) }, calls);
}
