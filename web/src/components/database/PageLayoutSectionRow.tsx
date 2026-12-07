import { useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { SidebarActionMenu } from "@/components/sidebar/SidebarActionMenu";
import { ArrowDown, ArrowUp, DotsHorizontal, Pencil, Trash } from "@/icons/leafen";
import { keysFocusHolder } from "@/lib/lastPress";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import builderStyles from "./DatabasePageLayoutBuilder.module.css";
import styles from "./PageLayoutSectionRow.module.css";

// The menu's and the name box's width, as Notion's: the row's less its 2px each side.
const BOX_WIDTH = 268;
const BOX_HEIGHT = 40;
// The keys' focus on its name rings the row (data-keys-within).
keysFocusHolder(styles.row, { part: styles.name });

/**
 * A section of the property group in the builder's list, as Notion's (seen
 * 2026-12-05 in Chrome at 1440, dpr 1, in two tabs at two times): its "⠿" and
 * its name; pressed, a menu right under it, its left on the row's —
 * "이름 바꾸기", and "삭제" with a line under it saying the properties stay,
 * which takes the section off at once. "이름 바꾸기", and a section just
 * added, open a small box at the same place: the name chosen in a field and a
 * blue "완료" as wide as its word. Enter or "완료" names the section; Escape
 * or a press beside the box leaves the name as it was. The focus goes back to
 * what opened the box — the row, or "섹션 추가" — and a letter typed after
 * goes nowhere (Notion's, judged by a letter typed after each action).
 * In a phone's sheet the same as sheets, as Notion's in Android Chrome at 411
 * (seen 2026-12-05): its name grey over the white group of its rows, a "⋯"
 * at its end whose tap is a half sheet under its name — "이름 바꾸기", "위로
 * 이동" and "아래로 이동" where a section is that way (it goes with its
 * properties, moveSection; a desktop drags it instead), "삭제" — and the
 * name asked in a sheet "이름 바꾸기" whose "완료" names it.
 * It has no "×": it is taken off by its menu's "삭제" alone, as Notion's.
 */
export function PageLayoutSectionRow({ name, label, renaming, phone, handle, target, data, onRenameOpen, onRenameClose, onRename, onRemove, onMove }: {
  name: string;
  /** Its name as shown: "새 섹션" while it has none. */
  label: string;
  /** Its name box is open, giving the focus back to this when it closes. */
  renaming: { returnTo: HTMLElement | null } | null;
  /** In a phone's sheet. */
  phone: boolean;
  /** Its "⠿", which drags it among the rows. */
  handle: ReactNode;
  /** Where a dragged row lands (usePageLayoutDrag's target). */
  target: object;
  data?: Record<string, string>;
  onRenameOpen(returnTo: HTMLElement | null): void;
  onRenameClose(): void;
  onRename(name: string): void;
  onRemove(): void;
  /** A phone sheet's "위로 이동" and "아래로 이동", each where it can go. */
  onMove?: { up?(): void; down?(): void };
}) {
  const { t } = useTranslation(["pageLayout", "rowMenu", "common"]);
  const press = useRef<HTMLButtonElement>(null);
  // The row's box, the press its name fills standing in it.
  const rowBox = () => press.current?.parentElement?.getBoundingClientRect() ?? null;
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const under = () => { const rect = rowBox(); return rect ? { x: rect.left, y: rect.bottom } : null; };
  const rename = () => { setMenu(null); onRenameOpen(press.current); };
  const remove = () => { setMenu(null); onRemove(); };
  const move = (step: () => void) => () => { setMenu(null); step(); };
  const done = (typed: string) => { onRename(typed.slice(0, 100)); onRenameClose(); };
  return (
    <>
      {phone ? (
        <div className={styles.phoneHead} data-section="true" {...data} {...target}>
          <span>{label}</span>
          <button ref={press} type="button" aria-label={t("sectionMenu", { name: label })} aria-haspopup="dialog" aria-expanded={menu !== null}
            onClick={() => setMenu(under())} data-layout-section-name><DotsHorizontal size="small" aria-hidden="true" /></button>
        </div>
      ) : (
        <div className={`${builderStyles.listRow} ${styles.row}`} data-section="true" {...data} {...target}>
          {handle}
          <button ref={press} type="button" className={styles.name} aria-haspopup="menu" aria-expanded={menu !== null}
            onClick={() => setMenu(under())} data-layout-section-name>{label}</button>
        </div>
      )}
      {menu && phone ? (
        <PhoneSheet title={label} size="half" onClose={() => setMenu(null)} data={{ "data-layout-section-sheet": "" }}>
          <PhoneSheetGroup>
            <PhoneSheetRow icon={<Pencil size="regular" aria-hidden="true" />} label={t("rowMenu:actions.rename")} more={false} onPress={rename}
              data={{ "data-layout-section-action": "rename" }} />
            {onMove?.up ? <PhoneSheetRow icon={<ArrowUp size="regular" aria-hidden="true" />} label={t("moveUp")} more={false} onPress={move(onMove.up)}
              data={{ "data-layout-section-action": "up" }} /> : null}
            {onMove?.down ? <PhoneSheetRow icon={<ArrowDown size="regular" aria-hidden="true" />} label={t("moveDown")} more={false} onPress={move(onMove.down)}
              data={{ "data-layout-section-action": "down" }} /> : null}
            <PhoneSheetRow icon={<Trash size="regular" aria-hidden="true" />} label={t("common:actions.delete")} description={t("removeSectionNote")}
              more={false} onPress={remove} data={{ "data-layout-section-action": "remove" }} />
          </PhoneSheetGroup>
        </PhoneSheet>
      ) : menu ? createPortal(
        <SidebarActionMenu button={press} at={menu} width={BOX_WIDTH} label={label}
          close={() => setMenu(null)} data={{ "data-layout-section-menu": "" }} rows={[
            { key: "rename", label: t("rowMenu:actions.rename"), icon: <Pencil size="regular" aria-hidden="true" />, run: rename },
            { key: "remove", label: t("common:actions.delete"), description: t("removeSectionNote"), icon: <Trash size="regular" aria-hidden="true" />, run: remove },
          ]} />, document.body) : null}
      {renaming && phone ? <PhoneSectionName name={name} onDone={done} onLeave={onRenameClose} />
        : renaming ? <SectionNameBox rowBox={rowBox} name={name} returnTo={renaming.returnTo} onDone={done} onLeave={onRenameClose} /> : null}
    </>
  );
}

/** The box a section is named in, under its row, or over it where it would come within 12px of the window's foot. */
function SectionNameBox({ rowBox, name, returnTo, onDone, onLeave }: {
  rowBox(): DOMRect | null; name: string; returnTo: HTMLElement | null; onDone(name: string): void; onLeave(): void;
}) {
  const { t } = useTranslation("pageLayout");
  const box = useRef<HTMLFormElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const opener = useRef(returnTo);
  // Measured once the row it stands under is drawn (a section just added opens its box with it).
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  useLayoutEffect(() => setAnchor(rowBox()), []);
  const { zIndex } = useOverlayLayer(true, { kind: "picker", ref: box, initialFocus: field, returnFocusRef: opener, onEscape: onLeave, onOutsidePress: onLeave });
  const submit = (event: FormEvent) => { event.preventDefault(); onDone(field.current?.value ?? name); };
  const spot = anchor ? {
    top: anchor.bottom + BOX_HEIGHT > window.innerHeight - POPOVER_MARGIN ? anchor.top - BOX_HEIGHT : anchor.bottom,
    left: Math.max(POPOVER_MARGIN, Math.min(anchor.left, window.innerWidth - BOX_WIDTH - POPOVER_MARGIN)),
  } : { visibility: "hidden" as const };
  return createPortal(
    <form ref={box} className={styles.nameBox} role="dialog" aria-label={t("sectionName")} style={{ zIndex, ...spot }} onSubmit={submit} data-layout-section-name-box>
      <input ref={field} defaultValue={name} aria-label={t("sectionName")} onFocus={(event) => event.currentTarget.select()} />
      <button type="submit">{t("done")}</button>
    </form>,
    document.body,
  );
}

/** A phone's sheet the name is asked in, the name chosen: "완료" in its head or Enter names it; closed otherwise, the name stays. */
function PhoneSectionName({ name, onDone, onLeave }: { name: string; onDone(name: string): void; onLeave(): void }) {
  const { t } = useTranslation(["pageLayout", "rowMenu"]);
  const field = useRef<HTMLInputElement>(null);
  const submit = () => onDone(field.current?.value ?? name);
  return (
    <PhoneSheet title={t("rowMenu:actions.rename")} onClose={onLeave} action={{ label: t("done"), onPress: submit }} data={{ "data-layout-section-name-sheet": "" }}>
      <PhoneSheetGroup>
        <form onSubmit={(event) => { event.preventDefault(); submit(); }}>
          <input ref={field} className={styles.phoneField} autoFocus defaultValue={name} aria-label={t("sectionName")}
            onFocus={(event) => event.currentTarget.select()} />
        </form>
      </PhoneSheetGroup>
    </PhoneSheet>
  );
}
