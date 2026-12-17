import { useCallback, useState } from "react";
import { i18next } from "@/i18n";
import { knownTeamspaceName } from "@/lib/teamspaceNames";
import { heldByAnotherNow, pageReachNow, usePageReachAhead } from "@/lib/usePageOnlyReader";
import type { Session } from "@/types";
import { confirmAction } from "./ConfirmActionDialog";
import type { MoveDestination } from "./pageMoveDialogModel";

type MovingPage = { id: string; teamspaceId?: string | null };

/**
 * The move window's question, asked at a press: from then on the window
 * answers nothing else (`asking`), and a no closes it. Toward the private
 * pages (confirmMovePrivate) the window stays under the question, its chosen
 * row lit, the question's card shading it as it shades the page. Toward a
 * teamspace — its top or one of its pages — it goes at the press
 * (`gone`): the question, where there is one, shows alone, and a press made
 * before the page's reach was heard moves the page once that read answers,
 * the window already gone. A phone's whole sheet goes at the press either
 * way. The question to a teamspace reads the moving page's own reach, read
 * as the window opens (usePageReachAhead), so a press there finds it heard;
 * one made sooner waits for that read, and nothing moves before the
 * question is right.
 */
export function useMoveQuestion(session: Session, page: MovingPage | undefined, close: () => void) {
  const [asking, setAsking] = useState<"under" | "gone" | null>(null);
  usePageReachAhead(session, page && !page.teamspaceId ? page.id : undefined);
  // A question that fails counts as a no: nothing moves, and the window closes.
  const ask = useCallback(async (question: Promise<boolean>, to: MoveDestination) => {
    setAsking((to.type === "place" ? to.place.teamspaceId : to.page.teamspaceId) ? "gone" : "under");
    const yes = await question.catch(() => false);
    if (!yes) close();
    return yes;
  }, [close]);
  return { asking: asking !== null, gone: asking === "gone", ask };
}

/**
 * Reads ahead what a move's question will read (confirmMoveUnder,
 * confirmPlaceMove), as a page is dragged over where it would go, so its
 * drop lands at once: the page it would go under, and the page's own reach
 * on its way to a place's top or, out of the private pages, under a page.
 */
export function readMoveReachAhead(session: Session, page: MovingPage, toTeamspaceId: string | undefined, under?: MovingPage) {
  const reads = under ? (under.teamspaceId ? [] : page.teamspaceId ? [under.id] : [page.id, under.id])
    : toTeamspaceId !== undefined && !page.teamspaceId ? [page.id] : [];
  for (const read of reads) void pageReachNow(session, read);
}

/**
 * The question before a page or a database's row leaves a teamspace for
 * the top of private pages or a private page under it, from "옮기기" or a drop
 * in the sidebar: only its mover reaches it after,
 * its action white on red. Moving to another teamspace asks nothing.
 */
export function confirmMovePrivate(title: string) {
  return confirmAction({
    message: i18next.t("moveToDialog:privateConfirm", { title }),
    detail: i18next.t("moveToDialog:privateConfirmDetail"),
    confirmLabel: i18next.t("moveToDialog:privateConfirmAction"),
    danger: "filled",
  });
}

/**
 * The question a move under a page asks, where it asks one, and whether to go
 * on: a teamspace's page, or another person's private page shared with its
 * mover, put under a page only its mover opens becomes theirs alone, as at
 * the top of private pages (confirmMovePrivate), so it asks before the
 * others lose it. Under a teamspace's page, or a page others reach, nothing
 * is asked, nor for a private page of the mover's own.
 */
export async function confirmMoveUnder(session: Session, page: MovingPage, title: string,
  under: MovingPage | undefined): Promise<boolean> {
  if (!under || under.teamspaceId) return true;
  if (!page.teamspaceId && !await heldByAnotherNow(session, page.id)) return true;
  return await pageReachNow(session, under.id) === "private" ? confirmMovePrivate(title) : true;
}

/**
 * The question a move to the top of a place asks, where it asks one, and
 * whether to go on: a teamspace's page, or another person's private page
 * shared with its mover, made the mover's private page (confirmMovePrivate),
 * and a page of the private pages that reaches others — shared with people,
 * the workspace or the web — going to a teamspace's top, whose members' access
 * takes the place of its own sharing, in the 406px card. Its action white on red. The page's reach is
 * read as it is now (pageReachNow): a teamspace's page moved under a private
 * page and back goes without asking. The question names the teamspace on every path: `teamspace` where the caller knows it, else the name the sidebar read
 * (a drop on its heading or among its pages).
 */
export async function confirmPlaceMove(session: Session, page: MovingPage, title: string,
  toTeamspaceId: string | undefined, teamspace = ""): Promise<boolean> {
  if (toTeamspaceId === undefined) return true;
  if (!toTeamspaceId) return page.teamspaceId || await heldByAnotherNow(session, page.id) ? confirmMovePrivate(title) : true;
  if (page.teamspaceId) return true;
  const reach = await pageReachNow(session, page.id);
  if (reach === "private") return true;
  const name = teamspace || knownTeamspaceName(toTeamspaceId) || i18next.t("moveToDialog:intoTeamspaceFallback");
  return confirmAction({
    message: i18next.t("moveToDialog:intoTeamspaceConfirm", { teamspace: name }),
    detail: i18next.t("moveToDialog:intoTeamspaceConfirmDetail", { teamspace: name }),
    confirmLabel: i18next.t("moveToDialog:intoTeamspaceConfirmAction"),
    danger: "filled",
    // Wide enough for the teamspace's name to keep the question on one line.
    roomy: true,
  });
}
