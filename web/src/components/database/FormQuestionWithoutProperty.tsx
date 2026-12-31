import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { AlignLeftIcon, ArrowsUpDownStackedIcon, ChevronDown, ChevronRight, DatabaseCylinderIcon, DataPathIcon, DotsHorizontal, MoreAppsIcon, RoundCloseIcon, Trash } from "@/icons/leafen";
import { FollowedTextarea } from "@/components/FollowedField";
import { SwitchMark } from "@/components/Switch";
import { PopoverLayer } from "@/lib/popoverLayer";
import { placeAround, placeBeside, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { DbProperty, FormViewQuestion } from "@/lib/types";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { ownWords } from "@/lib/textDirection";
import { PropertyTypeIcon } from "./PropertyTypeIcon";
import { MarkOf, pressOpensOptions, REQUIRED_MARK } from "./formQuestionCardParts";
import formStyles from "./FormView.module.css";
import styles from "./FormQuestionCard.module.css";

// A question just put in the form comes a moment before the property made for it.
const PROPERTY_COMES_MS = 600;

/**
 * A question whose property isn't there — deleted, or one this person can't
 * see: its card says so instead of an answer's field, and its options give it
 * another property of the database without a question of its own, or take it
 * out; the rest wait for a property. The form keeps it, and its respondents
 * aren't asked it while its property is deleted (form_source.go). One whose
 * property went as the builder was open, or is still on its way (`atOnce`
 * false), is said after a moment.
 */
export function FormQuestionWithoutProperty({ question, atOnce, properties, labels, onChange, onLink, onRemove }: {
  question: FormViewQuestion;
  atOnce: boolean;
  /** The properties without a question, with their names told apart. */
  properties: readonly DbProperty[];
  labels: readonly string[];
  onChange: (patch: Partial<FormViewQuestion>) => void;
  onLink: (property: DbProperty) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation(["formView", "common"]);
  const [shown, setShown] = useState(atOnce);
  const [menuOpen, setMenuOpen] = useState(false), [linking, setLinking] = useState(false);
  const card = useRef<HTMLElement>(null), menuButton = useRef<HTMLButtonElement>(null), menu = useRef<HTMLDivElement>(null);
  const linkRow = useRef<HTMLButtonElement>(null), linkMenu = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (shown) return undefined;
    const timer = window.setTimeout(() => setShown(true), PROPERTY_COMES_MS);
    return () => window.clearTimeout(timer);
  }, [shown]);
  // Both open as a question's own do (FormQuestionCard).
  const place = usePopoverPlacement(menu, menuOpen ? (size, viewport) => placeBeside(
    popoverRectOf(card.current)!, size, viewport, { prefer: "right", gap: 24, offsetTop: 8 }) : null,
  [menuOpen], undefined, { kind: "picker", onEscape: () => setMenuOpen(false), onOutsidePress: () => setMenuOpen(false),
    inside: () => [menuButton.current], returnFocusRef: menuButton });
  const linkPlace = usePopoverPlacement(linkMenu, menuOpen && linking ? (size, viewport) => placeAround(
    popoverRectOf(linkRow.current)!, size, viewport, { gap: 0, align: "end", whole: true }) : null,
  [menuOpen, linking], undefined, { kind: "picker", restoreFocus: false, onEscape: () => setLinking(false), onOutsidePress: () => setLinking(false),
    inside: () => [linkRow.current] });
  if (!shown) return null;
  const waits = (mark: ReactNode, name: string, end: ReactNode, toggle = false) => (
    <button type="button" className={styles.questionOption} disabled {...(toggle ? { role: "switch", "aria-checked": false } : {})}>
      {mark}<span className={styles.questionOptionName}>{name}</span>{end}
    </button>
  );
  const none = <span className={styles.questionOptionValue}>{t("linkedPropertyNone")}</span>;
  const line = <div className={`${formStyles.questionMenuDivider} ${styles.questionMenuLine}`} />;
  return (
    <section ref={card} className={styles.questionCard} data-form-question-without-property={question.id} data-menu-open={menuOpen ? "true" : undefined}
      onClick={(event) => { if (!menuOpen && pressOpensOptions(event.target, card.current)) setMenuOpen(true); }}>
      <div className={styles.questionTitleRow}>
        <span className={styles.questionTitleField}>
          <FollowedTextarea oneLine rows={1} className={styles.questionTitle} words={question.label} aria-label={t("label")} {...ownWords()}
            onKeyDown={(event) => { if (fieldEnter(event)) event.preventDefault(); }}
            onWords={(label) => onChange({ label, syncWithPropertyName: false })} />
        </span>
        <button ref={menuButton} type="button" className={styles.questionMenuButton} aria-label={t("editQuestion")} title={t("editQuestion")}
          aria-haspopup="dialog" aria-expanded={menuOpen} onClick={() => setMenuOpen((open) => !open)}>
          <DotsHorizontal size="small" aria-hidden="true" />
        </button>
      </div>
      <p className={styles.questionNoProperty}>{t("propertyMissing")}</p>
      {menuOpen ? <PopoverLayer>
        <div ref={menu} className={`${styles.questionMenu} ${styles.questionOptions}`} role="dialog" aria-label={t("questionOptions")}
          style={popoverPlacementStyle(place)} data-form-question-menu>
          <div className={`${formStyles.addMenuHeader} ${styles.questionMenuHead}`}>
            <span>{t("questionOptions")}</span>
            <button type="button" aria-label={t("common:actions.close")} onClick={() => setMenuOpen(false)}><RoundCloseIcon size="tiny" aria-hidden="true" /></button>
          </div>
          {waits(<MarkOf d={REQUIRED_MARK} />, t("answerRequired"), <SwitchMark on={false} />, true)}
          {waits(<AlignLeftIcon aria-hidden="true" />, t("description"), <SwitchMark on={false} />, true)}
          {line}
          {waits(<MoreAppsIcon aria-hidden="true" />, t("questionType"), none)}
          <button ref={linkRow} type="button" className={styles.questionOption} aria-haspopup="menu" aria-expanded={linking} disabled={properties.length === 0}
            data-form-question-option="link" onClick={() => setLinking((open) => !open)}>
            <DatabaseCylinderIcon aria-hidden="true" /><span className={styles.questionOptionName}>{t("linkedPropertyPick")}</span>
            <span className={styles.questionOptionValue}>{t("linkedPropertyNone")}
              {properties.length === 0 ? null : linking ? <ChevronDown size="small" aria-hidden="true" /> : <ChevronRight size="small" aria-hidden="true" />}</span>
          </button>
          {linking ? (
            <div ref={linkMenu} className={`${styles.questionMoveMenu} ${styles.questionPickList}`} role="menu" aria-label={t("linkedPropertyPick")}
              style={popoverPlacementStyle(linkPlace)} data-form-question-links>
              {properties.map((property, index) => (
                <button key={property.id} type="button" role="menuitem" className={styles.questionOption} data-form-question-link={property.id}
                  onClick={() => onLink(property)}>
                  <PropertyTypeIcon type={property.type} /><span className={styles.questionOptionName}>{labels[index]}</span>
                </button>
              ))}
            </div>
          ) : null}
          {waits(<DataPathIcon aria-hidden="true" />, t("syncPropertyName"), <SwitchMark on={false} />, true)}
          {line}
          {waits(<ArrowsUpDownStackedIcon aria-hidden="true" />, t("moveQuestion"), null)}
          <button type="button" className={styles.questionOption} data-form-question-option="remove" onClick={() => { setMenuOpen(false); onRemove(); }}>
            <Trash aria-hidden="true" /><span className={styles.questionOptionName}>{t("removeQuestion")}</span>
          </button>
        </div></PopoverLayer> : null}
    </section>
  );
}
