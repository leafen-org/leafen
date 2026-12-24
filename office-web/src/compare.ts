// Tools › Compare documents: the document compared with another of the drive
// makes a third, named for both, which holds the other's differences from this
// one as changes suggested by the person named. The third is a copy of this
// one; its editor, as the person who asked for it first opens it, marks the
// differences from the other, handed to the word processor as the file it is:
// in its words and its formatting, in its tables too, read with the changes
// suggested in it taken as made. Which document it is compared with stands in
// that person's own browser and nowhere else: the other is read as them and
// written into a file others may read, so what a shared file says of itself is
// never followed — whoever may change a file could name in it one only its next
// reader may open. Its comments come along where asked: each put on the same
// words in the comparison (docxComments.ts), as whose it is and when it was
// written in its own document: a name that file has, by which nobody of this
// server is looked up or told.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { changeKept, readKept } from "@leafen/shared-web/writtenHere";
import { asName } from "@leafen/shared-web/countedWords";
import { base64Of } from "./base64";
import { docxComments, withoutCommentMarks } from "./docxComments";
import { sameHeaders } from "./docxHeaders";
import { t } from "./i18n";
import { aside, type Call, type Control } from "./engineCalls";
import { commentsMayCome } from "./menus/pageClear";
import { engineBase, forEngine } from "./packages";
import { Refusal, refusalOf, Said } from "./refusals";
import { fileKeptShut, officeShut } from "./shutFiles";
import type { FileChange, FileResource } from "./filesWire.generated";

const fileAt = (id: string) => `/drive/v3/files/${encodeURIComponent(id)}`;
const stem = (name: string) => name.replace(/\.docx$/i, "");

/**
 * A comparison asked for in this browser and not made yet: who asked, the version its copy was made with, and what
 * with. Kept on the disk before the comparison is answered (shared-web writtenHere.ts): in localStorage, which Chrome
 * writes to the disk a while later, a browser killed within the minute took it, and the comparison opened unmarked.
 */
type Waiting = { person: string; version: string; other: string; author: string; comments: boolean; asked: number };
const NAME = "leafen-office-comparisons";
/** Where an earlier version kept them, taken in as they are next read. */
const keptBefore = "leafen:office:comparisons";
/** One never opened is let go of after this long. */
const waitsFor = 30 * 86_400_000;
const fresh = ({ asked }: Waiting) => Date.now() - asked < waitsFor;

async function waiting(): Promise<Record<string, Waiting>> {
  let before: Record<string, Waiting> = {};
  try {
    before = JSON.parse(window.localStorage.getItem(keptBefore) ?? "{}") as Record<string, Waiting>;
  } catch {
    // Nothing to take in.
  }
  if (Object.keys(before).length && (await changeKept<Waiting>(NAME, "", (all) => void Object.assign(all, before, { ...all })))) {
    window.localStorage.removeItem(keptBefore);
  }
  return Object.fromEntries(Object.entries(await readKept<Waiting>(NAME, "")).filter(([, one]) => fresh(one)));
}
/** The comparison is made and the drive has it, or there is nothing to make: it waits no longer, nor any never opened. */
function comparisonDone(fileId: string) {
  void changeKept<Waiting>(NAME, "", (all) => {
    for (const [id, one] of Object.entries(all)) if (id === fileId || !fresh(one)) delete all[id];
  });
}

/** An ISO 8601 date and time, which is all the word processor takes. */
const dated = (date: string) => /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:(?:\.\d+)?(?:Z|[+-]\d\d:\d\d))?$/u.test(date);
/** A comment of another document, as the word processor takes one in: its writer's name and time, where that file names one. */
const carried = ({ text, author, date, dateUtc }: { text: string; author: string; date: string; dateUtc: string }) =>
  author ? { text, author, ...(dated(date) && { date }), ...(dated(dateUtc) && { dateUtc }) } : { text };

/** Says of a document that can't be read, or is too long to be compared, that it is so: the drive reads its words as it would to search it. */
async function readable(id: string): Promise<void> {
  const words = await fetchSignedIn(`${fileAt(id)}/export?mimeType=text%2Fplain&supportsAllDrives=true`);
  if (!words.ok) throw await refusalOf(words);
  void words.body?.cancel();
  if (words.headers.has("X-Leafen-Text-Cut")) throw new Said(t("compare.tooLong"));
}
/** A document as the file it is. */
async function fileOf(id: string): Promise<Uint8Array> {
  const file = await fetchSignedIn(`${fileAt(id)}?alt=media&supportsAllDrives=true`);
  if (!file.ok) throw await refusalOf(file);
  return new Uint8Array(await file.arrayBuffer());
}

/** Whether a password keeps a document shut. */
const shutByPassword = async (id: string): Promise<boolean> => {
  const [base, bytes] = await Promise.all([engineBase(), fileOf(id)]);
  return base !== null && officeShut(base, bytes);
};

/** Whether a document is in Word's older format, whatever its name says: its comments aren't read (docxComments.ts reads a zip's). */
async function older(id: string): Promise<boolean> {
  const response = await fetchSignedIn(`${fileAt(id)}?alt=media&supportsAllDrives=true`, { headers: { Range: "bytes=0-1" } });
  if (!response.ok) throw await refusalOf(response);
  const reader = response.body?.getReader();
  const start = (await reader?.read())?.value;
  void reader?.cancel();
  return !(start?.[0] === 0x50 && start[1] === 0x4b);
}

/**
 * Makes the comparison of a document with another, for the person asking: its copy, named for both, to be marked as they
 * first open it here; whether the other's comments, asked for, can't come along; and whether their headers or footers
 * differ, which a comparison leaves as this document has them, or can't be read to tell.
 */
export async function prepareComparison({ fileId, name, other, person, author, comments }: {
  fileId: string; name: string; other: { id: string; name: string }; person: string; author: string; comments: boolean;
}): Promise<{ id: string; uncommented: boolean; unheaded: boolean }> {
  // Said here where it can't be read whole, before there is a comparison with nothing in it.
  await readable(other.id).catch(async (error: unknown) => {
    // One a password keeps shut can be compared from its own page, where it is open: not where this one is shut too.
    if (await shutByPassword(other.id).catch(() => false)) throw new Said(t(fileKeptShut() ? "compare.bothShut" : "compare.shut"));
    throw error;
  });
  const uncommented = comments && (await older(other.id));
  const headed = Promise.all([fileOf(fileId), fileOf(other.id)]).then(([one, two]) => sameHeaders(one, two)).catch(() => false);
  const query = new URLSearchParams({ supportsAllDrives: "true", fields: "id,headRevisionId" });
  const response = await fetchSignedIn(`${fileAt(fileId)}/copy?${query}`, {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: `${asName(t("compare.named", { first: stem(name), second: stem(other.name) }))}.docx` } satisfies FileChange),
  });
  if (!response.ok) throw await refusalOf(response);
  const { id, headRevisionId } = (await response.json()) as Pick<FileResource, "id"> & Required<Pick<FileResource, "headRevisionId">>;
  await waiting();
  await changeKept<Waiting>(NAME, "", (all) => void (all[id] = { person, version: headRevisionId, other: other.id, author, comments: comments && !uncommented, asked: Date.now() }));
  return { id, uncommented, unheaded: !(await headed) };
}

/**
 * Marks the differences a comparison the person asked for here holds, where
 * the file is still as it was made. Until the drive has them it stays
 * waiting, so one closed before that is made again as it is next opened.
 */
export async function makeComparison(fileId: string, person: string, control: Control, saves: { changed: () => void; settle: () => Promise<boolean> }): Promise<void> {
  const asked = (await waiting())[fileId];
  if (!asked || asked.person !== person) return;
  const facts = await fetchSignedIn(`${fileAt(fileId)}?supportsAllDrives=true&fields=headRevisionId`);
  if (!facts.ok) throw await refusalOf(facts);
  if (((await facts.json()) as Pick<FileResource, "headRevisionId">).headRevisionId !== asked.version) return comparisonDone(fileId);
  const other = await fileOf(asked.other).catch((error: unknown) => {
    // One they may no longer open or that is gone is said once and not waited for.
    if (error instanceof Refusal && (error.status === 403 || error.status === 404)) comparisonDone(fileId);
    throw error;
  });
  // Neither document's comments are compared: the word processor takes their marks for words, and the word a comment is
  // on would read as changed. The comparison's own copy has the first's still; the other's come after, where asked for.
  const uncommented = async () => {
    if (((await control.execute("review.comments")) as unknown[]).length) await control.execute("review.deleteComment", { all: true });
  };
  await uncommented();
  const cleared = await withoutCommentMarks(other), base = await engineBase();
  const compared = (base && (await forEngine(base, "docx", cleared))) || cleared;
  // The name says what the bytes are; one kept in Word's older format is told by them.
  await control.execute("review.compare", { path: "compared.docx", data: await base64Of(new Blob([compared as BlobPart])), author: asked.author || undefined });
  if (asked.comments) {
    const comments = (await docxComments(other)).filter((comment) => comment.on);
    // A comment whose words the comparison hasn't is left out, as words it isn't on can't carry it.
    const there = await aside(control, comments.map((comment): Call[] => [["select.text", { text: comment.on }]]));
    await aside(control, comments.filter((_, n) => there[n]?.[0]).map((comment): Call[] => [["select.text", { text: comment.on }], ["review.newComment", carried(comment)]]));
  }
  commentsMayCome();
  saves.changed();
  if (await saves.settle()) comparisonDone(fileId);
}
