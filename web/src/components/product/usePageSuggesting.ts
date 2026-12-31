import type { ProductStatusSink } from "@/lib/productStatus";
import { useMemo } from "react";
import i18next from "i18next";
import { api } from "@/api";
import { userErrorText } from "@/lib/settingsErrors";
import type { SuggestingMode } from "@/components/editor/suggestingMode";
import { useSuggestingPlace, useSuggestingPlacesNamed } from "@/components/editor/suggestingPlace";
import { commentServiceFor } from "@/lib/commentService";
import { peekedPageId, peekModeOf } from "@/lib/pagePeek";
import { useSearchParams } from "@/lib/router";
import { isOwnOpenSuggestion, takeBackOwnSuggestion } from "@/lib/ownSuggestionTakeBack";
import type { Page, Session } from "@/types";

/**
 * A page's suggesting mode, turned on from its menu by someone who can
 * comment on it. It turns off when the person opens another page
 * (suggestingPlace.ts), and it isn't offered on a locked page, a page in the trash or a full-page
 * database.
 */
export function usePageSuggesting(input: {
  canSuggest: boolean;
  lockedForMe: boolean;
  inTrash: boolean;
  onStatus: ProductStatusSink;
  page: Page | null;
  /** The page the address names, on the screen or not (one its reader lost the access to). */
  routePageId: string | null;
  session: Session | null;
}) {
  const { canSuggest, lockedForMe, inTrash, onStatus, page, routePageId, session } = input;
  const search = useSearchParams(), peekId = peekedPageId(search.get("p")), whole = peekModeOf(search.get("pm")) === "full";
  // A row's page opened whole over the open page (`pm=f`) is on a screen of its own.
  useSuggestingPlacesNamed(session?.user.id ?? "", peekId && whole ? peekId : routePageId, whole ? null : peekId);
  const available = Boolean(page && session && canSuggest && !lockedForMe && !inTrash && page.kind !== "database");
  const pageId = page?.id ?? null;
  const { suggesting, change } = useSuggestingPlace("page", pageId);
  const active = available && suggesting;

  const offered = available && pageId !== null;
  const mode = useMemo<SuggestingMode>(() => ({
    active,
    onChange: offered ? change : undefined,
    async suggest(edit) {
      if (!session || !pageId) return;
      try {
        return await commentServiceFor(session, api).suggest(pageId, edit);
      } catch (error) {
        // A suggestion isn't kept to send later, so even offline it says it failed.
        onStatus(userErrorText(error, i18next.t("commentsPanel:errors.suggestFailed")), "error");
        throw error;
      }
    },
    say: (message) => onStatus(message, "default"),
    takeBack: (suggestionId) => session && pageId ? takeBackOwnSuggestion(commentServiceFor(session, api), pageId, suggestionId) : Promise.resolve(false),
    own: (suggestionId) => !!session && !!pageId && isOwnOpenSuggestion(commentServiceFor(session, api), pageId, session.user.id, suggestionId),
  }), [active, change, offered, onStatus, pageId, session]);

  const control = available && pageId
    ? { active, onChange: change }
    : undefined;
  return { active, control, mode };
}
