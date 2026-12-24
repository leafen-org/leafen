// A pane's end edge, dragged — or moved by ← and → with the focus on it, 10px
// a step — to change the pane's width: the home sidebar's (180 to 450px, kept
// in this browser) and a rail tab's list; and the start edge of a thread or the
// split view beside the conversation.
import { backKey, fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { PANE_LEAST, SIDEBAR, usePaneWidth, useSidebarWidth, within } from "./paneRoom";

/** The home sidebar's edge: dragging it moves the panel's column as the
 * pointer goes (its CSS variable), the width kept as the pointer lets go. */
export function SidebarResizer({ label }: { label: string }) {
  const [width, setWidth] = useSidebarWidth();
  return <Resizer width={width} least={SIDEBAR.least} most={() => SIDEBAR.most} label={label} onWidth={setWidth} live="--sidebar-width" />;
}

export function Resizer(props: {
  width: number;
  least: number;
  most: () => number;
  label: string;
  onWidth?: (width: number) => void;
  // A CSS variable of the panel set while dragging, the width said once let go.
  live?: string;
}) {
  const { width, least, most, onWidth, live } = props;
  return (
    <div
      className="m-resizer"
      role="separator"
      aria-orientation="vertical"
      aria-label={props.label}
      aria-valuenow={width}
      aria-valuemin={least}
      aria-valuemax={most()}
      tabIndex={0}
      onKeyDown={(event) => {
        if (event.key === "ArrowLeft" || event.key === "ArrowRight") onWidth?.(within(width + (event.key === backKey() ? -10 : 10), least, most()));
      }}
      onPointerDown={(event) => {
        const from = fromStart(event.clientX) - width;
        const panel = event.currentTarget.closest<HTMLElement>(".m-panel");
        let last = width;
        const move = (next: PointerEvent) => {
          last = within(fromStart(next.clientX) - from, least, most());
          if (live) panel?.style.setProperty(live, `${last}px`);
          else onWidth?.(last);
        };
        const up = () => {
          window.removeEventListener("pointermove", move);
          window.removeEventListener("pointerup", up);
          if (live) onWidth?.(last);
        };
        window.addEventListener("pointermove", move);
        window.addEventListener("pointerup", up);
      }}
    />
  );
}

/** The edge between the conversation and the thread or split view beside it: dragged, the pane's
 * width follows the pointer (its CSS variable on the panel, the conversation keeping its least),
 * kept as it lets go. */
export function PaneResizer({ label }: { label: string }) {
  const [, setWidth] = usePaneWidth();
  // The pane's width now: from this edge to the panel's end.
  const widthAt = (edge: HTMLElement, x?: number) => {
    const panel = edge.closest<HTMLElement>(".m-panel");
    return panel ? Math.max(PANE_LEAST, Math.round(sidesOf(panel.getBoundingClientRect()).end - (x ?? sidesOf(edge.getBoundingClientRect()).start))) : PANE_LEAST;
  };
  return (
    <div
      className="m-resizer m-pane-resizer"
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      tabIndex={0}
      onKeyDown={(event) => {
        if (event.key === "ArrowLeft" || event.key === "ArrowRight") setWidth(widthAt(event.currentTarget) + (event.key === backKey() ? 10 : -10));
      }}
      onPointerDown={(event) => {
        const edge = event.currentTarget;
        const panel = edge.closest<HTMLElement>(".m-panel");
        let last = widthAt(edge, fromStart(event.clientX));
        const move = (next: PointerEvent) => {
          last = widthAt(edge, fromStart(next.clientX));
          panel?.style.setProperty("--pane-width", `${last}px`);
        };
        const up = () => {
          window.removeEventListener("pointermove", move);
          window.removeEventListener("pointerup", up);
          setWidth(last);
        };
        window.addEventListener("pointermove", move);
        window.addEventListener("pointerup", up);
      }}
    />
  );
}
