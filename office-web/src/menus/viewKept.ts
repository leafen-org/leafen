// The editors' View toggles that are the person's and not the file's — a
// document's print layout, ruler and non-printing characters, a workbook's
// formula bar, a presentation's ruler, speaker notes and slides down the side
// —, kept with their account for each kind (the drive's settings, officeView)
// and put back as an editor opens a file, the same over a reload, from file to
// file and on another computer. This browser keeps a copy, which the menus read
// at once and the account's replaces as a file opens. What a file keeps in
// itself, and its editors change for everyone (a sheet's gridlines, a deck's
// guides), stays the file's.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { driveSettings, settingsChanged, STARTING } from "../driveSettings";
import type { Kind } from "../engine";
import type { Control } from "../engineCalls";
import { nowhere } from "./here";
import type { Line } from "./types";

type Kept = Record<string, boolean>;
const kinds: Kind[] = ["docx", "xlsx", "pptx"];
const keptAt = (kind: Kind) => `leafen:office:view:${kind}`;

/** Every kind's toggles this browser keeps. */
const allKept = () => Object.fromEntries(kinds.map((kind) => [kind, keptView(kind)]).filter(([, kept]) => Object.keys(kept).length));

/** Keeps a kind's toggles with the account beside the other kinds' it keeps, or this browser's of every kind; the drive's settings take them all at once. */
async function keepWithAccount(kind?: Kind): Promise<void> {
  const account = kind ? ((await driveSettings(STARTING).catch(() => null))?.officeView ?? {}) : {};
  settingsChanged();
  const officeView = kind ? { ...account, [kind]: keptView(kind) } : allKept();
  await fetchSignedIn("/drive/v3/settings", { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ officeView }) }).catch(() => undefined);
}

/**
 * Takes the toggles the account keeps into this browser, as a file opens: the account's replace a kind's here.
 * An account that keeps none yet takes this browser's, as they were kept before the account kept them.
 */
export async function viewFromAccount(): Promise<void> {
  const settings = await driveSettings(STARTING).catch(() => null);
  if (!settings) return;
  const account = settings.officeView ?? {};
  if (!Object.keys(account).length) {
    if (Object.keys(allKept()).length) void keepWithAccount();
    return;
  }
  for (const kind of kinds) {
    if (!account[kind]) continue;
    try {
      window.localStorage.setItem(keptAt(kind), JSON.stringify(account[kind]));
    } catch {
      // A browser that keeps nothing reads the account's each time.
    }
  }
}

export function keptView(kind: Kind): Kept {
  try {
    return JSON.parse(window.localStorage.getItem(keptAt(kind)) ?? "{}") as Kept;
  } catch {
    return {};
  }
}

export function keepView(kind: Kind, name: string, on: boolean): void {
  try {
    window.localStorage.setItem(keptAt(kind), JSON.stringify({ ...keptView(kind), [name]: on }));
  } catch {
    // A browser that keeps nothing has it with the account alone.
  }
  void keepWithAccount(kind);
}

/** A View line whose side is the person's: once it has run, the side it was turned to is kept as `name`. */
export const keptLine = (kind: Kind, name: string, line: Line): Line => line === "line" ? line : {
  ...line,
  do: async (doing) => {
    const was = Boolean(line.on?.(doing.here?.() ?? nowhere, doing.page));
    await line.do?.(doing);
    keepView(kind, name, !was);
  },
};

/** A presentation's toggles kept, each set by its engine's command; its slides down the side go by the window too (besidePage.ts). */
const deckKept = ["ruler", "notes"];

/** Puts the person's kept View back in an editor that has just opened a file, nothing of the file changed. */
export async function restoreView(kind: Kind, control: Control): Promise<void> {
  await viewFromAccount();
  const kept = keptView(kind);
  if (!Object.keys(kept).length) return;
  if (kind === "docx") {
    const now = (await control.execute("view.state")) as { mode?: string; ruler?: boolean; marks?: boolean };
    if ("printLayout" in kept && kept.printLayout !== (now.mode === "print")) await control.execute(kept.printLayout ? "view.printLayout" : "view.webLayout");
    // The engine's two are toggles.
    for (const name of ["ruler", "marks"] as const) if (name in kept && kept[name] !== Boolean(now[name])) await control.execute(`view.${name}`);
  }
  if (kind === "xlsx" && "formulaBar" in kept) await control.execute("view.formulaBar", { on: kept.formulaBar });
  if (kind === "pptx") for (const name of deckKept) if (name in kept) await control.execute(`view.${name}`, { on: kept[name] });
}
