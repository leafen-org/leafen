import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Plus } from "../icons";
import { PersonGroupMenu } from "./PersonGroupMenu";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

/**
 * A view grouped by a person: "+ 신규 그룹" — after a board's columns, under a table's, list's
 * or gallery's last group — lists the workspace's people, the reader first as "〈이름〉(나)",
 * searched as typed, and the one picked gets a group of their own (a board's column, after
 * the group for no one), empty and kept though empty groups hide; one with a group already
 * says "그룹이 이미 존재합니다.", the list staying open; with no one to list it says "결과 없음",
 * offering no invite. The list hangs from the button's foot, its left on the button's, with
 * no gap between (PersonGroupMenu); the focus after it is ViewGroupAdd's.
 */
export function BoardPersonGroupAdd({ environment, className, keepsFocus = false, has, onPick }: {
  environment: PropertyCellEnvironment;
  className: string;
  /** Whether its button takes no focus when pressed, its closing giving the focus back to what held it (ViewGroupAdd). */
  keepsFocus?: boolean;
  has(personId: string): boolean;
  onPick(personId: string): void;
}) {
  const { t } = useTranslation("boardView");
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  return (
    <>
      <button ref={triggerRef} type="button" className={className} aria-haspopup="dialog" aria-expanded={open}
        {...(keepsFocus ? { "data-press-keeps-focus": "" } : {})} onClick={() => setOpen(true)}>
        <Plus size="small" aria-hidden="true" />{t("newGroup")}
      </button>
      {open && <PersonGroupMenu environment={environment} triggerRef={triggerRef} gap={0} ariaLabel={t("newGroup")} has={has}
        onClose={() => setOpen(false)} onPick={(personId) => { setOpen(false); onPick(personId); }} />}
    </>
  );
}
