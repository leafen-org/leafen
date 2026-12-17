// Files dropped from the computer, as the original takes them: a folder's
// screen, and Home into My Drive, take them, saying while they are dragged
// over where they will go — the folder row they are over, or the folder
// shown —; the other lists take none. Nowhere on the drive does the browser
// open a file dropped where nothing takes it, in place of the drive.
import { useLayoutEffect, useState, type RefObject } from "react";
import { t } from "../i18n";
import { Icon, KindIcon, type IconName } from "../icons";

/** Keeps the browser from opening a file dropped where nothing on the page takes it; once for the page. */
export function keepDropsOnPage(): void {
  const dragged = (event: DragEvent) => event.dataTransfer?.types.includes("Files") ?? false;
  window.addEventListener("dragover", (event) => {
    if (!dragged(event) || event.defaultPrevented) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "none";
  });
  window.addEventListener("drop", (event) => dragged(event) && event.preventDefault());
}

/** Where files dropped go, said under the list as they are dragged over it: the original's pill. */
export function DropHint({ area, name, icon }: { area: RefObject<HTMLElement | null>; name: string; icon: IconName | "folder" }) {
  const [place, setPlace] = useState<{ left: number; bottom: number } | null>(null);
  useLayoutEffect(() => {
    const box = area.current?.getBoundingClientRect();
    if (!box) return;
    // At the foot of the part of the list in view, wherever it is scrolled.
    setPlace({ left: box.left + box.width / 2, bottom: Math.max(0, window.innerHeight - Math.min(box.bottom, window.innerHeight)) + 24 });
  }, [area]);
  if (!place) return null;
  return (
    <div className="drop-hint" style={{ left: place.left, bottom: place.bottom }} role="status">
      <span className="drop-hint-cloud"><Icon name="upload" size={26} /></span>
      <span className="drop-hint-pill">
        {t("upload.dropTo")}
        <span className="drop-hint-place">{icon === "folder" ? <KindIcon kind="folder" size={16} /> : <Icon name={icon} size={16} />}{name}</span>
      </span>
    </div>
  );
}
