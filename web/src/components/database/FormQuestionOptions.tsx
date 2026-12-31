import { useEffect, useId, useRef, useState, type ChangeEvent, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { DragHandleIcon, Plus, Trash } from "@/icons/leafen";
import { newId } from "@/lib/ids";
import type { SelectOption } from "@/lib/types";
import { PICKS_LETTERS, useDragReorder } from "@/lib/useDragReorder";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { newOptionColor } from "./colors";
import styles from "./FormQuestionCard.module.css";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useOptionalProductToast } from "@/lib/productToast";
import { dropOptionNameCommas, optionNameWithoutCommas } from "./optionNameText";
import { ownWords } from "@/lib/textDirection";
import { whenPressEnds } from "@/lib/whenPressEnds";
import { useSavedAsItGoes } from "../../../../shared-web/src/typedOver";

function uniqueName(options: readonly SelectOption[], base: string, except?: string) {
  const names = new Set(options.filter((option) => option.id !== except).map((option) => option.name.trim().toLowerCase()));
  const trimmed = base.trim();
  if (!names.has(trimmed.toLowerCase())) return trimmed;
  for (let i = 2; i < 1000; i += 1) {
    const candidate = `${trimmed} ${i}`;
    if (!names.has(candidate.toLowerCase())) return candidate;
  }
  return `${trimmed} ${newId().slice(0, 4)}`;
}

// The mark "조건부 로직 추가" wears on an option: one line that parts in two
// toward the end.
function BranchMark() {
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.25" strokeLinecap="round"
      strokeLinejoin="round" aria-hidden="true">
      <path d="M2.5 8h3.25l5.75-4.5M5.75 8l5.75 4.5M9.25 3.5h2.25v2.25M11.5 10.25v2.25H9.25" />
    </svg>
  );
}

/**
 * A choice question's options: a row each with its mark and its name to type
 * over, and on pointing a ⠿ at its start to drag it to another place, a
 * branch that heads a condition group on it ("조건부 로직 추가", where the
 * question takes one) and a bin that asks before it takes the option; Enter
 * on a row goes on to a new empty one, and "+ 옵션 추가" starts one, empty
 * with only the caret in it, which Escape leaves as it is and leaving it
 * drops. They are the property's own options, so every view and answer
 * follows them. A dropdown's options go without marks. A comma typed or
 * pasted into a name is left out as it comes, as every option name field
 * does (optionNameText.ts), and here a passing toast says so.
 */
export function FormQuestionOptions({ options, multiple, marks = true, onChange, onBranch }: {
  options: readonly SelectOption[];
  multiple: boolean;
  marks?: boolean;
  onChange?: (options: SelectOption[]) => void;
  /** A condition group under the question with this option chosen. */
  onBranch?: (optionId: string) => void;
}) {
  const { t } = useTranslation(["formView", "propertyTypeConfig"]);
  const [names, setNames] = useState<Record<string, string>>({});
  const [adding, setAdding] = useState(false);
  const [draft, setDraft] = useState("");
  const addRef = useRef<HTMLInputElement>(null);
  useEffect(() => { if (adding) addRef.current?.focus(); }, [adding]);
  const editable = Boolean(onChange);
  const toast = useOptionalProductToast();
  // Options drag within their own question's list, the rows making way.
  const listId = useId();
  const reorder = useDragReorder(`form-question-options:${listId}`, (sourceId, targetId, side) => {
    if (sourceId === targetId) return;
    const source = options.find((option) => option.id === sourceId);
    const rest = options.filter((option) => option.id !== sourceId);
    const at = rest.findIndex((option) => option.id === targetId);
    if (!source || at < 0) return;
    rest.splice(at + (side === "after" ? 1 : 0), 0, source);
    onChange?.(rest);
  }, { live: true });
  // The name as its field keeps it: without the comma just typed, said in a toast.
  const typedName = (event: ChangeEvent<HTMLInputElement>) => {
    const field = event.currentTarget;
    if (field.value.includes(",")) {
      dropOptionNameCommas(field);
      toast?.notify(t("optionNameNoComma"));
    }
    return field.value;
  };

  const renamed = (list: readonly SelectOption[], option: SelectOption) => {
    const typed = names[option.id];
    return typed === undefined || !typed.trim() || typed.trim() === option.name ? list
      : list.map((item) => item.id === option.id ? { ...item, name: uniqueName(list, optionNameWithoutCommas(typed), option.id) } : item);
  };
  const added = (list: readonly SelectOption[]) => {
    const name = optionNameWithoutCommas(draft).trim();
    return name ? [...list, { id: newId(), name: uniqueName(list, name), color: newOptionColor(list) }] : list;
  };
  const keep = (next: readonly SelectOption[]) => {
    if (next !== options) onChange?.([...next]);
    return next !== options;
  };
  function rename(option: SelectOption) {
    setNames(({ [option.id]: _done, ...rest }) => rest);
    keep(renamed(options, option));
  }
  function add() {
    setDraft("");
    return keep(added(options));
  }
  useSavedAsItGoes(() => { keep(added(options.reduce(renamed, options))); });
  // Left with a name, the row is that option's from then on, in the same place; left with none it goes, once the press
  // that left it is through and has not come back to it ("+ 옵션 추가").
  function leaveNew() {
    if (add()) setAdding(false);
    else whenPressEnds(() => { if (document.activeElement !== addRef.current) setAdding(false); });
  }
  // The bin asks first; the option goes once that is answered yes.
  async function remove(option: SelectOption) {
    if (!await confirmAction({ message: t("propertyTypeConfig:deleteOptionConfirm"), confirmLabel: t("propertyTypeConfig:deleteOption"), danger: true })) return;
    onChange?.(options.filter((item) => item.id !== option.id));
  }
  const enter = (event: KeyboardEvent<HTMLInputElement>, done: () => void) => {
    if (imeComposing(event)) return;
    if (fieldEnter(event)) {
      event.preventDefault();
      done();
    }
  };
  return (
    <div className={styles.questionChoices} role="list" aria-label={t("questionOptions")} data-form-question-options {...{ [PICKS_LETTERS]: "" }}>
      {options.map((option, index) => (
        <div key={option.id} role="listitem" className={styles.questionChoice} data-editable={editable || undefined}
          {...(editable ? reorder.row(option.id) : {})}>
          {editable ? (
            <button type="button" className={styles.questionChoiceDrag} aria-label={t("dragOption", { name: option.name })}
              title={t("dragOption", { name: option.name })}
              {...reorder.handle(option.id, true, { above: options[index - 1]?.id, below: options[index + 1]?.id })}>
              <DragHandleIcon size="small" aria-hidden="true" />
            </button>
          ) : null}
          {marks ? <span className={styles.questionChoiceMark} data-multiple={multiple} aria-hidden="true" /> : null}
          {editable ? <>
            <input className={styles.questionChoiceName} value={names[option.id] ?? option.name} aria-label={t("optionName")} {...ownWords()}
              onChange={(event) => { const name = typedName(event); setNames((current) => ({ ...current, [option.id]: name })); }}
              onBlur={() => rename(option)}
              onKeyDown={(event) => enter(event, () => { rename(option); setAdding(true); })} />
            <span className={styles.questionChoiceTools}>
              {onBranch ? (
                <button type="button" className={styles.questionChoiceTool} aria-label={t("conditionAdd")} title={t("conditionAdd")}
                  data-form-option-branch={option.id} onClick={() => onBranch(option.id)}>
                  <BranchMark />
                </button>
              ) : null}
              <button type="button" className={styles.questionChoiceTool} aria-label={t("removeOption")} title={t("removeOption")}
                data-form-option-remove={option.id} onClick={() => void remove(option)}>
                <Trash size="small" aria-hidden="true" />
              </button>
            </span>
          </> : option.name}
        </div>
      ))}
      {adding ? (
        <div role="listitem" className={styles.questionChoice} data-editable data-new-option>
          {marks ? <span className={styles.questionChoiceMark} data-multiple={multiple} aria-hidden="true" /> : null}
          <input ref={addRef} className={styles.questionChoiceName} value={draft} aria-label={t("optionName")} {...ownWords()}
            onChange={(event) => setDraft(typedName(event))}
            onBlur={leaveNew} onKeyDown={(event) => enter(event, () => { if (!add()) setAdding(false); })} />
        </div>
      ) : null}
      {editable ? (
        <button type="button" className={styles.questionAddOption} onClick={() => { setAdding(true); addRef.current?.focus(); }} data-form-add-option>
          <Plus size="small" aria-hidden="true" />{t("addOption")}
        </button>
      ) : null}
    </div>
  );
}
