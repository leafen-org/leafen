// Tools › Compare documents, as the original's: the document compared with
// another of the drive makes a third, named for both, which holds the other's
// differences from this one as changes suggested by the person named. The
// third is a copy of this one; its editor, as the person who asked for it
// first opens it, marks the differences from the other's words as the drive
// reads them. Which document it is compared with stands in that person's own
// browser and nowhere else: the other is read as them and written into a file
// others may read, so what a shared file says of itself is never followed —
// whoever may change a file could name in it one only its next reader may
// open. What the other has apart from its words — its formatting, tables
// — isn't compared: the word processor reads a second file only from a path,
// which a browser doesn't give it. Its comments come along where asked, as
// the original's "Include comments from the selected document": each put on
// the same words in the comparison (docxComments.ts), by the person comparing.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { changeKept, readKept } from "@leafen/shared-web/writtenHere";
import { docxComments } from "./docxComments";
import { t } from "./i18n";
import { together, type Call, type Control } from "./engineCalls";
import { Refusal, refusalOf, Said } from "./refusals";
import type { FileResource } from "./filesWire.generated";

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

/** A document's words as the drive reads them. One so long that it reads only the first of them is compared with none: what it left out would read as taken away. */
async function wordsOf(id: string): Promise<string> {
  const words = await fetchSignedIn(`${fileAt(id)}/export?mimeType=text%2Fplain&supportsAllDrives=true`);
  if (!words.ok) throw await refusalOf(words);
  if (words.headers.has("X-Leafen-Text-Cut")) throw new Said(t("compare.tooLong"));
  return words.text();
}

/** Makes the comparison of a document with another, for the person asking: its copy, named for both, to be marked as they first open it here. */
export async function prepareComparison({ fileId, name, other, person, author, comments }: {
  fileId: string; name: string; other: { id: string; name: string }; person: string; author: string; comments: boolean;
}): Promise<{ id: string }> {
  // Said here where it can't be read whole, before there is a comparison with nothing in it.
  await wordsOf(other.id);
  const query = new URLSearchParams({ supportsAllDrives: "true", fields: "id,headRevisionId" });
  const response = await fetchSignedIn(`${fileAt(fileId)}/copy?${query}`, {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: `${t("compare.named", { first: stem(name), second: stem(other.name) })}.docx` }),
  });
  if (!response.ok) throw await refusalOf(response);
  const { id, headRevisionId } = (await response.json()) as Pick<FileResource, "id"> & Required<Pick<FileResource, "headRevisionId">>;
  await waiting();
  await changeKept<Waiting>(NAME, "", (all) => void (all[id] = { person, version: headRevisionId, other: other.id, author, comments, asked: Date.now() }));
  return { id };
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
  const words = await wordsOf(asked.other).catch((error: unknown) => {
    // One they may no longer open, that is gone or grown too long is said once and not waited for.
    if (error instanceof Said || (error instanceof Refusal && (error.status === 403 || error.status === 404))) comparisonDone(fileId);
    throw error;
  });
  await control.execute("review.compare", { text: words, author: asked.author || undefined, formatting: false });
  if (asked.comments) {
    const bytes = await fetchSignedIn(`${fileAt(asked.other)}?alt=media&supportsAllDrives=true`);
    if (!bytes.ok) throw await refusalOf(bytes);
    const comments = (await docxComments(new Uint8Array(await bytes.arrayBuffer()))).filter((comment) => comment.on);
    // A comment whose words the comparison hasn't is left out, as words it isn't on can't carry it.
    const there = await together({ execute: (command, parameters) => control.execute(command, parameters).then(() => true, () => false) },
      comments.map((comment): Call => ["select.text", { text: comment.on }]));
    for (const comment of comments.filter((_, n) => there[n])) {
      await together(control, [["select.text", { text: comment.on }], ["review.newComment", { text: comment.text }]]).catch(() => undefined);
    }
  }
  saves.changed();
  if (await saves.settle()) comparisonDone(fileId);
}
