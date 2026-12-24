import type { HTMLAttributes, ReactNode } from "react";
import { SwitchMark } from "@/components/Switch";
import { ACTION_ICONS } from "./blockActionMenuIcons";
import { blockMenuActionSearchNames, blockMenuFound } from "./blockMenuSearch";
import type { BlockListFormat } from "./BlockMenuSubmenu";
import styles from "./editorStyles.generated.module.css";

/** A code block's own rows (codeBlockMenu.ts) as the block menu takes them. */
export type BlockMenuCode = { onCopy(): void; wrap: boolean; onToggleWrap(): void; language: BlockListFormat; onFormat?: () => void };

/** One of them: its id, its name and English one, what it does, and how it is drawn where that isn't its name alone. */
export type CodeMenuRow = { id: "copy-code" | "code-wrap" | "code-format"; title: string; en: string; run(): void; hint?: string;
  attributes?: HTMLAttributes<HTMLButtonElement> & Record<string, unknown>; content?: (labelProps: HTMLAttributes<HTMLElement>) => ReactNode };

type Row = { before?: ReactNode };

/**
 * A code block's "코드 복사하기" and "코드 줄바꿈" with its switch, then
 * "코드 포맷팅" for a language it can format: listed in its menu, and found
 * by its search among the menu's actions by their names, Korean and English
 * ("줄바꿈" and "wrap" find 코드 줄바꿈 alone, its switch beside it; "복사"
 * 코드 복사하기 before 블록 링크 복사; "포맷" nothing for plain text).
 */
export function codeMenuRows(code: BlockMenuCode, t: (key: string) => string): CodeMenuRow[] {
  const wrap = t("blockHandle:menu.wrapCode");
  return [
    { id: "copy-code", title: t("blockHandle:menu.copyCode"), en: "copy code", run: code.onCopy, attributes: { "data-copy-code": true } },
    { id: "code-wrap", title: wrap, en: "wrap code", run: code.onToggleWrap,
      attributes: { role: "menuitemcheckbox", "aria-checked": code.wrap, "data-code-wrap": true },
      content: (labelProps) => <><span aria-hidden="true">{ACTION_ICONS["code-wrap"]}</span>
        <span {...labelProps}>{wrap}</span><SwitchMark on={code.wrap} className={styles.menuSwitch} /></> },
    ...code.onFormat ? [{ id: "code-format" as const, title: t("blockHandle:menu.formatCode"), en: "format code", run: code.onFormat,
      attributes: { "data-code-format": true } }] : [],
  ];
}

/**
 * The languages a code block's menu search finds, under the name of its
 * "언어 ›" ("Java" finds Java and JavaScript under "언어", "py" Python before
 * the actions holding it, "plain" Plain Text with no check; "언어" and
 * "lang", the list's name, every language in the list's order). Each sets the block's language,
 * as the list's row does.
 */
export function codeLanguageFound<A extends Row>(query: string, language: BlockListFormat | undefined, t: (key: string) => string,
  add: (id: `language:${string}`, label: string, run: () => void) => A, head: (label: string) => ReactNode) {
  const name = t("blockHandle:menu.codeLanguage");
  const found = blockMenuFound(query, language?.formats ?? [], ([, label]) => blockMenuActionSearchNames(label, label), [name, "Language"]);
  return { best: found.best, list: () => {
    for (const [index, [value, label]] of found.items.entries()) {
      const action = add(`language:${value}`, label, () => language?.onSelect(value));
      if (index === 0) action.before = head(name);
    }
  } };
}
