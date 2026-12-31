import { useEffect, useId, useRef } from "react";
import { i18next } from "@/i18n";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { askBeforeScreenGoes } from "@/lib/screenLeaveAsks";
import { losesTab } from "../../../../shared-web/src/tabRest";

// A settings section holding changes it hasn't saved says so here, and the
// settings window asks before they go — closing it, or moving to a section
// that doesn't keep them (2026-10-16: a sender name changed in the server's
// email settings was dropped without a word when the window closed).
/**
 * A section's own question before its changes go, by its words' keys, as
 * the sidebar's presets ask.
 */
export type SettingsUnsavedWords = { message: string; detail: string; discard: string; keep: string };
/**
 * A field saved from its own button asks instead whether to save it, as
 * a workspace name typed and not saved asks: yes saves and then goes, no — or Escape —
 * goes without it.
 */
export type SettingsSaveWords = { message: string; save: string; discard: string };
type Unsaved = { stays?: (section: string) => boolean; words?: SettingsUnsavedWords;
  save?: { words: SettingsSaveWords; run: () => Promise<boolean> } };
const unsaved = new Map<string, Unsaved>();
losesTab(() => unsaved.size > 0);

/**
 * Marks this section's changes as not saved while `dirty`. `stays` names the
 * sections it stays open across (the server's settings are one form);
 * `words` is its own question, the shared one otherwise.
 */
export function useSettingsUnsaved(dirty: boolean, stays?: (section: string) => boolean, words?: SettingsUnsavedWords,
  save?: { words: SettingsSaveWords; run: () => Promise<boolean> }) {
  const key = useId();
  const staysRef = useRef(stays);
  staysRef.current = stays;
  const wordsRef = useRef(words);
  wordsRef.current = words;
  const saveRef = useRef(save);
  saveRef.current = save;
  useEffect(() => {
    if (!dirty) return;
    unsaved.set(key, { stays: (section) => staysRef.current?.(section) === true, words: wordsRef.current,
      save: saveRef.current && { words: saveRef.current.words, run: () => saveRef.current?.run() ?? Promise.resolve(true) } });
    const ask = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", ask);
    return () => {
      unsaved.delete(key);
      window.removeEventListener("beforeunload", ask);
    };
  }, [dirty, key]);
}

/**
 * Marks a field — or what holds fields, for them all — while `saved`: what it
 * shows is what the server keeps, nothing written in it since. A section the
 * server's settings changed under is drawn anew over such a field; one that
 * holds words and doesn't say this keeps its section as it is
 * (useSettingsReadAgain.ts).
 */
export function asSaved(saved: boolean) {
  return { "data-as-saved": saved ? "" : undefined };
}
/** Whether a field holds what someone wrote, or what shows once: words not marked as the server's own. */
export function fieldHoldsWords(field: HTMLInputElement | HTMLTextAreaElement): boolean {
  return field.value !== "" && !field.closest("[data-as-saved]");
}

/** Whether a section holds changes it hasn't saved. */
export function settingsChangesUnsaved(): boolean {
  return unsaved.size > 0;
}

/** Whether going to `section`, or leaving the settings, would lose any of them. */
export function settingsChangesLost(section?: string): boolean {
  return [...unsaved.values()].some((entry) => section === undefined || !entry.stays?.(section));
}
// The question being asked: a link closing the window as its own close does asks once.
let asking: Promise<boolean> | null = null;

/** Whether the window may close, or move to `section`: asks when changes would be lost. */
export async function mayLeaveSettings(section?: string): Promise<boolean> {
  if (asking) return asking;
  const lost = [...unsaved].filter(([, entry]) => section === undefined || !entry.stays?.(section));
  if (!lost.length) return true;
  asking = askLeave(lost.map(([, entry]) => entry));
  try {
    const go = await asking;
    // Let go, they ask no more on the way out that follows (a link's closing the window, another screen taking this one's place).
    if (go) for (const [key] of lost) unsaved.delete(key);
    return go;
  } finally {
    asking = null;
  }
}

// Another of the server's screens taking the place of the one they are on —
// the pages or the server's page — takes the settings with it: their changes
// ask first, as closing them does (lib/screenLeaveAsks.ts).
askBeforeScreenGoes({ holds: settingsChangesUnsaved, ask: () => mayLeaveSettings() });

async function askLeave(lost: Unsaved[]): Promise<boolean> {
  // One field saved from its own button asks whether to save it; saved, the
  // window goes, and stays where saving failed, to say why.
  const saving = lost.length === 1 ? lost[0].save : undefined;
  if (saving) {
    const yes = await confirmAction({
      message: i18next.t(saving.words.message),
      confirmLabel: i18next.t(saving.words.save),
      cancelLabel: i18next.t(saving.words.discard),
      danger: "filled",
    });
    return yes ? saving.run() : true;
  }
  // One section's changes go with its own question, if it has one.
  const own = lost.length === 1 ? lost[0].words : undefined;
  if (own) {
    return confirmAction({
      message: i18next.t(own.message),
      detail: i18next.t(own.detail),
      confirmLabel: i18next.t(own.discard),
      cancelLabel: i18next.t(own.keep),
      danger: "filled",
    });
  }
  return confirmAction({
    message: i18next.t("workspaceSettingsDialog:unsavedLeave"),
    detail: i18next.t("workspaceSettingsDialog:unsavedLeaveDetail"),
    confirmLabel: i18next.t("workspaceSettingsDialog:unsavedDiscard"),
    danger: true,
  });
}
