import { useId, useRef, type ReactNode, type RefObject } from "react";
import { createPortal, flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { carryOutOfWindow } from "./gridCarry";
import { StartCell } from "./StartCell";
import type { StartGridHandle } from "./StartGrid";
import { usePlacePress, type PlaceMenuAt } from "./usePlacePress";
import css from "./StartScreen.module.css";
import own from "./HiddenApps.module.css";

type Hidden = { id: string; name: string; icon: ReactNode };

/**
 * The hidden apps kept together, after every other place of the start
 * screen: one place, the first four of them drawn small in it, there only
 * while something is hidden. It shows no unread count of theirs, as what is
 * hidden was put out of sight.
 */
export function HiddenAppsCell({ apps, lit, onOpen }: { apps: readonly Hidden[]; lit?: Parameters<typeof StartCell>[0]["lit"]; onOpen(): void }) {
  const { t } = useTranslation("desktopLanding");
  return (
    <StartCell name={t("start.hiddenApps")} onPress={onOpen} lit={lit} attributes={{ "data-start-hidden": String(apps.length) }}
      icon={<span className={css.folder}>{apps.slice(0, 4).map((app) => <span key={app.id}>{app.icon}</span>)}</span>} />
  );
}

/**
 * What the place of the hidden apps opens, over the dimmed screen: the apps,
 * which open and work as before. One comes back to the screen by its menu's
 * "다시 보이기", where it stood, or carried out of the window to a place among
 * the others (gridCarry.ts carryOutOfWindow).
 */
export function HiddenAppsWindow<T extends Hidden>({ apps, grid, shown, draw, onMenu, onCloseMenu, onOut, onClose, returnFocus = null }: {
  apps: readonly T[];
  /** The start screen's grid, which an app is carried out to, and how many of its places the person moves. */
  grid: RefObject<StartGridHandle | null>;
  shown: number;
  draw(app: T): ReactNode;
  onMenu(app: T, cell: HTMLElement, at: PlaceMenuAt): void;
  onCloseMenu(): void;
  onOut(id: string, to: number): void;
  onClose(): void;
  /** What it gives the focus back to as it closes, where not what had it as it opened. */
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("desktopLanding");
  const titleId = useId();
  const layer = useRef<HTMLDivElement>(null), panel = useRef<HTMLElement>(null), list = useRef<HTMLDivElement>(null);
  const opener = useRef(returnFocus);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: panel, modalOwned: () => [layer.current], onEscape: onClose, returnFocusRef: opener });
  usePlacePress(list, {
    carry: (_, cell, start) => {
      const to = grid.current?.element();
      return to && panel.current && layer.current
        ? carryOutOfWindow({ grid: to, count: shown, cell, panel: panel.current, layer: layer.current, start }) : null;
    },
    landed: (id, to) => flushSync(() => onOut(id, to)),
    menu: (id, cell, at) => {
      const app = apps.find((each) => each.id === id);
      if (app) onMenu(app, cell, at);
    },
    closeMenu: onCloseMenu,
  });
  return createPortal(
    <div ref={layer} className={own.layer} style={{ zIndex }} data-start-hidden-window="">
      <Backdrop className={own.shade} onClick={onClose} />
      <section ref={panel} className={own.panel} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1}>
        <h2 id={titleId} className={own.title}>{t("start.hiddenApps")}</h2>
        <div ref={list} className={own.list} role="list">{apps.map((app) => draw(app))}</div>
      </section>
    </div>,
    document.body,
  );
}
