import { personValue, storePersonValue } from "./browserStorage";
import { localFirstProductCache } from "./localFirstProductCache";
import { localLockOnlineOnly } from "./localLock";
import { serverIdentity, serverScopedName } from "./serverOrigin";
import { templatePartOf, type TemplateHolding, type TemplatePart, type TemplatePartNow } from "./templateParts";

// The database templates' changes the server may lack, as this device keeps
// them (templateDraftSend.ts writes them and sends them): in this tab, and in
// one record of the person's, which goes with their copies. What lets those
// copies go counts them first, as it does every change kept here
// (deviceSignOutData.ts; 2026-12-13: a template's title written away from the
// server was gone with a sign-out that asked nothing).

/** One part of a template a person changed (templateParts.ts), as it is kept until the server answers it. */
export type TemplateDraft = TemplatePartNow & {
  templateId: string;
  /** The page holding the database and its data source, whose settings hold the template. */
  pageId: string;
  dataSourceId: string;
  keptAt: number;
};
type AnsweredPart = Pick<TemplateDraft, "templateId" | "part" | "keptAt">;
type KeptTemplateDrafts = {
  version: 2; serverKey: string; drafts: TemplateDraft[];
  /** The parts whose changes the server answered lately, each with when the last one answered was kept. */
  answered: AnsweredPart[];
};
// A change as it was kept before by the whole of what the editor held.
type WholeTemplateDraft = Pick<TemplateDraft, "templateId" | "pageId" | "dataSourceId" | "keptAt"> & { patch: TemplateHolding };

// Kept beside the record in the clear, nothing of the changes in it: whether
// it holds any, for a tab the passphrase lock keeps from opening it. Set as
// the record is written, so a tab without it leaves the note as it is.
const KEPT_NOTE = "leafen:template-drafts-kept";

const prefixOf = (userId: string) => `${userId}\u0000`;
export const templateDraftKey = (userId: string, templateId: string) => `${prefixOf(userId)}${templateId}`;
const partName = ({ templateId, part }: Pick<TemplateDraft, "templateId" | "part">) => `${templateId}\u0000${part}`;
/** What a template's changed part is held under in this tab, beside the template's others. */
export const templateDraftPartKey = (userId: string, draft: Pick<TemplateDraft, "templateId" | "part">) => `${prefixOf(userId)}${partName(draft)}`;

/** The changes this tab holds, each under its person, template and part (templateDraftPartKey). */
export const templateDraftsHere = new Map<string, TemplateDraft>();

const ofPerson = (userId: string) => [...templateDraftsHere].flatMap(([key, draft]) => key.startsWith(prefixOf(userId)) ? [draft] : []);

// The record is one for every tab of the browser, and a tab knows its own
// changes alone — none an earlier page or another tab kept, until it read
// them: a write puts this tab's changes into what the record holds then, the
// later one of a template's part, and takes out only those the server answered
// (2026-12-13: a template's title written with the server out of reach, the
// page reloaded and another template changed, was gone: the record was
// written over with the second alone, and so by two tabs).

// What the server answered and the record wasn't told yet, each under its person, template and part.
const answeredHere = new Map<string, AnsweredPart>();
// As many answers as the record remembers, for a tab still holding an older change of one (templateDraftsNow).
const ANSWERED_KEPT = 256;
const RECORD_WAIT_MS = 2_000;

// The record is read and written again by one tab at a time, for a while: a tab stopped with it holds up no other.
async function oneTabAtATime(userId: string, work: () => Promise<void>): Promise<void> {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (!locks) return work();
  let had = false;
  try {
    await locks.request(`${serverScopedName("leafen:template-drafts")}:${userId}`, { signal: AbortSignal.timeout(RECORD_WAIT_MS) }, () => {
      had = true;
      return work();
    });
  } catch (error) {
    if (had) throw error;
    await work();
  }
}

const named = (entry: Pick<TemplateDraft, "templateId" | "part">) => typeof entry?.templateId === "string" && typeof entry.part === "string";

// A change kept by the whole of what its editor held is each part of it: which of them its person changed, it doesn't say.
function partsOfWhole({ patch, ...of }: WholeTemplateDraft): TemplateDraft[] {
  const parts: TemplatePart[] = ["icon", "name", "title", ...Object.keys(patch.properties ?? {}).map((id): TemplatePart => `property:${id}`)];
  return parts.map((part) => ({ ...of, ...templatePartOf(patch, part) }));
}

const recordOf = (stored: unknown): KeptTemplateDrafts => {
  const record = stored as (Omit<KeptTemplateDrafts, "version" | "drafts"> & { version: number; drafts: (TemplateDraft | WholeTemplateDraft)[] }) | undefined | null;
  if (!record || (record.version !== 1 && record.version !== 2) || record.serverKey !== serverIdentity() || !Array.isArray(record.drafts)) {
    return { version: 2, serverKey: serverIdentity(), drafts: [], answered: [] };
  }
  const drafts = record.drafts.filter((draft) => typeof draft?.templateId === "string" && typeof draft.pageId === "string" && typeof draft.dataSourceId === "string")
    .flatMap((draft) => "part" in draft ? [draft] : draft.patch && typeof draft.patch === "object" ? partsOfWhole(draft) : []);
  return { version: 2, serverKey: record.serverKey, drafts: drafts.filter(named),
    answered: Array.isArray(record.answered) ? record.answered.filter(named) : [] };
};

// The record with the changes this tab holds and what it heard answered: of a part's changes the later one, none up to the last answered.
function recordWith(record: KeptTemplateDrafts, held: readonly TemplateDraft[], heard: readonly AnsweredPart[]): KeptTemplateDrafts {
  const answered = new Map<string, AnsweredPart>();
  for (const entry of [...record.answered, ...heard]) {
    if (entry.keptAt >= (answered.get(partName(entry))?.keptAt ?? 0)) answered.set(partName(entry), entry);
  }
  const drafts = new Map<string, TemplateDraft>();
  for (const draft of [...record.drafts, ...held]) {
    const name = partName(draft);
    if (draft.keptAt > (answered.get(name)?.keptAt ?? 0) && draft.keptAt >= (drafts.get(name)?.keptAt ?? 0)) drafts.set(name, draft);
  }
  return { version: 2, serverKey: record.serverKey, drafts: [...drafts.values()],
    answered: [...answered.values()].sort((left, right) => right.keptAt - left.keptAt).slice(0, ANSWERED_KEPT) };
}

// One write at a time, the last one again when changes came while one was written.
let writing: Promise<void> | null = null;
const writeAgain = new Set<string>();

/** Writes the person's changes this tab holds down on the device, among those other tabs kept. */
export function persistTemplateDrafts(userId: string): void {
  if (writing) {
    writeAgain.add(userId);
    return;
  }
  const prefix = prefixOf(userId);
  const heard = [...answeredHere].filter(([key]) => key.startsWith(prefix));
  writing = oneTabAtATime(userId, () => localFirstProductCache.templateDrafts.change(userId, (stored) => {
    const record = recordWith(recordOf(stored), ofPerson(userId), heard.map(([, answered]) => answered));
    storePersonValue(KEPT_NOTE, record.drafts.length ? "1" : null, { userId });
    return record;
  })).then(() => {
    for (const [key, answered] of heard) if (answeredHere.get(key) === answered) answeredHere.delete(key);
  }, () => undefined).finally(() => {
    writing = null;
    const [next] = writeAgain;
    if (next !== undefined) {
      writeAgain.delete(next);
      persistTemplateDrafts(next);
    }
  });
}

/** Lets changes go that the server answered — taken, or refused — and what was kept of each part before it, in every tab. */
export function templateDraftsAnswered(userId: string, drafts: readonly TemplateDraft[]): void {
  for (const draft of drafts) {
    const key = templateDraftPartKey(userId, draft), { templateId, part, keptAt } = draft;
    if (templateDraftsHere.get(key)?.keptAt === keptAt) templateDraftsHere.delete(key);
    if (keptAt > (answeredHere.get(key)?.keptAt ?? 0)) answeredHere.set(key, { templateId, part, keptAt });
  }
  persistTemplateDrafts(userId);
}

// The latest time a change was kept at that this tab knows of: the next one is later, the clock set back meanwhile too.
let lastKeptAt = 0;

/** When a change kept now is kept: after every one this tab made or read. */
export function nextKeptAt(): number {
  lastKeptAt = Math.max(lastKeptAt + 1, Date.now());
  return lastKeptAt;
}

async function readRecord(userId: string): Promise<KeptTemplateDrafts> {
  const record = recordOf(await localFirstProductCache.templateDrafts.read(userId));
  for (const { keptAt } of [...record.drafts, ...record.answered]) lastKeptAt = Math.max(lastKeptAt, keptAt);
  return record;
}

/** The person's changes written down on the device, from an earlier tab too; throws when they can't be read. */
export async function readKeptTemplateDrafts(userId: string): Promise<TemplateDraft[]> {
  return (await readRecord(userId)).drafts;
}

/**
 * Changes this tab holds, as the browser's tabs have them now: a later one of
 * the part kept in another tab in its place, and none the server answered, or
 * a later one of, there. As they are here when that can't be read.
 */
export async function templateDraftsNow(userId: string, drafts: readonly TemplateDraft[]): Promise<TemplateDraft[]> {
  const record = await readRecord(userId).catch(() => null);
  return drafts.flatMap((draft) => {
    const of = (entry: Pick<TemplateDraft, "templateId" | "part">) => partName(entry) === partName(draft);
    const later = record?.drafts.find((entry) => of(entry) && entry.keptAt > draft.keptAt);
    if (later) return [later];
    return record?.answered.some((entry) => of(entry) && entry.keptAt >= draft.keptAt) ? [] : [draft];
  });
}

/** How many templates have changes here the server hasn't answered; throws when that can't be read. */
export async function countKeptTemplateDrafts(userId: string): Promise<number> {
  return new Set(recordWith(await readRecord(userId), ofPerson(userId), []).drafts.map(({ templateId }) => templateId)).size;
}

/** Whether such changes lie here behind the passphrase lock, which this tab goes on without (online only). */
export function templateDraftsLockedAway(userId: string): boolean {
  return localLockOnlineOnly(userId) && personValue(KEPT_NOTE, { userId }) !== null;
}

/** Lets the person's changes go from this tab, as their copies go from the device: none is sent at their next sign-in here. */
export function forgetTemplateDrafts(userId: string): void {
  for (const held of [templateDraftsHere, answeredHere]) for (const key of [...held.keys()]) if (key.startsWith(prefixOf(userId))) held.delete(key);
  storePersonValue(KEPT_NOTE, null, { userId });
}
