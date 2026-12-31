import { type ComponentProps, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { createPortal } from "react-dom";
import type { DatabaseToolbarTemplateMetadataWire, DatabaseToolbarTemplateRepeatWire } from "@/databaseToolbarConfigWire.generated";
import { ChevronDown, DatabaseCylinderIcon } from "@/icons/leafen";
import { hasExplicitPageIcon, PageIconGlyph } from "@/components/page/PageIcon";
import { placeAround, popoverAnchorOf, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { screenKind } from "@/lib/screenKind";
import { GuideTipButton } from "@/components/GuideHelp";
import { DatabaseTemplateRepeatChooser, templateRepeatLabel } from "./DatabaseTemplateRepeatChooser";
import { templateRepeats } from "./templateRepeatModel";
import { databaseViewLabels } from "./databaseViewLabels";
import styles from "./databaseSheet";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import { ownWords } from "@/lib/textDirection";
import { pushRoute } from "@/lib/router";
import type { TemplateDatabasePlace } from "@/lib/templateDatabasePlace";

// A file of its own, apart from the template's window (DatabaseTemplateEditor),
// so a page under a template draws its band (PageTemplateBands) without
// bringing the database's views, which the window reaches, into the
// signed-in product's first screen.

/**
 * The band over a template being edited: "다음에서 템플릿을 편집 중입니다.", the database it
 * is a template of, its "?" to the guide's chapter on templates and its "복제 주기 ⌄"
 * where its reader may change it — over
 * its window, and over one of its own databases opened alone
 * (RowPageDatabaseAlone). One who may not change it reads "다음에서 템플릿을 보고 있습니다."
 * without the repeat, as a reader of its database does. On a touch screen, a
 * phone's as a tablet's, it names where the template lives, "〈DB〉 내 템플릿", from
 * its start and without the repeat. The database's mark and name are a link to
 * it, which leaves the template: the window over it closes, and one opened
 * whole, or a page under it, goes to where the database stands.
 */
export function TemplateEditingBanner({ databaseTitle, databaseIcon, databasePlace, repeat, viewing = false }: {
  databaseTitle: string;
  /** Where its name goes; none while where the database stands isn't known. */
  databasePlace?: TemplateDatabasePlace;
  databaseIcon?: ComponentProps<typeof PageIconGlyph>["page"];
  viewing?: boolean;
  repeat?: { template: DatabaseToolbarTemplateMetadataWire; onSave(repeat: DatabaseToolbarTemplateRepeatWire | null): void };
}) {
  const labels = databaseViewLabels();
  const { t } = useTranslation("databaseView");
  const icon = databaseIcon && hasExplicitPageIcon(databaseIcon) ? databaseIcon : null;
  const touchBand = !viewing && screenKind() !== "desktop";
  const mark = (
    <>
      {/* A database with no icon of its own is a cylinder with one band. */}
      {icon ? <span className={styles.templateEditorBannerIcon} aria-hidden="true"><PageIconGlyph page={icon} size={18} emojiBox={20} fallback="none" /></span> : <DatabaseCylinderIcon size="regular" aria-hidden="true" />}
      <span className={styles.templateEditorBannerName} {...ownWords()}>{databaseTitle}</span>
    </>
  );
  const source = databasePlace ? (
    <a className={styles.templateEditorBannerSource} href={databasePlace.href} data-template-database-link
      onClick={(event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        if (databasePlace.show) databasePlace.show(); else pushRoute(databasePlace.href);
      }}>{mark}</a>
  ) : <span className={styles.templateEditorBannerSource}>{mark}</span>;
  return (
    <div className={styles.templateEditorBanner} data-database-template-editor data-touch-band={touchBand || undefined}>
      {touchBand ? sentencePlaces({ name: source }, (at) => t("templateInDatabase", at), (words) => words.trim() && <span>{words.trim()}</span>)
        : <><span>{viewing ? labels.viewingTemplateIn : labels.editingTemplateIn}</span>{source}</>}
      {viewing ? null : <GuideTipButton place="templates" />}
      {repeat && !touchBand ? <TemplateRepeatButton template={repeat.template} label={templateRepeats(repeat.template)
        ? t("templateMenu.repeatEvery", { every: templateRepeatLabel(repeat.template, t) }) : t("templateMenu.repeat")} onSave={repeat.onSave} /> : null}
    </div>
  );
}

/** The banner's "복제 주기 ⌄" ("복제 주기 3 주 ⌄" while it repeats), which opens the template's repeat below it. */
function TemplateRepeatButton({ template, label, onSave }: {
  template: DatabaseToolbarTemplateMetadataWire; label: string; onSave(repeat: DatabaseToolbarTemplateRepeatWire | null): void;
}) {
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null), panelRef = useRef<HTMLDivElement>(null);
  // Over the page under the button, not cut off by the editor's edge.
  const place = usePopoverPlacement(panelRef, open && buttonRef.current
    ? (size, viewport) => placeAround(popoverAnchorOf(buttonRef.current!), size, viewport, { align: "start", gap: 4 }) : null,
  // Escape and a press outside are the chooser's, which asks before dropping a change.
  [open], undefined, false);
  return (
    <span className={styles.templateBannerRepeat}>
      <button ref={buttonRef} type="button" className={styles.templateBannerDuplicate} aria-haspopup="dialog" aria-expanded={open}
        data-active={templateRepeats(template) ? "true" : undefined} onClick={() => setOpen((value) => !value)}>
        {label}<ChevronDown size="small" aria-hidden="true" />
      </button>
      {open ? createPortal(
        <DatabaseTemplateRepeatChooser template={template} boxRef={panelRef} placement={{ position: "fixed", ...popoverPlacementStyle(place) }}
          onClose={() => setOpen(false)} onSave={(repeat) => { onSave(repeat); setOpen(false); }} />, document.body) : null}
    </span>
  );
}
