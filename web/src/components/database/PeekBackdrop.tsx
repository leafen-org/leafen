import { useEffect, type ComponentProps } from "react";
import { Backdrop } from "@/lib/overlayBackdrop";
import sheet from "./databaseSheet";

let shown = 0;

/**
 * The shade a page, a person or the people opened in the center lie on. What
 * is on it is the page while it shows: the window says so (data-page-in-center),
 * and what it covers isn't printed under it (app/print.css).
 */
export function PeekBackdrop({ hidden, ...rest }: Omit<ComponentProps<typeof Backdrop>, "className">) {
  useEffect(() => {
    if (hidden) return;
    const root = document.documentElement;
    shown += 1;
    root.setAttribute("data-page-in-center", "true");
    return () => {
      shown -= 1;
      if (!shown) root.removeAttribute("data-page-in-center");
    };
  }, [hidden]);
  return <Backdrop className={sheet.rowPeekBackdrop} data-mode="center" hidden={hidden} {...rest} />;
}
