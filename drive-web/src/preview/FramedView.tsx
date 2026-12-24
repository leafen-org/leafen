// A Word, Excel or PowerPoint file on a server with the office off, drawn to
// read by the pages' own preview in its frame (shared-web
// documentPreviewFrame.ts), which scrolls by itself: over the whole stage, as
// a sheet is, dark as the preview is whichever theme the page is in.
import { useEffect, useRef, useState } from "react";
import { drawInPreviewFrame, escapeHere, type FramedKind } from "@leafen/shared-web/documentPreviewFrame";
import { api } from "../api";
import { editorKind, kinds } from "../files/editors";
import { t } from "../i18n";
import { PAGE_WIDTH } from "./kinds";
import { failureOf, type ViewerProps } from "./viewer";
import { WaitingForFile } from "./Waiting";

export function FramedView({ file, onDrawn, onFailed }: Pick<ViewerProps, "file" | "onDrawn" | "onFailed">) {
  const place = useRef<HTMLDivElement>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  const kind = editorKind(file.mimeType);
  const drawing = `${file.id} ${file.headRevisionId ?? ""} ${kind}`;
  const [drawnOf, setDrawnOf] = useState("");
  // How many times its content was asked for: again where it stopped coming.
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    let live = true;
    let letGo = () => undefined as void;
    const reading = new AbortController();
    api.content(file.id, reading.signal).then((bytes) => {
      if (!live || !place.current || !kind) return;
      letGo = drawInPreviewFrame(place.current, { kind: kinds[kind].ext as FramedKind, name: file.name, bytes }, {
        title: file.name, language: document.documentElement.lang, dark: true, width: PAGE_WIDTH,
        words: { sealedTitle: t("preview.passwordTitle"), sealedBody: t("preview.passwordBody"), sealedWrong: t("preview.passwordWrong"),
          sealedPassword: t("preview.password"), sealedOpen: t("dialog.ok") },
        onDone: (state) => {
          if (!live) return;
          if (state === "failed") return tell.current.onFailed();
          if (state === "shut") return tell.current.onFailed({ message: t("preview.passwordUnknown") });
          setDrawnOf(drawing);
          tell.current.onDrawn();
        },
        onEscape: escapeHere,
      });
      // The frame asks for a password itself, and shows what it draws as it comes.
      setDrawnOf(drawing);
    }).catch((error: unknown) => live && tell.current.onFailed(failureOf(error)));
    return () => {
      live = false;
      reading.abort();
      letGo();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [drawing, asked]);
  return (
    <div className="pv-framed">
      <div className="pv-framed-place" ref={place} />
      {drawnOf !== drawing && <WaitingForFile id={file.id} onAgain={() => setAsked((times) => times + 1)} />}
    </div>
  );
}
