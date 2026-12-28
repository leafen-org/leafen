import { type PointerEvent, useRef } from "react";
import { panCamera, pinchCamera, type MapCamera, type MapViewport } from "./mapViewModel";

/** A press that moves less than this is a press; more pans the map. */
const PRESS_SLOP = 4;

type Finger = { left: number; top: number; /** It came down on one of the map's own buttons or pins, which take a press of their own. */ onButton: boolean };

/**
 * The mouse, or the fingers, on a map: one drags it along; two make it larger
 * as they part and smaller as they close, by as much as the distance between
 * them, what was between them staying there. One lifted, the other drags on
 * from where it is. A press that neither moved nor was one of two is `onPress`,
 * at its place in the map.
 */
export function useMapFingers({ viewport, onMove, onPress }: {
  viewport: MapViewport;
  onMove(next: (camera: MapCamera) => MapCamera): void;
  onPress?(left: number, top: number): void;
}) {
  const fingers = useRef(new Map<number, Finger>());
  /** The fingers down now have moved the map. */
  const moved = useRef(false);

  function onPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    const onButton = Boolean((event.target as HTMLElement).closest("button, a"));
    if (event.isPrimary) {
      fingers.current.clear();
      moved.current = false;
    }
    // A mouse on a pin or a button is that one's alone; a finger there may be the first of two.
    if (fingers.current.size > 1 || (onButton && event.pointerType !== "touch")) return;
    fingers.current.set(event.pointerId, { left: event.clientX, top: event.clientY, onButton });
    const pinching = fingers.current.size > 1;
    if (pinching) moved.current = true;
    if (!onButton || pinching) for (const id of fingers.current.keys()) event.currentTarget.setPointerCapture(id);
  }

  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const finger = fingers.current.get(event.pointerId);
    if (!finger) return;
    const now = { ...finger, left: event.clientX, top: event.clientY };
    const dx = now.left - finger.left, dy = now.top - finger.top;
    const other = [...fingers.current].find(([id]) => id !== event.pointerId)?.[1];
    if (!moved.current && (finger.onButton || Math.hypot(dx, dy) < PRESS_SLOP)) return;
    moved.current = true;
    fingers.current.set(event.pointerId, now);
    if (!other) {
      onMove((camera) => panCamera(camera, dx, dy));
      return;
    }
    const map = event.currentTarget.getBoundingClientRect();
    const inMap = ({ left, top }: Finger) => ({ left: left - map.left, top: top - map.top });
    onMove((camera) => pinchCamera(camera, [inMap(finger), inMap(other)], [inMap(now), inMap(other)], viewport));
  }

  function onPointerUp(event: PointerEvent<HTMLDivElement>) {
    const finger = fingers.current.get(event.pointerId);
    if (!finger) return;
    fingers.current.delete(event.pointerId);
    if (moved.current || finger.onButton || event.type !== "pointerup") return;
    const map = event.currentTarget.getBoundingClientRect();
    onPress?.(event.clientX - map.left, event.clientY - map.top);
  }

  return { onPointerDown, onPointerMove, onPointerUp, onPointerCancel: onPointerUp };
}
