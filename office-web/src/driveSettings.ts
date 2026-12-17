// The person's drive settings as the office's screens read them: one reading
// on its way, which whoever asks meanwhile takes — the page's light or dark
// (appearance.ts) and, as an editor starts, its Share button (ShareButton.tsx)
// or, as a home starts, whether its menus offer Hangul files (api.ts) —,
// where a browser has only six requests out at once to the server over
// HTTP/1.1. One who asks as a page starts takes a reading the page made a
// moment before; a setting the person changes drops what was read.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";

/** What the office's screens read of the drive's settings. */
export type DriveSettings = {
  appearance?: "light" | "dark" | "system";
  hangulFiles?: boolean | null;
  organization?: { highlightExternalFiles?: boolean };
  /** The editors' View toggles the person keeps, by kind (menus/viewKept.ts). */
  officeView?: Partial<Record<"docx" | "xlsx" | "pptx", Record<string, boolean>>>;
};

/** How old a reading one asking as a page starts takes, in ms. */
export const STARTING = 5_000;

let kept: { at: number; settled: boolean; settings: Promise<DriveSettings> } | null = null;

/** The person's drive settings: the reading on its way, or one asked for at most `within` ms ago, else read now. */
export function driveSettings(within = 0): Promise<DriveSettings> {
  if (kept && (!kept.settled || performance.now() - kept.at <= within)) return kept.settings;
  const read = {
    at: performance.now(),
    settled: false,
    settings: fetchSignedIn("/drive/v3/settings").then(async (response) => {
      if (!response.ok) throw new Error(`the drive's settings didn't come (${response.status})`);
      return (await response.json()) as DriveSettings;
    }),
  };
  read.settings.then(() => (read.settled = true), () => {
    read.settled = true;
    if (kept === read) kept = null;
  });
  kept = read;
  return read.settings;
}

/** The person changed one of their drive settings: what was read of them is read anew. */
export function settingsChanged(): void {
  kept = null;
}

/** The person's own default styles for documents, as the document editor writes them (menus/wordStyles.ts); null for none. */
export async function documentStyles(): Promise<unknown> {
  const answer = await fetchSignedIn("/drive/v3/settings?fields=documentStyles");
  if (!answer.ok) throw new Error(`the drive's settings didn't come (${answer.status})`);
  return ((await answer.json()) as { documentStyles?: unknown }).documentStyles ?? null;
}

/** Keeps the person's own default styles for documents, or forgets them with null. */
export async function keepDocumentStyles(styles: unknown): Promise<void> {
  const answer = await fetchSignedIn("/drive/v3/settings", { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ documentStyles: styles }) });
  if (!answer.ok) throw new Error(`the styles weren't kept (${answer.status})`);
  settingsChanged();
}
