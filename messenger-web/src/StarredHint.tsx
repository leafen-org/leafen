// Starred with nothing in it: under its head, "중요한 사항은 여기로 끌어
// 놓으세요" in the sidebar's own words, a row dragged onto it starred
// (sidebarDrag.ts).
import { useDropTarget } from "./sidebarDrag";
import type { Words } from "./words";

export function StarredHint({ t, onDrop }: { t: Words; onDrop: (id: string) => void }) {
  const dropRef = useDropTarget(onDrop);
  return (
    <div className="m-starred-hint" role="presentation" ref={dropRef}>
      <span>{t("starredDropHere")}</span>
    </div>
  );
}
