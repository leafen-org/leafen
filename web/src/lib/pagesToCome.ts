import i18next from "i18next";
import { LeafenApiError, request } from "@/apiTransport";
import type { DurableJobCutRow, DurableJobResponse } from "@/durableJobWire.generated";
import type { Session } from "@/types";
import { durableJobUnreachable } from "./durableJobPolling";
import { derivedPageId } from "./ids";
import { appToastStack } from "./productToast";
import { serverScopedName } from "./serverOrigin";

// Sub-pages pasted or cut, and several duplicated at once, stand on the page
// at once, each as a block marked pageToCome, which the server turns into its
// page one after another by a job of its own (internal/app/pages_to_come.go):
// they all come whatever becomes of the page that pasted them. What this
// device does is say what became of those that couldn't come, on whatever
// page the person is by then, or at the next Leafen opened here.

/** What became of the pages that couldn't come: links to theirs still, back where they were cut from, or in the trash. */
export type PagesLeft = "links" | "back" | "in the trash";

/** Whether the pages of a paste all came, and the databases' items cut that came, by where each was in its database. */
export type PagesCame = { all: boolean; cutRows: readonly DurableJobCutRow[] };

const LEFT: Record<string, PagesLeft> = {
  LEAFEN_PAGES_TO_COME_LINKED: "links", LEAFEN_PAGES_TO_COME_PUT_BACK: "back", LEAFEN_PAGES_TO_COME_IN_TRASH: "in the trash",
};

const wordsOf = (left: PagesLeft) => i18next.t(left === "links" ? "blockItem:database.pagesLeftLinks"
  : left === "back" ? "blockItem:database.cutPutBack" : "blockItem:database.cutInTrash");

type Followed = { id: string; at: number };
const FOLLOWED_MS = 7 * 24 * 60 * 60 * 1000;
const nameOf = (userId: string) => serverScopedName(`leafen-pages-to-come:${userId}`);

function followed(userId: string): Followed[] {
  try {
    const read: unknown = JSON.parse(localStorage.getItem(nameOf(userId)) ?? "[]");
    return Array.isArray(read) ? read.filter((one): one is Followed => typeof one?.id === "string" && typeof one.at === "number"
      && Date.now() - one.at < FOLLOWED_MS) : [];
  } catch {
    return [];
  }
}

function keep(userId: string, jobs: readonly Followed[]) {
  try {
    if (jobs.length) localStorage.setItem(nameOf(userId), JSON.stringify(jobs));
    else localStorage.removeItem(nameOf(userId));
    return true;
  } catch {
    return false;
  }
}

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
// How soon the job is looked at again, at first and once it goes on, and for
// how long one the server doesn't know yet may still be on its way there.
const LOOK_MS = 250, LOOK_MOST_MS = 1_500, UNKNOWN_MS = 60_000;

/** The job's end; null once the server doesn't know it, its change never saved. */
async function ended(session: Session, jobId: string): Promise<DurableJobResponse | null> {
  let unknownSince = 0;
  for (let wait = LOOK_MS; ; wait = Math.min(wait * 1.3, LOOK_MOST_MS)) {
    try {
      const job = await request<DurableJobResponse>(`/jobs/${encodeURIComponent(jobId)}`, {}, session);
      if (job.status !== "queued") return job;
      unknownSince = 0;
    } catch (error) {
      if (error instanceof LeafenApiError && error.status === 404) {
        unknownSince ||= Date.now();
        if (Date.now() - unknownSince > UNKNOWN_MS) return null;
      } else if (!durableJobUnreachable(error)) return null;
      wait = LOOK_MOST_MS;
    }
    await pause(wait);
  }
}

/**
 * Follows a job to its end and says what became of the pages that couldn't
 * come, once, in whichever tab hears it first — in this one where the browser
 * keeps nothing for the others (`alone`).
 */
async function follow(session: Session, jobId: string, alone = false): Promise<PagesCame> {
  const job = await ended(session, jobId), userId = session.user.id;
  const unsaid = alone || followed(userId).some((one) => one.id === jobId);
  keep(userId, followed(userId).filter((one) => one.id !== jobId));
  const left = job ? LEFT[job.errorCode] : undefined;
  if (left && unsaid) appToastStack()?.notify(wordsOf(left), "error");
  return { all: !!job && !left, cutRows: job?.cutRows ?? [] };
}

/** Follows the pages a change of the person's put on a page under `batchId`, once it is `saved`. */
export async function followPagesToCome(session: Session, pageId: string, batchId: string, saved: Promise<unknown>): Promise<PagesCame> {
  const jobId = await derivedPageId("pages-to-come", session.user.id, pageId, batchId), userId = session.user.id;
  const kept = keep(userId, [...followed(userId).filter((one) => one.id !== jobId), { id: jobId, at: Date.now() }]);
  await saved.catch(() => undefined);
  return follow(session, jobId, !kept);
}

/** Follows those a tab gone since had not heard the end of. */
export function followPagesToComeLeft(session: Session) {
  for (const { id } of followed(session.user.id)) void follow(session, id).catch(() => undefined);
}
