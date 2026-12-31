import type { ReactNode } from "react";

/**
 * Words with each opening parenthesis kept to the word after it, for text that
 * breaks between words only (word-break: keep-all): some phones' browsers end
 * a line at "(" there ("새 기기 로그인(" / "메신저는 …"), and a joining
 * character in the words doesn't stop them. A way through the screens
 * ("서버 관리 → 백업에서") is held in every line drawn, a "(" before it with it (shared-web/src/waysWhole).
 */
const HELD = /(\(\S+(?!\S|\s*[→←]))/u;

export function heldParens(text: string): ReactNode {
  const parts = text.split(HELD);
  if (parts.length === 1) return text;
  return parts.map((part, at) => at % 2 ? <span key={at} style={{ whiteSpace: "nowrap" }}>{part}</span> : part);
}
