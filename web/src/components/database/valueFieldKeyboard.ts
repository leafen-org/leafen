import type { HTMLAttributes } from "react";

/**
 * The keyboard a value's one-line field asks for (a number's, a URL's, an
 * email's, a phone number's): the keys of its kind, and an Enter named "go"
 * ("이동"), since Enter ends the edit and keeps what was typed. Left unnamed,
 * a phone's keyboard offers "next" ("다음"), which leaves the value for the
 * next field on the page (its comment field) with the edit still open.
 */
export function valueFieldKeyboard(type: string): Pick<HTMLAttributes<HTMLInputElement>, "inputMode" | "enterKeyHint"> {
  const inputMode = type === "number" ? "decimal" : type === "email" ? "email" : type === "url" ? "url" : type === "phone" ? "tel" : undefined;
  return { enterKeyHint: "go", ...(inputMode ? { inputMode } : {}) };
}
