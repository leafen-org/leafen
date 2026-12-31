import { useRef, type ReactNode } from "react";
import { useSidebarLayout } from "../shell/sidebarLayout";
import { peekRoomGiven, usePeekRoom, useSidePeekBeside } from "../shell/usePeekRoom";
import areaStyles from "../shell/pageArea.module.css";

/**
 * The area of a page read by a public address — a web link's, a site's, a
 * view link's — which is the app's frame's for a page opened in the app
 * (AppShell): the same ground, the same scroll under its bars, and a row
 * opened beside the page takes its room from it, so the page is laid out in
 * what is left and its table's tools stay in sight. A screen with bars of its
 * own says where it stands (`className`).
 */
export function PublicPageArea({ className, children }: { className?: string; children: ReactNode }) {
  const areaRef = useRef<HTMLElement>(null);
  const { phone } = useSidebarLayout(true);
  const given = peekRoomGiven(usePeekRoom(areaRef, useSidePeekBeside(), phone), phone);
  return (
    <main ref={areaRef} id="app-main-content" className={`${areaStyles.area} ${className ?? ""} nscroll`} data-app-main="true"
      data-side-row-peek-open={given.mark} style={given.style}>
      {children}
    </main>
  );
}
