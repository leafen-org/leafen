import { createContext, useContext } from "react";

/**
 * A database template's window as the views in its body see it: a row one of
 * them opens beside or over the page — one "+ 새 페이지" or "새로 만들기" just made,
 * or one already there — takes the window's place. The row's address takes
 * the template's in one step (useDatabaseViewController), and the window
 * leaves as its ✕ does, what was written in it kept
 * (DatabaseTemplateEditor). None outside a template's window.
 */
export type TemplateWindow = {
  /** Closes the template's window, what it holds sent first. */
  leave(): void;
};

export const TemplateWindowContext = createContext<TemplateWindow | null>(null);

export function useTemplateWindow() {
  return useContext(TemplateWindowContext);
}
