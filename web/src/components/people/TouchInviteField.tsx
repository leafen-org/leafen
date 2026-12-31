import type { ReactNode, RefObject } from "react";
import { XMarkIcon } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import styles from "./TouchInviteField.module.css";

/**
 * The field a touch screen's invite screens open on — a page's "사람 초대"
 * (TopBarSharePhone) and a workspace's "멤버 추가" (WorkspaceAddMembersPhone):
 * the whole line under the head is the field, with no ring of its own, the
 * people chosen as grey chips on their own rows and the words typed under
 * them. A press anywhere on the line but a chip's × puts the caret in it.
 */
export function TouchInviteField({ inputRef, chips, chipData, disabled, data, children }: {
  inputRef: RefObject<HTMLInputElement | null>;
  chips: readonly { key: string; label: string; removeLabel: string; onRemove(): void }[];
  /** The attribute a chip carries its key by. */
  chipData: `data-${string}`;
  disabled: boolean;
  data?: Readonly<Record<`data-${string}`, string>>;
  /** The input itself, typed into as its screen has it. */
  children: ReactNode;
}) {
  return <div className={styles.field} data-touch-invite-field data-chips={chips.length ? "true" : undefined} {...data}
    onClick={(event) => { if (!(event.target as Element).closest("button")) inputRef.current?.focus(); }}>
    {chips.map((chip) => <span key={chip.key} className={styles.chip} {...{ [chipData]: chip.key }}>
      <span {...ownWords()}>{chip.label}</span>
      <button type="button" aria-label={chip.removeLabel} disabled={disabled}
        onClick={() => { chip.onRemove(); inputRef.current?.focus(); }}><XMarkIcon size="tiny" aria-hidden="true" /></button>
    </span>)}
    {children}
  </div>;
}
