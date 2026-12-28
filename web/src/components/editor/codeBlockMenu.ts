import i18next from "i18next";
import { BLOCK_TEXT_ROOT_PREFIX, replaceBlockTextRange } from "@/lib/blockTextEditing";
import type { GraphBlock } from "@/contentGraph";
import { copyText } from "@/lib/copyText";
import { keyCameLast } from "@/lib/lastPress";
import { rememberCodeBlockLanguage } from "@/lib/blockDefaults";
import { blockItemText } from "./blockItemLabels";
import { codeFormattable, formatCode } from "./codeFormat";
import { codeLanguageOptions, PLAIN_TEXT_CODE_LANGUAGE } from "./codeLanguages";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { blockMenuRowActedOpen } from "./useBlockMenuCaretReturn";

type Notify = (message: string, tone?: "default" | "success" | "error") => void;

/**
 * A code block's own rows in its menu: copy its code, wrap its lines, and its
 * language, as its own toolbar sets them; then, for the languages it formats,
 * "코드 포맷팅", one undo step.
 */
export function codeMenu(adapter: NativeEditorGraphAdapter, block: GraphBlock, onDone: () => void, notify: Notify,
  /** Gives the caret back to the code where it was, the menu left open. */
  caretBack?: () => void) {
  const stored = typeof block.content.language === "string" ? block.content.language.trim() : "";
  const wrap = block.content.wrap === true;
  const update = (change: Record<string, unknown>) => {
    const current = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (current && !adapter.readOnly) adapter.updateBlock(current, change);
  };
  return {
    onCopy: () => {
      onDone();
      const text = adapter.collaborationDocument?.getText(BLOCK_TEXT_ROOT_PREFIX + block.id).toString() ?? adapter.text(block);
      void copyText(text).then((copied) => notify(String(i18next.t(copied ? "blockHandle:notifications.copiedToClipboard" : "blockHandle:notifications.couldNotCopy")),
        copied ? "success" : "error"));
    },
    wrap,
    // Its switch flips with the menu left open: after a key the
    // next key goes on in the menu (its search), after a press the next
    // letter goes in the code where its caret was, the menu still open.
    onToggleWrap: () => {
      const current = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
      update({ wrap: current ? current.content.wrap !== true : !wrap });
      // By the keys, the menu put away then gives the caret back where it was.
      if (!keyCameLast()) caretBack?.();
      else blockMenuRowActedOpen();
    },
    onFormat: codeFormattable(stored) && !adapter.readOnly ? () => {
      onDone();
      const document = adapter.collaborationDocument;
      if (!document) return;
      const text = document.getText(BLOCK_TEXT_ROOT_PREFIX + block.id);
      const before = text.toString();
      void formatCode(stored, before).then((formatted) => {
        // A peer's change in the meantime keeps its own text.
        if (formatted !== before && text.toString() === before) replaceBlockTextRange(document, block.id, 0, before.length, formatted);
      }).catch(() => notify(String(i18next.t("blockHandle:notifications.couldNotFormatCode")), "error"));
    } : undefined,
    language: {
      formats: codeLanguageOptions(blockItemText, stored).map(({ value, label }) => [value, label] as const),
      active: stored || PLAIN_TEXT_CODE_LANGUAGE,
      onSelect: (language: string) => { update({ language }); rememberCodeBlockLanguage(language); onDone(); },
    },
  };
}
