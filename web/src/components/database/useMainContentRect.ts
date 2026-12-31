import { useEffect, useId, useLayoutEffect, useState, type RefObject } from "react";
import { shutUnderQuestion } from "@/lib/overlayLayer";

type MainContentRect = { left: number; top: number; width: number; height: number };

// A row opened as a full page covers the main content area beside the
// sidebar, following it as the window or the sidebar changes size, and ends
// where that area ends: above the developer bar, and above a tablet's home
// bar as every page there does (AppShell's --app-foot-inset). The area is
// marked covered meanwhile (data-row-page-over), so what it holds isn't
// printed under the row's page (app/print.css). The page covering it is the
// main landmark's own (aria-owns), as a page's body is: drawn over the area
// from the document's end, a screen reader's "main" held only the route's
// name, and a row page's properties and body stood outside it. A row page
// opened whole is in the main landmark, its peeks beside it.
export function useMainContentRect(active: boolean, cover?: RefObject<HTMLElement | null>) {
  const [rect, setRect] = useState<MainContentRect | null>(null);
  const coverId = `row-page-over-${useId().replace(/[^\w-]/g, "")}`;
  // Before anything in it takes the focus.
  useLayoutEffect(() => { if (active) shutUnderQuestion(); }, [active]);
  useEffect(() => {
    if (!active || typeof document === "undefined") {
      setRect(null);
      return;
    }
    const main = document.getElementById("app-main-content");
    const measure = () => {
      const bounds = main?.getBoundingClientRect();
      setRect(bounds
        ? { left: bounds.left, top: bounds.top, width: bounds.width, height: bounds.height }
        : { left: 0, top: 0, width: window.innerWidth, height: window.innerHeight });
    };
    measure();
    main?.setAttribute("data-row-page-over", "true");
    const owned = cover?.current;
    if (main && owned) {
      if (!owned.id) owned.id = coverId;
      setOwned(main, owned.id, true);
    }
    const observer = typeof ResizeObserver === "undefined" || !main ? null : new ResizeObserver(measure);
    if (main) observer?.observe(main);
    window.addEventListener("resize", measure);
    return () => {
      main?.removeAttribute("data-row-page-over");
      if (main && owned) setOwned(main, owned.id, false);
      observer?.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [active, cover, coverId]);
  return rect;
}

/** Adds or takes away one element the main area owns, leaving any other. */
function setOwned(main: HTMLElement, id: string, owns: boolean) {
  const ids = new Set((main.getAttribute("aria-owns") ?? "").split(/\s+/).filter(Boolean));
  if (owns) ids.add(id);
  else ids.delete(id);
  if (ids.size) main.setAttribute("aria-owns", [...ids].join(" "));
  else main.removeAttribute("aria-owns");
}
