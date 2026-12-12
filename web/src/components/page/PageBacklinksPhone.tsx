import { useEffect, useLayoutEffect, useRef, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { ArrowDownLeftIcon } from "@/icons/leafen";
import type { PageReferenceHit } from "@/lib/backlinks";
import { usePageNames } from "@/lib/pageNames";
import { LinkIcon } from "../icons";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import { PageIconGlyph } from "./PageIcon";
import styles from "./PageBacklinksPhone.module.css";

// A phone's page names its backlinks in its "…" sheet, not over its title:
// "↙ N개의 백링크" after "댓글 추가" (PageHeadSheetRows), none while it has
// none, and a press on it opens "이 페이지에 연결됨" from the screen's foot —
// a white group of the source pages, each its icon, its name and, under it in
// the third grey, the pages above it. A wider screen keeps them over the
// title (PageBacklinks).

/**
 * The way from the window of backlinks read to the one before and the one
 * after it, as the wider screens' popover has (PageBacklinks): either missing
 * where there is none, `loading` the one being read, and `window` where the
 * one shown was read from.
 */
export type BacklinkWindowTurn = { window: string; previous?(): void; next?(): void; loading: "previous" | "next" | null };

/**
 * Puts a list of backlinks back at its start as another window of them is
 * shown — the popover's and the sheet's alike — so the window turned to is
 * read from its first source page, not from where the press left the list
 * (its end, under "다음").
 */
export function useBacklinkWindowStart(readFrom: string, scroller: () => Element | null | undefined) {
  const shown = useRef(readFrom);
  useLayoutEffect(() => {
    if (shown.current === readFrom) return;
    shown.current = readFrom;
    const list = scroller();
    if (list) list.scrollTop = 0;
  });
}

/** What a page's backlinks offer its phone sheet: how many, and the sheet to open. */
export type PhoneBacklinksOffer = { count: number; partial: boolean; open(): void };

const offers = new Map<string, PhoneBacklinksOffer>();
const listeners = new Set<() => void>();
const follow = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};
const tell = () => listeners.forEach((listener) => listener());

/** Offers page `pageId`'s backlinks to its phone sheet while `offer` stands. */
export function useOfferPhoneBacklinks(pageId: string, offer: PhoneBacklinksOffer | null) {
  const count = offer?.count ?? 0, partial = offer?.partial ?? false, open = offer?.open;
  useEffect(() => {
    if (!open || count === 0 && !partial) return;
    const held = { count, partial, open };
    offers.set(pageId, held);
    tell();
    return () => {
      if (offers.get(pageId) !== held) return;
      offers.delete(pageId);
      tell();
    };
  }, [pageId, count, partial, open]);
}

/** The "…" sheet's "↙ N개의 백링크" row of page `pageId`, while it has any. */
export function PhoneBacklinksRow({ pageId, onClose }: { pageId?: string; onClose(): void }) {
  const { t } = useTranslation("pageBacklinks");
  const offer = useSyncExternalStore(follow, () => pageId ? offers.get(pageId) : undefined, () => undefined);
  if (!offer) return null;
  return (
    <PhoneSheetRow more={false} icon={<ArrowDownLeftIcon size="regular" />}
      label={t(offer.partial ? "toggle.partial" : "toggle.count", { count: offer.count })}
      onPress={() => { onClose(); offer.open(); }} data={{ "data-page-head-sheet": "backlinks" }} />
  );
}

/**
 * "이 페이지에 연결됨": the source pages, one row each, and those the reader
 * can't open; where there are more than one window holds, "이전" and "다음"
 * under them turn to the window before and after.
 */
export function PageBacklinksPhoneSheet({ sources, privateCount, turn, onOpen, onClose }: {
  sources: readonly PageReferenceHit[];
  privateCount: number;
  turn: BacklinkWindowTurn | null;
  onOpen(hit: PageReferenceHit): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["pageBacklinks", "updatesPanel"]);
  const pageNames = usePageNames();
  const sheetRef = useRef<HTMLDivElement>(null);
  // The sheet's body scrolls its groups.
  useBacklinkWindowStart(turn?.window ?? "", () => sheetRef.current?.querySelector("[data-phone-sheet-group]")?.parentElement);
  return (
    <PhoneSheet size="half" title={t("popover.title")} sheetRef={sheetRef} onClose={onClose} data={{ "data-page-backlinks-sheet": "" }}>
      <PhoneSheetGroup>
        {sources.map((hit) => (
          <PhoneSheetRow key={hit.page.id} more={false} onPress={() => onOpen(hit)}
            icon={<PageIconGlyph page={{ icon: hit.page.icon ?? "", iconType: hit.page.iconType ?? "none",
              kind: hit.page.kind, hasContent: hit.page.hasContent }} size={22} emojiBox={24} />}
            label={pageNames.title(hit.page)}
            description={hit.path.length ? <span className={styles.path}>{hit.path.join(" / ")}</span> : undefined}
            data={{ "data-page-backlink-row": hit.page.id }} />
        ))}
        {Array.from({ length: privateCount }, (_, index) => (
          <PhoneSheetRow key={`private:${index}`} more={false} disabled icon={<LinkIcon size="regular" />} label={t("private")} onPress={() => undefined} />
        ))}
      </PhoneSheetGroup>
      {turn ? <PhoneSheetGroup>
        <PhoneSheetRow more={false} muted disabled={!turn.previous || turn.loading !== null} onPress={() => turn.previous?.()}
          label={turn.loading === "previous" ? t("more.loading") : t("updatesPanel:versions.previous")} data={{ "data-page-backlinks-turn": "previous" }} />
        <PhoneSheetRow more={false} muted disabled={!turn.next || turn.loading !== null} onPress={() => turn.next?.()}
          label={turn.loading === "next" ? t("more.loading") : t("updatesPanel:versions.next")} data={{ "data-page-backlinks-turn": "next" }} />
      </PhoneSheetGroup> : null}
    </PhoneSheet>
  );
}
