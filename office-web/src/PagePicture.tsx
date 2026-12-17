// A file's first page as a card shows it: the small picture its editor gave
// (pictures.ts), or its kind's mark where there is none yet.
import { useState } from "react";
import { kindInfo, type HomeKind } from "./kinds";

export function PagePicture({ link, kind }: { link?: string; kind: HomeKind }) {
  const [gone, setGone] = useState(false);
  if (!link || gone) return <span className={`kind-mark large kind-${kind}`} aria-hidden>{kindInfo[kind].mark}</span>;
  return <img className="page-picture" src={link} alt="" loading="lazy" draggable={false} onError={() => setGone(true)} />;
}
