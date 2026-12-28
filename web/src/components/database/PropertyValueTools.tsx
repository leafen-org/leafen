import type { ComponentType } from "react";
import { useTranslation } from "react-i18next";
import { CommentIcon, CommentSmallIcon, Copy, Pencil } from "@/icons/leafen";
import type { LeafenIconProps } from "@/icons/leafen/iconPrimitives";
import { copyText } from "@/lib/copyText";
import { touchScreen } from "@/lib/screenKind";
import { useOptionalProductToast } from "@/lib/productToast";
import styles from "./PropertyValueTools.module.css";

/**
 * Which values take which tools under the pointer, in table cells
 * and page property lines: "댓글" on a value a person set and on a formula's
 * — though a formula's name menu offers none (canCommentOnProperty) — not
 * a title, a rollup, an ID, a checkbox, a button, a verification, nor who or
 * when made or changed the page; "클립보드에 복사" on a value written out as text — not a
 * choice, a person, a relation, a file or a checkbox; and first, on a
 * rollup's, "롤업 구성", which opens its small form.
 */
export const COMMENTLESS_PROPERTY_TYPES: ReadonlySet<string> = new Set(["title", "rollup", "unique_id", "checkbox", "button",
  "created_time", "created_by", "last_edited_time", "last_edited_by", "verification"]);
export const COPYABLE_PROPERTY_TYPES: ReadonlySet<string> = new Set(["rich_text", "number", "date", "url", "email", "phone",
  "unique_id", "formula", "rollup", "place", "created_time", "last_edited_time"]);
/** The values whose line on a touch screen, a phone's or a tablet's, where no pointer brings the tray, keeps its "클립보드에 복사" in view: an ID's. */
const TOUCH_KEPT_COPY_TYPES: ReadonlySet<string> = new Set(["unique_id"]);

/** The link a value's tools open last: where, whether in a new tab, its name and its mark. */
export type PropertyValueToolsOpen = { href: string; newTab: boolean; label: string; mark: ComponentType<LeafenIconProps> };

/**
 * A value's tools in a white tray: "댓글" then "클립보드에 복사", which
 * copies the value as it shows (a URL as stored) and says "속성 복사 완료",
 * then the value's link where it has one (a pinned line's, ValueBoxTools).
 * On a value whose discussion is open "댓글" shows how many comments it
 * holds, replies too, and opens it.
 * "댓글" says it opens a window, and whether its value's is open now: pressed
 * again while it is, it closes it.
 * `line` places it on a page's property line rather than in a table cell,
 * `box` on a pinned line's or a wiki bar's value; `start` on the left, over
 * a number's room.
 */
export function PropertyValueTools({ place = "cell", side, type, onConfigure, onComment, commentCount, commentDrafting, commentOpen, copyValue, open }: {
  place?: "cell" | "line" | "box";
  side?: "start";
  /** The value's kind, on a page's line: an ID's keeps its copy in view on a touch screen. */
  type?: string;
  /** A rollup's "롤업 구성". */
  onConfigure?: (button: HTMLElement) => void;
  onComment?: (button: HTMLElement) => void;
  /** The comments the value's open discussion holds, which "댓글" then shows. */
  commentCount?: number;
  /** A new comment on the value is being written or kept: "댓글" has its yellow dot. */
  commentDrafting?: boolean;
  /** The value's discussion window is open: "댓글" pressed again closes it. */
  commentOpen?: boolean;
  copyValue?: (button: HTMLElement) => string;
  open?: PropertyValueToolsOpen;
}) {
  const { t } = useTranslation(["propertyCell", "databaseView", "rowProperties"]);
  const toast = useOptionalProductToast();
  if (!onConfigure && !onComment && !copyValue && !open) return null;
  const kept = place === "line" && Boolean(copyValue) && Boolean(type && TOUCH_KEPT_COPY_TYPES.has(type)) && touchScreen();
  return (
    <span className={styles.tools} data-place={place} data-side={side} data-cell-value-tools data-touch-kept={kept ? "true" : undefined}>
      {onConfigure ? (
        <button type="button" className={styles.tool} data-property-configure
          aria-label={t("propertyCell:configureRollup")} title={t("propertyCell:configureRollup")}
          onPointerDown={(event) => event.stopPropagation()}
          onClick={(event) => { event.stopPropagation(); onConfigure(event.currentTarget); }}>
          <Pencil size="small" aria-hidden="true" />
        </button>
      ) : null}
      {onComment ? (
        <button type="button" className={styles.tool} data-cell-comment data-comment-drafting={commentDrafting ? "true" : undefined}
          data-comment-count={commentCount ? "true" : undefined} aria-haspopup="dialog" aria-expanded={commentOpen}
          aria-label={commentCount ? t("rowProperties:propertyComments", { count: commentCount }) : t("databaseView:comments")}
          title={commentCount ? t("rowProperties:propertyComments", { count: commentCount }) : t("databaseView:comments")}
          onPointerDown={(event) => event.stopPropagation()}
          onClick={(event) => { event.stopPropagation(); onComment(event.currentTarget); }}>
          {commentCount ? (<>
            <CommentSmallIcon lines aria-hidden="true" />
            <span className={styles.count}>{commentCount}</span>
          </>) : <CommentIcon size="small" aria-hidden="true" />}
        </button>
      ) : null}
      {copyValue ? (
        <button type="button" className={styles.tool} data-property-copy
          aria-label={t("propertyCell:copyValue")} title={t("propertyCell:copyValue")}
          onPointerDown={(event) => event.stopPropagation()}
          onClick={async (event) => {
            event.stopPropagation();
            if (await copyText(copyValue(event.currentTarget).trim())) toast?.notify(t("propertyCell:valueCopied"));
          }}>
          <Copy size={kept ? "regular" : "small"} aria-hidden="true" />
        </button>
      ) : null}
      {open ? (
        <a className={styles.tool} href={open.href} target={open.newTab ? "_blank" : undefined} rel="noreferrer noopener"
          aria-label={open.label} title={open.label} data-property-open
          onPointerDown={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()}>
          <open.mark size="small" aria-hidden="true" />
        </a>
      ) : null}
    </span>
  );
}
