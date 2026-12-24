// The way to an item's folder, shown over its place in a list while the
// pointer rests there: each folder a button that opens it, what comes next on
// the way picked in it. The item's own folder stands where the list has it.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type SyntheticEvent } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { goAlong, wayTo, type Way } from "./wayTo";

/** How long the pointer rests on a place before the way to it comes. */
const WAIT = 340;

type Shown = { file: DriveFile; way: Way; box: DOMRect };

/** What a list's places do as they are pointed at, and the way shown over one. */
export function usePathFlyout(root: string): { point: (file: DriveFile, place: HTMLElement) => void; leave: () => void; flyout: ReactNode } {
  const [shown, setShown] = useState<Shown | null>(null);
  const turn = useRef(0);
  const point = useCallback((file: DriveFile, place: HTMLElement) => {
    const mine = ++turn.current;
    const rested = new Promise((done) => window.setTimeout(done, WAIT));
    void Promise.all([wayTo(file, root), rested]).then(([way]) => {
      // What is right in My Drive, in a shared drive or in Shared with me says all of its way itself.
      if (turn.current !== mine || !place.isConnected || way.folders.length < (way.top === "drives" || way.top === "apps" ? 2 : 1)) return;
      setShown({ file, way, box: place.getBoundingClientRect() });
    });
  }, [root]);
  /** The pointer left the place before the way came: once there, it goes as the pointer leaves it. */
  const leave = useCallback(() => void turn.current++, []);
  const close = useCallback(() => (turn.current++, setShown(null)), []);
  return { point, leave, flyout: shown && <PathFlyout {...shown} root={root} onClose={close} /> };
}

function PathFlyout({ file, way, box, root, onClose }: Shown & { root: string; onClose: () => void }) {
  const panel = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  useLayoutEffect(() => {
    const whole = panel.current;
    const last = whole?.querySelector<HTMLElement>(".path-part:last-child .path-step, .path-step:only-child");
    if (!whole || !last) return;
    const { width, height } = whole.getBoundingClientRect();
    const before = sidesOf(last.getBoundingClientRect()).start - sidesOf(whole.getBoundingClientRect()).start;
    setPlace({ insetInlineStart: Math.max(8, Math.min(sidesOf(box).start - 8 - before, window.innerWidth - 8 - width)), top: box.top + box.height / 2 - height / 2 });
  }, [box]);
  useEffect(() => {
    const away = (event: Event) => !(event.target instanceof Node && panel.current?.contains(event.target)) && onClose();
    const key = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    document.addEventListener("pointerover", away);
    document.addEventListener("pointerdown", away, true);
    document.addEventListener("scroll", away, true);
    document.documentElement.addEventListener("pointerleave", onClose);
    window.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("pointerover", away);
      document.removeEventListener("pointerdown", away, true);
      document.removeEventListener("scroll", away, true);
      document.documentElement.removeEventListener("pointerleave", onClose);
      window.removeEventListener("keydown", key);
    };
  }, [onClose]);
  const step = (at: number, icon: ReactNode, name: string) => (
    <button type="button" className="path-step" tabIndex={-1} data-tip={name} data-tip-place="above" onClick={() => (onClose(), goAlong(way, at, file, root))}>
      {icon} <span className="file-name">{name}</span>
    </button>
  );
  const first = way.top === "mine" ? step(-1, <Icon name="drive" size={18} />, t("nav.myDrive")) : way.top === "shared" ? step(-1, <Icon name="people" size={18} />, t("nav.sharedWithMe"))
    : way.top === "apps" ? step(-1, <Icon name="apps" size={18} />, t("nav.appFiles")) : null;
  // A press on it is no press on the row under it.
  const own = (event: SyntheticEvent) => event.stopPropagation();
  return createPortal(
    <div ref={panel} className="path-flyout" role="group" aria-label={t("path.label")} style={place} onClick={own} onDoubleClick={own} onMouseDown={own} onContextMenu={own}>
      {first}
      {way.folders.map((folder, at) => (
        <span key={folder.id} className="path-part">
          {(first || at > 0) && <Icon name="right" size={24} />}
          {step(at, folder.driveId === folder.id && way.top === "drives" ? <Icon name="sharedDrive" size={18} /> : <KindIcon kind="folder" size={18} color={folder.folderColorRgb} shared={folder.shared} />, folder.name)}
        </span>
      ))}
    </div>,
    document.body,
  );
}
