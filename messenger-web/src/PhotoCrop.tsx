// The square cut of a picture, as Slack's cropper: the picture fitted into a
// square box from its top left, the part outside the cut shaded, the cut
// moved by its inside, sized from its corners (staying square, within the
// picture) and drawn anew where the picture is pressed outside it; the arrow
// keys move it a pixel (ten with Shift).
import { useRef, type PointerEvent as ReactPointerEvent } from "react";

/** A square on the picture as drawn: its left, top and side, in box pixels. */
export type Cut = { x: number; y: number; side: number };

/** The picture's size as drawn in a box of `box` pixels a side. */
export function fitted(width: number, height: number, box: number) {
  const scale = Math.min(box / width, box / height);
  return { width: width * scale, height: height * scale, scale };
}

/** The largest square in the middle of a picture drawn so. */
export function middleCut(width: number, height: number): Cut {
  const side = Math.min(width, height);
  return { x: (width - side) / 2, y: (height - side) / 2, side };
}

const SMALLEST = 20;

export function PhotoCrop(o: { src: string; width: number; height: number; box: number; cut: Cut; label: string; onCut: (cut: Cut) => void }) {
  const shown = fitted(o.width, o.height, o.box);
  const area = useRef<HTMLDivElement>(null);
  const keep = (cut: Cut): Cut => {
    const side = Math.max(SMALLEST, Math.min(cut.side, shown.width, shown.height));
    return { side, x: Math.min(Math.max(0, cut.x), shown.width - side), y: Math.min(Math.max(0, cut.y), shown.height - side) };
  };
  const at = (event: { clientX: number; clientY: number }) => {
    const box = area.current!.getBoundingClientRect();
    return { x: Math.min(Math.max(0, event.clientX - box.left), shown.width), y: Math.min(Math.max(0, event.clientY - box.top), shown.height) };
  };
  // A square from a fixed corner to the pointer, within the picture.
  const fromCorner = (fixed: { x: number; y: number }, to: { x: number; y: number }): Cut => {
    const right = to.x >= fixed.x;
    const down = to.y >= fixed.y;
    const room = Math.min(right ? shown.width - fixed.x : fixed.x, down ? shown.height - fixed.y : fixed.y);
    const side = Math.max(SMALLEST, Math.min(room, Math.max(Math.abs(to.x - fixed.x), Math.abs(to.y - fixed.y))));
    return keep({ side, x: right ? fixed.x : fixed.x - side, y: down ? fixed.y : fixed.y - side });
  };
  const drag = (event: ReactPointerEvent, step: (to: { x: number; y: number }) => Cut) => {
    event.preventDefault();
    event.stopPropagation();
    const target = event.currentTarget as HTMLElement;
    target.setPointerCapture(event.pointerId);
    const move = (moved: PointerEvent) => o.onCut(step(at(moved)));
    const end = () => {
      target.removeEventListener("pointermove", move);
      target.removeEventListener("pointerup", end);
      target.removeEventListener("pointercancel", end);
    };
    target.addEventListener("pointermove", move);
    target.addEventListener("pointerup", end);
    target.addEventListener("pointercancel", end);
  };
  const { cut } = o;
  const corners = [
    ["nw", cut.x + cut.side, cut.y + cut.side],
    ["ne", cut.x, cut.y + cut.side],
    ["sw", cut.x + cut.side, cut.y],
    ["se", cut.x, cut.y],
  ] as const;
  return (
    <div className="m-photo-crop" style={{ width: o.box, height: o.box }}>
      <div
        ref={area}
        className="m-photo-crop-picture"
        style={{ width: shown.width, height: shown.height }}
        onPointerDown={(event) => {
          const start = at(event);
          drag(event, (to) => fromCorner(start, to));
        }}
      >
        <img src={o.src} alt="" draggable={false} />
        <div
          className="m-photo-crop-cut"
          role="slider"
          tabIndex={0}
          aria-label={o.label}
          aria-valuenow={Math.round(cut.side)}
          style={{ left: cut.x, top: cut.y, width: cut.side, height: cut.side }}
          onPointerDown={(event) => {
            const start = at(event);
            const from = cut;
            drag(event, (to) => keep({ ...from, x: from.x + to.x - start.x, y: from.y + to.y - start.y }));
          }}
          onKeyDown={(event) => {
            const step = event.shiftKey ? 10 : 1;
            const moves: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
            const move = moves[event.key];
            if (!move) return;
            event.preventDefault();
            o.onCut(keep({ ...cut, x: cut.x + move[0], y: cut.y + move[1] }));
          }}
        >
          {corners.map(([corner, x, y]) => (
            <span key={corner} className={`m-photo-crop-handle m-${corner}`} onPointerDown={(event) => drag(event, (to) => fromCorner({ x, y }, to))} />
          ))}
        </div>
      </div>
    </div>
  );
}

/** The cut as the picture's own pixels, for users.setPhoto. */
export function cutInPixels(cut: Cut, width: number, height: number, box: number) {
  const { scale } = fitted(width, height, box);
  const side = Math.max(1, Math.min(Math.round(cut.side / scale), width, height));
  const x = Math.min(Math.max(0, Math.round(cut.x / scale)), width - side);
  const y = Math.min(Math.max(0, Math.round(cut.y / scale)), height - side);
  return { crop_x: String(x), crop_y: String(y), crop_w: String(side) };
}
