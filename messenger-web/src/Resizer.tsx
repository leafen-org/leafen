// A pane's right edge, dragged — or moved by ← and → with the focus on it, 10px
// a step — to change the pane's width, as Slack's sidebar edge is: the home
// sidebar's (180 to 450px, kept in this browser) and a rail tab's list.
import { keep, useKept } from "./kept";

const SIDEBAR_WIDTH = "sidebar-width";
// The home sidebar's width as it comes, and how narrow and wide it goes (Slack's).
const SIDEBAR = { start: 318, least: 180, most: 450 };

const within = (value: number, least: number, most: number) => Math.min(most, Math.max(least, Math.round(value)));

/** The home sidebar's width, and keeping a new one. */
export function useSidebarWidth(): [number, (width: number) => void] {
  const width = Number(useKept(SIDEBAR_WIDTH)) || SIDEBAR.start;
  return [within(width, SIDEBAR.least, SIDEBAR.most), (next) => keep(SIDEBAR_WIDTH, String(within(next, SIDEBAR.least, SIDEBAR.most)))];
}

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
        if (event.key === "ArrowLeft" || event.key === "ArrowRight") onWidth?.(within(width + (event.key === "ArrowLeft" ? -10 : 10), least, most()));
      }}
      onPointerDown={(event) => {
        const from = event.clientX - width;
        const panel = event.currentTarget.closest<HTMLElement>(".m-panel");
        let last = width;
        const move = (next: PointerEvent) => {
          last = within(next.clientX - from, least, most());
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
