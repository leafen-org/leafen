// A file in a folder at a conversation's top, its line: its mark, its name, who
// shared it and when, and its tools — download, its words edited, ⋮ ending with
// what its folder does with it. Pressed, it opens as its kind opens; a canvas
// or a list, in its own place.

import { EmojiWords } from "./EmojiFace";
import { GIVEN_KINDS, kindOf, markOf } from "./fileKinds";
import { openFile } from "./fileOpening";
import { useFileTools, type KeptIn } from "./FileTools";
import { GivenFace } from "./GivenFace";
import { broadcast } from "./liveBus";
import type { Filed } from "./readFiles";
import type { Words } from "./words";

/** A file's mark: a canvas's or a list's icon, else its kind's letters. */
export function FolderFileMark({ file }: { file: Filed }) {
  const given = GIVEN_KINDS[file.mimetype];
  if (given) return <GivenFace kind={given} />;
  return <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>;
}

/** Who shared a file or a link, and the day. */
export function sharedWords(t: Words, language: string, name: string, at: Date): string {
  if (at.toDateString() === new Date().toDateString()) return t("sharedByToday", { name });
  return t("sharedBy", { name, day: new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at) });
}

export function FolderFileLine(o: { t: Words; language: string; me: string; names: Record<string, string>; file: Filed; ends: KeptIn }) {
  const { t, file } = o;
  const { kept, windows } = useFileTools(t, o.me);
  const at = new Date(file.created * 1000);
  const sender = o.names[file.user] ?? file.user;
  const given = GIVEN_KINDS[file.mimetype];
  return (
    <div className="m-files-line m-folder-line">
      <button type="button" className="m-files-open" onClick={() => (given ? broadcast({ type: `open_${given}`, file: file.id }) : openFile(file, sender, at))}>
        <FolderFileMark file={file} />
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title || file.name || t("untitled")} /></strong>
          <small>{sharedWords(t, o.language, sender, at)}</small>
        </span>
      </button>
      {kept(file, { sender, at }, o.ends)}
      {windows}
    </div>
  );
}
