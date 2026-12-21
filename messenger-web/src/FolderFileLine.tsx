// A file in a folder at a conversation's top, as Slack's line of it: its
// mark, its name, who shared it and when, and its tools — download, its
// words edited, ⋮ ending with what its folder does with it. Pressed, it
// opens as its kind opens; a canvas or a list, in its own place.
import type { ReactNode } from "react";

import { EmojiWords } from "./EmojiFace";
import { GIVEN_KINDS, kindOf, markOf } from "./fileKinds";
import { openFile } from "./fileOpening";
import { useFileTools } from "./FileTools";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { Filed } from "./readFiles";
import type { Words } from "./words";

/** A file's mark: a canvas's or a list's icon, else its kind's letters. */
export function FolderFileMark({ file }: { file: Filed }) {
  const given = GIVEN_KINDS[file.mimetype];
  if (given) return <span className="m-file-mark">{given === "list" ? <I.ListTable size={18} /> : <I.Canvas size={18} />}</span>;
  return <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>;
}

export function FolderFileLine(o: { t: Words; language: string; me: string; names: Record<string, string>; file: Filed; ends: (close: () => void) => ReactNode }) {
  const { t, file } = o;
  const { kept, windows } = useFileTools(t, o.me);
  const at = new Date(file.created * 1000);
  const sender = o.names[file.user] ?? file.user;
  const day = at.toDateString() === new Date().toDateString() ? t("today") : new Intl.DateTimeFormat(o.language, { month: "long", day: "numeric" }).format(at);
  const given = GIVEN_KINDS[file.mimetype];
  return (
    <div className="m-files-line m-folder-line">
      <button type="button" className="m-files-open" onClick={() => (given ? broadcast({ type: `open_${given}`, file: file.id }) : openFile(file, sender, at))}>
        <FolderFileMark file={file} />
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title || file.name || t("untitled")} /></strong>
          <small>{t("sharedBy", { name: sender, day })}</small>
        </span>
      </button>
      {kept(file, { sender, at }, o.ends)}
      {windows}
    </div>
  );
}
