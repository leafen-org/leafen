// A Word, Excel or PowerPoint file opened large on a server with the office
// off: drawn to read by the pages' own preview in its frame (shared-web
// documentPreviewFrame.ts), which scrolls, and asks for a password, by itself.
// Its desk is light whichever theme the screen is in, as the other documents' is.
import { useEffect, useRef, useState } from "react";
import { drawInPreviewFrame, escapeHere, type FramedKind } from "@leafen/shared-web/documentPreviewFrame";
import { OFFICE_DRAWN_MOST, officeReadingOf } from "@leafen/shared-web/officeReading";

import { plainRefusalOf } from "./hostRefusal";
import type { ShownFile } from "./MessageFiles";
import { ShareWhy } from "./ShareWhy";
import type { Words } from "./words";

/** `width`: how wide its pages stand where the window has the room. */
export function FramedStage({ t, language, file, width }: { t: Words; language: string; file: ShownFile; width: number }) {
  const [state, setState] = useState<"reading" | "drawn" | "failed">("reading");
  const [why, setWhy] = useState("");
  const place = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let live = true;
    let letGo = () => undefined as void;
    setState("reading");
    setWhy("");
    (async () => {
      // One too large to draw whole in the page is not read at all: its view offers the download.
      if (file.size > OFFICE_DRAWN_MOST) throw new Error("file: too large to draw");
      const answer = await fetch(file.url, { credentials: "same-origin" });
      if (!answer.ok) {
        const said = await plainRefusalOf(answer);
        if (live) setWhy(said);
        throw new Error(`file: ${answer.status}`);
      }
      const bytes = new Uint8Array(await answer.arrayBuffer());
      if (!live || !place.current) return;
      letGo = drawInPreviewFrame(place.current, { kind: officeReadingOf(file.name, file.mimetype)!.kind as FramedKind, name: file.name, bytes }, {
        title: file.name, language, dark: false, width,
        words: { sealedTitle: t("fileShutTitle"), sealedBody: t("fileShutBody"), sealedWrong: t("fileShutWrong"), sealedPassword: t("fileShutPassword"), sealedOpen: t("fileShutOpen") },
        onDone: (done) => {
          if (!live || done === "shown") return;
          if (done === "shut") setWhy("file_shut");
          setState("failed");
        },
        onEscape: escapeHere,
      });
      setState("drawn");
    })().catch(() => live && setState("failed"));
    return () => {
      live = false;
      letGo();
    };
    // One drawing for the file; its address changing anew draws nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [file.id]);
  return (
    <div className="m-viewer-stage m-document-stage m-framed-stage" data-sheet="">
      {state === "failed" && why ? <ShareWhy t={t} why={why} className="m-document-note" />
        : state !== "drawn" && <p className="m-document-note" role="status">{t(state === "failed" ? "filePreviewFailed" : "loadingWord")}</p>}
      <div className="m-framed-place" ref={place} hidden={state !== "drawn"} />
    </div>
  );
}
