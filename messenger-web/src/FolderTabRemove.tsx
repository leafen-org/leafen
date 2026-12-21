// "폴더 삭제" from a folder's tab, which doesn't know what the folder holds:
// read first, an empty one goes at once, one with links asks.
import { useEffect } from "react";

import { FolderRemove, removeFolder } from "./FolderWindows";
import { useFolders } from "./useFolders";
import type { Words } from "./words";

export function FolderTabRemove(o: { t: Words; channel: string; where: string; folder: string; onClose: () => void; onGone: () => void }) {
  const read = useFolders(o.channel);
  const folder = read.items.find((one) => one.id === o.folder);
  const empty = folder?.bookmarks.length === 0;
  useEffect(() => {
    if (!empty) return;
    o.onClose();
    void removeFolder(o.channel, o.folder).then((went) => went && o.onGone());
  }, [empty]);
  return folder && !empty ? <FolderRemove t={o.t} channel={o.channel} where={o.where} folder={folder} onClose={o.onClose} onGone={o.onGone} /> : null;
}
