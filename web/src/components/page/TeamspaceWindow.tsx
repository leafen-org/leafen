import { useRef, type CSSProperties, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { teamspaceGlyph } from "@/components/teamspace/KeptIconGlyph";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { pageHref } from "@/lib/navigation";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { ownWords } from "@/lib/textDirection";
import type { Teamspace } from "@/teamspaceWire.generated";
import type { Page } from "@/types";
import { PageIconGlyph } from "./PageIcon";
import teamspaceStyles from "./TopBarTeamspace.module.css";

/**
 * A teamspace's window: under
 * what opened it, its glyph and name with its "⋯" (`more`), "멤버 N명", the
 * reader's place in it on the head's right (`place` — "✓ 참여 중", "참여하기"
 * or "요청", TeamspaceJoinButton), and its top pages under the head. A page
 * path's teamspace piece opens it (TopBarTeamspaceCrumb), and so does a touch
 * screen's library row of a teamspace the reader may join
 * (LibraryTeamspaceBrowse), as no teamspace home page leads there.
 *
 * Escape and a press outside close it, but not while `holdOpen` — a menu or
 * window it opened is still up.
 */
export function TeamspaceWindow({ anchor, teamspace, memberCount, more, place, pages, layer, holdOpen, onClose, onGo }: {
  anchor: RefObject<HTMLElement | null>;
  teamspace: Pick<Teamspace, "icon" | "name">;
  memberCount: number;
  more: ReactNode;
  place: ReactNode;
  /** Its top pages, listed in order. */
  pages: readonly Page[];
  /** The window's stacking layer over the page. */
  layer: number;
  holdOpen: boolean;
  onClose(): void;
  /** Goes to a page it lists, by its address. */
  onGo(href: string): void;
}) {
  const { t } = useTranslation("topBar");
  const windowRef = useRef<HTMLDivElement>(null);
  const placement = usePopoverPlacement(windowRef, (size, viewport) => placeAround(
    popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 4 },
  ), [], undefined, {
    kind: "menu", onEscape: () => { if (!holdOpen) onClose(); },
    onOutsidePress: () => { if (!holdOpen) onClose(); },
    inside: () => [anchor.current], initialFocus: "first", restoreFocus: false,
  });
  if (typeof document === "undefined") return null;
  return createPortal((
    <div ref={windowRef} role="dialog" aria-label={teamspace.name} className={teamspaceStyles.window} data-topbar-teamspace-window
      style={{ position: "fixed", zIndex: layer, ...popoverPlacementStyle(placement) } as CSSProperties}>
      <div className={teamspaceStyles.head}>
        <span className={teamspaceStyles.headGlyph} aria-hidden="true">{teamspaceGlyph(teamspace)}</span>
        <span className={teamspaceStyles.headText}>
          <span className={teamspaceStyles.headName}>
            <span className={teamspaceStyles.name} {...ownWords()}>{teamspace.name}</span>
            {more}
          </span>
          <span className={teamspaceStyles.members}>{t("teamspaceMemberCount", { count: memberCount })}</span>
        </span>
        {place}
      </div>
      {pages.length > 0 ? (
        <div role="menu" aria-label={teamspace.name} className={teamspaceStyles.pages}>
          {pages.map((item) => (
            <a key={item.id} role="menuitem" className={teamspaceStyles.page} href={pageHref(item.id)}
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                event.preventDefault();
                onGo(pageHref(item.id));
              }}>
              <span className={teamspaceStyles.pageIcon} aria-hidden="true"><PageIconGlyph emojiBox={20} page={item} size={18} /></span>
              <span className={teamspaceStyles.pageTitle}><PageTitleText page={item} /></span>
            </a>
          ))}
        </div>
      ) : null}
    </div>
  ), document.body);
}
