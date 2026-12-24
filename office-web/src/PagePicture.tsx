// A file's first page as a card shows it: the small picture its editor gave
// (pictures.ts), or, where there is none yet, its kind's mark — or the page
// blank, on a home's cards, which name the kind under it.
import { useState } from "react";
import { kindInfo, type HomeKind } from "./kinds";

/** What a file is, by its mark: one of the office's kinds, or a picture, as the drive's lists mark one. */
export type Marked = HomeKind | "image";

export const KindMark = ({ kind, size }: { kind: Marked; size: "tiny" | "small" | "large" }) => (
  <span className={`kind-mark ${size} kind-${kind}`} aria-hidden>{kind === "image" ? "▣" : kindInfo[kind].mark}</span>
);

export function PagePicture({ link, kind }: { link?: string; /** Whose mark stands for a page with no picture; without it that is blank. */ kind?: Marked }) {
  const [gone, setGone] = useState(false);
  if (!link || gone) return kind ? <KindMark kind={kind} size="large" /> : null;
  return <img className="page-picture" src={link} alt="" loading="lazy" draggable={false} onError={() => setGone(true)} />;
}
