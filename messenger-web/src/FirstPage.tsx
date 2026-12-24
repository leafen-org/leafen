// The head of a document's first page under its card, where it is a
// message's only file: a PDF's as the server draws it, an office file's drawn
// here once it is near the screen, by the module its view reads with
// (shared-web officeReading.ts) — one of a few megabytes at most, so a
// conversation scrolled through reads none of the large ones. What can't be
// drawn leaves the card alone.
import { useEffect, useRef, useState } from "react";
import { drawOfficeFile, officeReadingOf } from "@leafen/shared-web/officeReading";

import { pageAddress } from "./DocumentStage";
import { framedOf, isPdf } from "./fileOpening";
import type { ShownFile } from "./MessageFiles";

const MOST_BYTES = 4 << 20;
const WIDTH = 424;

function OfficePage({ language, file, onNone }: { language: string; file: ShownFile; onNone: () => void }) {
  const place = useRef<HTMLDivElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLElement>(null);
  useEffect(() => {
    const at = root.current!;
    let live = true;
    let letGo: (() => void) | null = null;
    const draw = async () => {
      const answer = await fetch(file.url, { credentials: "same-origin" });
      if (!answer.ok) throw new Error(`file: ${answer.status}`);
      const bytes = new Uint8Array(await answer.arrayBuffer());
      if (!live) return;
      const done = await drawOfficeFile(officeReadingOf(file.name, file.mimetype)!, bytes, file.name, language, at, tabs.current!);
      if (!live) return done?.();
      letGo = done;
      if (!done) onNone();
    };
    const near = new IntersectionObserver((seen) => {
      if (!seen.some((one) => one.isIntersecting)) return;
      near.disconnect();
      void draw().catch(() => live && onNone());
    }, { rootMargin: "300px" });
    near.observe(place.current!);
    return () => {
      live = false;
      near.disconnect();
      letGo?.();
      at.replaceChildren();
    };
    // One drawing for the file; its address changing anew draws nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [file.id]);
  return (
    <div className="m-first-page m-document" ref={place} aria-hidden="true" inert>
      <div className="light" ref={root} />
      <nav ref={tabs} hidden />
    </div>
  );
}

export function FirstPage({ language, file }: { language: string; file: ShownFile }) {
  const [none, setNone] = useState(false);
  // With the office off on the server, an office file's has nothing to be drawn small with.
  if (none || (!isPdf(file) && (file.size > MOST_BYTES || framedOf(file)))) return null;
  if (!isPdf(file)) return <OfficePage language={language} file={file} onNone={() => setNone(true)} />;
  return (
    <div className="m-first-page" aria-hidden="true">
      <img src={pageAddress(file.url, 0, WIDTH)} alt="" loading="lazy" onError={() => setNone(true)} />
    </div>
  );
}
