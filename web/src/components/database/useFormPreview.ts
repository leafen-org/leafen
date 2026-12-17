import { useCallback, useLayoutEffect, useState, useSyncExternalStore } from "react";
import { formHref } from "@/lib/formViewModel";
import { FORM_PEEK_MODE_PARAM, FORM_PEEK_PARAM, openFormPreview } from "@/lib/pagePeek";
import { pushRoute, ROUTE_CHANGE_EVENT } from "@/lib/router";
import { phoneScreen } from "@/lib/screenKind";

function subscribeAddress(onChange: () => void) {
  window.addEventListener("popstate", onChange);
  window.addEventListener(ROUTE_CHANGE_EVENT, onChange);
  return () => {
    window.removeEventListener("popstate", onChange);
    window.removeEventListener(ROUTE_CHANGE_EVENT, onChange);
  };
}

/**
 * A form builder's "미리보기", asked for once what it shows is saved (`ask`):
 * the form as its respondents have it, by its link (`token`), in the form's
 * window over the page with an address of its own (openFormPreview) — a
 * step in the tab's history as it opens and as it closes, so the way back
 * opens it again and a reload of the address shows it again; a phone's is
 * the form's own page, as its link opens it. A form with no link
 * to give (one no one may answer, one not set up to take answers) shows in
 * the builder's own window, with no address (`windowOpen`, `close`).
 * `open` says whether either shows it.
 */
export function useFormPreview(viewId: string, token: string) {
  const [asked, setAsked] = useState(false);
  useLayoutEffect(() => {
    if (!asked || !token) return;
    setAsked(false);
    if (phoneScreen()) pushRoute(formHref(token));
    else openFormPreview(token);
  }, [asked, token]);
  // The address names this form's window, or a form's over this view.
  const addressed = useSyncExternalStore(subscribeAddress, () => {
    const search = new URLSearchParams(window.location.search), form = search.get(FORM_PEEK_PARAM);
    return Boolean(form) && search.get(FORM_PEEK_MODE_PARAM) === "c" && (form === token || search.get("v") === viewId);
  }, () => false);
  const ask = useCallback(() => setAsked(true), []);
  const close = useCallback(() => setAsked(false), []);
  const windowOpen = asked && !token;
  return { open: addressed || windowOpen, windowOpen, ask, close };
}
