import { useEffect, useId, useState, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { loadSession } from "@/lib/authSessionStore";
import { customEmojiNameFits, customEmojiNameKey, readCustomEmojiNames, typedCustomEmojiName } from "@/lib/customEmojiName";
import type { WorkspaceCustomEmoji } from "@/lib/customEmoji";
import { errorField } from "@/lib/errorField";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import styles from "./CustomEmojiAddDialog.module.css";

/** What keeps a name from being saved: one a name can't be, or one another of the workspace's emoji has. */
export type CustomEmojiNameProblem = "" | "form" | "taken";

/**
 * What keeps `name` from being an emoji's in the workspace, as it is typed. An
 * emoji keeps the name it has, whatever it is, until it is given another.
 */
export function useCustomEmojiNameProblem(workspaceId: string | undefined, name: string, editing?: WorkspaceCustomEmoji): CustomEmojiNameProblem {
  const [names, setNames] = useState<Map<string, string> | null>(null);
  useEffect(() => {
    const session = loadSession();
    if (!workspaceId || !session) return;
    const controller = new AbortController();
    readCustomEmojiNames(session, workspaceId, controller.signal).then(
      (read) => { if (!controller.signal.aborted) setNames(read); },
      () => {
        // Not read, the server says it as the name is saved (customEmojiNameTaken).
      },
    );
    return () => controller.abort();
  }, [workspaceId]);
  const trimmed = name.trim();
  if (!trimmed || trimmed === editing?.name) return "";
  if (!customEmojiNameFits(trimmed)) return "form";
  const holder = names?.get(customEmojiNameKey(trimmed));
  return holder && holder !== editing?.id ? "taken" : "";
}

/** The server's refusal of a name another emoji took meanwhile. */
export function customEmojiNameTaken(error: unknown) {
  return errorField(error, "code") === "LEAFEN_CUSTOM_EMOJI_NAME_CONFLICT";
}

/** The name of an emoji being added or edited, and the line that says why it can't be saved. */
export function CustomEmojiNameField({ inputRef, value, problem, autoFocus, onChange, onKeyDown }: {
  inputRef: RefObject<HTMLInputElement | null>;
  value: string;
  problem: CustomEmojiNameProblem;
  autoFocus?: boolean;
  onChange: (name: string) => void;
  onKeyDown?: (event: KeyboardEvent<HTMLInputElement>) => void;
}) {
  const { t } = useTranslation("emojiPicker");
  const nameId = useId();
  const problemId = useId();
  function take(field: HTMLInputElement, composing: boolean) {
    // What an input method is still writing is its own until it is done.
    const typed = composing ? field.value : typedCustomEmojiName(field.value);
    if (typed !== field.value) {
      // As long as it was, so the caret stays where it was put.
      const { selectionStart, selectionEnd } = field;
      field.value = typed;
      field.setSelectionRange(selectionStart, selectionEnd);
    }
    onChange(typed);
  }
  return (
    <>
      <label className={styles.nameLabel} htmlFor={nameId}>{t("custom.add.name")}</label>
      <input ref={inputRef} id={nameId} className={styles.field} value={value} placeholder={t("custom.add.namePlaceholder")}
        maxLength={100} autoFocus={autoFocus} data-custom-emoji-name
        {...(problem ? { "aria-invalid": true as const, "aria-describedby": problemId } : {})}
        onChange={(event) => take(event.target, imeComposing(event.nativeEvent as InputEvent))}
        onCompositionEnd={(event) => take(event.currentTarget, false)}
        onKeyDown={onKeyDown} />
      {problem ? (
        <div id={problemId} className={styles.error} role="alert" data-custom-emoji-name-problem={problem}>
          {t(problem === "taken" ? "custom.add.nameTaken" : "custom.add.nameForm")}
        </div>
      ) : null}
    </>
  );
}
