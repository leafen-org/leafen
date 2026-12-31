import { useTranslation } from "react-i18next";
import { listedPageIcon, PageIconGlyph } from "@/components/page/PageIcon";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { PlaceLine } from "@/components/PlaceLine";
import { useProductPages } from "@/components/product/productPagesContext";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { activeDateLocale } from "@/lib/i18n";
import { pagesByIdOf } from "@/lib/pageIndex";
import { pagePlace, placeUnder, type Place } from "@/lib/pagePath";
import { knownPathAboveId } from "@/lib/pagePathPieces";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { usePagePathsAbove, usePathsAboveShown } from "@/lib/usePagePathsAbove";
import type { VerifiedPageItem, VerifiedPageRef } from "@/lib/workspaceVerifiedPages";
import type { Workspace } from "@/types";
import styles from "./VerifiedPagesTable.module.css";

/**
 * The verified pages' table: each page by its icon and its title over where
 * it sits — a page with nothing above it in its workspace —, its first
 * owner's face and name with how many more there are, and the day its
 * verification ends, "만료됨" once it has.
 */
export function VerifiedPagesTable({ rows, workspace, onOpenPage }: {
  rows: readonly VerifiedPageItem[];
  workspace: Workspace;
  onOpenPage: (pageId: string) => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "topBar"]);
  const pagesById = pagesByIdOf(useProductPages()?.pages ?? []);
  // A database's page and one under it sit through the database, which the server names; the page list holds neither.
  usePathsAboveShown(rows.flatMap((item) => pagesById[item.pageId] ? [pagesById[item.pageId]] : []), pagesById);
  usePagePathsAbove(rows.flatMap((item) => pagesById[item.pageId] ? [] : [{ id: item.pageId, workspaceId: workspace.id }]));

  const placeOf = (item: VerifiedPageItem): Place => {
    const page = pagesById[item.pageId];
    const place = !page ? placeUnder(knownPathAboveId(item.pageId) ?? "", pagesById)
      // A database in a page's text sits in that page; a full-page one is its page.
      : item.blockId && page.kind !== "database" ? placeUnder(page.id, pagesById) : pagePlace(page, pagesById);
    return place.length > 0 ? place : [workspace.name];
  };
  const date = (value: string) => {
    const parsed = Date.parse(value);
    return Number.isNaN(parsed) ? "" : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(new Date(parsed));
  };
  const person = (ref: VerifiedPageRef) => ref.name || t("connectionUnknownPerson");

  return (
    <table className={styles.table} data-verified-page-list>
      <thead>
        <tr>
          <th scope="col">{t("verifiedColumnPage")}</th>
          <th scope="col">{t("verifiedColumnOwners")}</th>
          <th scope="col">{t("verifiedColumnExpires")}</th>
        </tr>
      </thead>
      <tbody>
        {rows.length === 0 ? (
          <tr><td colSpan={3} className={styles.none} data-verified-empty>{t("verifiedPagesNone")}</td></tr>
        ) : null}
        {rows.map((item) => {
          const page = pagesById[item.pageId], database = Boolean(item.blockId);
          // Its title as the page list has it, whose spans draw its custom emoji.
          const named = !database && page && page.title === item.title ? page : undefined;
          const title = titleWithClosedMentions(item.title, named?.titleSpans ?? item.titleSpans);
          const [owner, ...others] = item.owners;
          return (
            <tr key={`${item.pageId}:${item.blockId ?? ""}`} data-verified-page={item.pageId}>
              <td>
                <button type="button" className={styles.page} onClick={() => onOpenPage(item.pageId)}>
                  <span className={styles.icon} aria-hidden="true">
                    <PageIconGlyph emojiBox={20} page={listedPageIcon(database ? undefined : page, item, workspace.id)} size={18} />
                  </span>
                  <span className={styles.words}>
                    <span className={styles.title}>{title ? <TitleWithCustomEmoji text={title} named={named} /> : t("publicUntitled")}</span>
                    <PlaceLine place={placeOf(item)} className={styles.place} />
                  </span>
                </button>
              </td>
              <td title={others.length > 0 ? listed(item.owners.map(person)) : undefined}>
                {owner ? (
                  <span className={styles.owner}>
                    <PersonAvatar userId={owner.id} name={owner.name} size={20} />
                    <span className={styles.ownerName} {...ownWords()}>{person(owner)}</span>
                    {others.length > 0 ? <span className={styles.more} dir="ltr">{`+${others.length}`}</span> : null}
                  </span>
                ) : null}
              </td>
              <td className={styles.until} data-verified-expired={item.expired ? "" : undefined}
                title={item.expired ? date(item.expiresAt) : t("verifiedPagesVerifiedBy", { name: item.verifiedBy.name || t("auditUnknownPerson"), date: date(item.verifiedAt) })}>
                {item.expired ? t("topBar:expired") : item.expiresAt ? date(item.expiresAt) : t("verifiedPagesIndefinitely")}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
