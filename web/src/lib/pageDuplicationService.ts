import { api } from "@/api";
import { waitForDurableJob } from "@/lib/durableJobPolling";
import { serverReadsNoField } from "@/lib/earlierServer";
import { derivedPageId, newId } from "@/lib/ids";
import { askPageCopy, endPageCopy, setPageCopyProgress } from "@/lib/pageCopyProgress";
import { pageDuplicationBounds, pageDuplicationErrorCodes, pageDuplicationStatuses, type PageDuplicationInput, type PageDuplicationResponse } from "@/pageDuplicationWire.generated";
import { sentUntilAnswered } from "@/lib/unansweredRequests";
import type { Page, Session } from "@/types";
import { pageTextStored } from "@/lib/pageTextStored";
import { errorField } from "@/lib/errorField";
import { pageBusyNoticeKey } from "@/lib/pageBusy";

// A copy goes beside its page, or into the page parentId names ("" for the
// top of the page's place), in another workspace when workspaceId names one,
// at the top of the teamspace teamspaceId names there, or at the top of the
// person's private pages with its own name (a wiki page's "개인 페이지로
// 복제"); a database may be copied without its rows.
export type PageDuplicationOptions = {
  /** Called with the copy's page as the server has taken the copy on, and what settles when it ends. */
  onStarted?: (targetPageId: string, finished: Promise<unknown>) => void;
  /** Hears the copy's job once the copy is made. */
  onMade?: (jobId: string) => void;
  /** The request the copy is asked under, when its page is drawn ahead under pageCopyId's ID; a new one otherwise. */
  requestId?: string;
  /** The copies of blocks made beside it in the same step, by their jobs: the copy names what they made. */
  besideCopies?: readonly string[];
  /** It goes inside a block it is copied with, a toggle pasted say: the copy keeps its name. */
  carried?: boolean;
  /** It goes into a database as its row, at a place among its rows; what the item copied keeps to itself comes with the answer (leftProperties). */
  database?: { dataSourceId: string; position: string };
  withoutContent?: boolean; parentId?: string; workspaceId?: string; teamspaceId?: string; toPrivatePages?: boolean;
};

// pageDuplicationDestinationLocked tells whether a duplication failed because
// the page the copy would go in is locked.
export function pageDuplicationDestinationLocked(error: unknown) {
  return errorField(error, "code") === pageDuplicationErrorCodes.destinationLocked;
}

/** What a refused duplicate tells the person, by why it was refused. */
export function pageDuplicationRefusal(error: unknown) {
  const code = errorField(error, "code");
  if (code === pageDuplicationErrorCodes.destinationLocked) return "rowMenu:toast.cantDuplicateIntoLockedPage";
  // Held by an operation, or a copy that waited too long for the page's text to come in, which its job says by the code alone.
  if (code === "LEAFEN_PAGE_BUSY") return pageBusyNoticeKey(String(errorField(error, "causeKey") || "adding"));
  return code === pageDuplicationErrorCodes.conflict ? "rowMenu:toast.alreadyDuplicatingPage" : "rowMenu:toast.couldntDuplicatePage";
}

/**
 * A copy's name, as the server names a copy in its workspace
 * (duplicate_copy_title.go): "Name" becomes "Name (1)", "Name (1)" becomes
 * "Name (2)" and "(5)" "(6)" — a count from 1 closing the name after a space
 * or alone; "Name(1)" or "Name (05)" becomes "… (1)"; an untitled page's copy
 * stays untitled.
 */
export function pageCopyTitle(title: string) {
  if (!title) return "";
  const numbered = /(?:^| )\(([1-9][0-9]*)\)$/.exec(title);
  if (!numbered) return `${title} (1)`;
  return `${title.slice(0, title.length - numbered[1].length - 2)}(${(BigInt(numbered[1]) + 1n).toString()})`;
}

/**
 * A name and its formatting as its copy's (pageCopyTitle): the formatting of
 * the words it keeps kept and its number plain, as the server respells it
 * (duplicate_copy_title.go duplicateCopyName).
 */
export function copyNameWithSpans<Span extends { text: string }>(title: string, spans: readonly Span[] | undefined) {
  const named = pageCopyTitle(title);
  if (!named || !spans?.length) return { title: named, spans: undefined };
  const kept = named === `${title} (1)` ? title.length : named.lastIndexOf("(");
  const respelled: (Span | { text: string })[] = [];
  let remaining = kept;
  for (const span of spans) {
    if (remaining <= 0) break;
    const text = span.text.slice(0, remaining);
    remaining -= text.length;
    respelled.push({ ...span, text });
  }
  return { title: named, spans: [...respelled, { text: named.slice(kept) }] };
}

/**
 * The ID the server gives the top of the copy a person asks for, known
 * before it is asked: as the server names it (pageDuplicationDerivedTopID,
 * page_duplication_top_id.go), by who asks, the page and the request, so the
 * copy drawn at the press is the one a list read brings — read while the
 * answer to its request was lost, the list showed the server's copy beside it.
 */
export function pageCopyId(userId: string, pageId: string, requestId: string) {
  return derivedPageId("page-duplication", userId, pageId, requestId.trim());
}

/**
 * The copy of a page as the list shows it until the server has made it
 * (a press answers on the next frame): named and
 * placed as the server makes it, right after its page beside it, or last in
 * the page it goes in, under the ID the server makes it under (pageCopyId)
 * or one of its own until the server's. A
 * full-page database the server's copy keeps the name of (copyNaming) keeps
 * it here too, an untitled one of several sources read by its sources'
 * names numbered as the copy's are.
 */
export function shownPageCopy(page: Page, pages: readonly Page[], parentId = page.parentId, id = newId()): Page {
  const siblings = pages.filter((other) => other.workspaceId === page.workspaceId && other.parentId === parentId);
  const beside = parentId === page.parentId;
  const next = beside ? Math.min(...siblings.map(({ position }) => position).filter((position) => position > page.position)) : Infinity;
  const position = beside
    ? Number.isFinite(next) ? page.position + (next - page.position) / 2 : page.position + 1
    : Math.max(0, ...siblings.map((other) => other.position)) + 1;
  const now = new Date().toISOString();
  return {
    ...page, id, title: page.copyNaming ? page.title : pageCopyTitle(page.title),
    titleSpans: page.copyNaming ? page.titleSpans : undefined,
    sourceTitles: page.copyNaming === "sources" ? page.sourceTitles?.map((name) => typeof name === "string" ? pageCopyTitle(name) : name) : page.sourceTitles,
    parentId, position, inTrash: false, trashedAt: undefined, archivedAt: undefined, archivedBy: undefined,
    teamspaceId: beside ? page.teamspaceId : pages.find((other) => other.id === parentId)?.teamspaceId ?? page.teamspaceId,
    isWiki: false, wikiRootId: undefined, createdAt: now, updatedAt: now, cursor: 0, revision: 0,
  };
}

export async function duplicateNativePage(
  session: Session,
  page: Page,
  signal: AbortSignal,
  options: PageDuplicationOptions = {},
) {
  signal.throwIfAborted();
  // The copy is of what the server has stored; what was just typed is to be in it.
  if (!(await pageTextStored(session, page.id, signal))) throw new Error("The page's text has not reached the server yet.");
  const requestId = options.requestId ?? newId();
  const input: PageDuplicationInput = options.toPrivatePages ? {
    requestId, destinationParentId: "", title: page.title, withoutContent: false, toPrivatePages: true,
  } : {
    requestId,
    destinationParentId: options.database ? "" : options.parentId ?? page.parentId,
    title: "",
    withoutContent: options.withoutContent === true,
    ...(options.besideCopies?.length ? { besideCopyJobIds: options.besideCopies.slice(0, pageDuplicationBounds.besideCopies) } : {}), ...(options.carried ? { carried: true } : {}),
    ...(options.database ? { destinationDataSourceId: options.database.dataSourceId, destinationPosition: options.database.position } : {}),
    ...(options.workspaceId && options.workspaceId !== page.workspaceId ? {
      destinationWorkspaceId: options.workspaceId,
      ...(options.teamspaceId ? { destinationTeamspaceId: options.teamspaceId } : {}),
    } : {}),
  };
  // A start whose answer never came may have begun the copy: it goes again under its request ID once the server may
  // answer, which answers the copy it took — never told it failed while the server makes it, and never made twice
  // (2026-12-11, NAS-class server: a start's answer lost after it was taken said "couldn't duplicate" and took the
  // copy's row away while the server made the copy).
  const start = (asked: PageDuplicationInput) => sentUntilAnswered(() => api.startPageDuplication(session, page.id, asked, signal), signal);
  // A server of an earlier release copies the page as it stands, naming the first of what was copied beside it.
  const initial = await start(input).catch((error: unknown) => {
    if (!serverReadsNoField(error, "besideCopyJobIds") && !serverReadsNoField(error, "carried")) throw error;
    return start({ ...input, besideCopyJobIds: undefined, carried: undefined });
  });
  // The copy opens now; its wait goes on if the menu that asked for it closes,
  // so the page it opened on is told when the copy is ready.
  const targetId = initial.targetRootPageId;
  askPageCopy(targetId);
  const followed = new AbortController().signal;
  const finished = waitForDurableJob({
    initial,
    isSameJob: (next) => next.jobId === initial.jobId
      && next.sourceRootPageId === page.id
      && next.targetRootPageId === initial.targetRootPageId,
    isTerminal: (next) => next.status === pageDuplicationStatuses.completed
      || next.status === pageDuplicationStatuses.failed,
    onProgress(next) {
      const { copied, discovered } = next.progress;
      setPageCopyProgress(targetId, discovered > 0 ? Math.min(99, Math.floor((copied / discovered) * 100)) : 0);
    },
    read: () => api.readPageDuplication(session, initial.jobId, followed),
    signal: followed,
  }).then((result) => {
    if (result.status === pageDuplicationStatuses.completed) endPageCopy(targetId);
    else setPageCopyProgress(targetId, null);
    return result;
  }, (error: unknown) => {
    setPageCopyProgress(targetId, null);
    throw error;
  });
  options.onStarted?.(targetId, finished);
  const result = await new Promise<PageDuplicationResponse>((resolve, reject) => {
    signal.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")), { once: true });
    finished.then(resolve, reject);
  });
  if (result.status !== pageDuplicationStatuses.completed) {
    throw Object.assign(new Error("Page duplication did not complete."), {
      code: result.errorCode || "LEAFEN_PAGE_DUPLICATION_UNAVAILABLE",
    });
  }
  signal.throwIfAborted();
  options.onMade?.(result.jobId);
  return result;
}
