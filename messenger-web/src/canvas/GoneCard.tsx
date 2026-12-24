// Where a file, a canvas or a list stood in a canvas and is gone for the
// reader: of a canvas or a list of theirs deleted in the last day, that it was
// deleted, with what puts it back where it was. What anyone else deleted, or
// never let them open, says no more than that it isn't there.
import { useEffect, useState, type ReactNode } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { acted } from "../act";
import { callMethod, list } from "../api";
import * as I from "../icons";
import type { DeletedFile } from "../filesWire.generated";
import { useNames } from "./canvasNames";
import "./goneCard.css";

// Asked once for all the cards drawn together.
let asking: Promise<DeletedFile[]> | null = null;
function deletedByMe(): Promise<DeletedFile[]> {
  asking ??= callMethod("files.listDeleted").then((answer) => {
    window.setTimeout(() => (asking = null), 1000);
    return list(answer, "files") ?? [];
  });
  return asking;
}

/** known: a list seen going, which says so to whoever saw it; children: what is drawn for any other. */
export function GoneCard({ file, known, children }: { file: string; known?: "list"; children?: ReactNode }) {
  const { t } = useNames();
  const [mine, setMine] = useState<DeletedFile | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let here = true;
    void deletedByMe().then((all) => here && setMine(all.find((one) => one.id === file) ?? null));
    return () => void (here = false);
  }, [file]);
  const kind = mine ? (mine.mode === "list" ? "list" : "canvas") : known;
  if (!kind) return children;
  // Back, it is drawn as its files' event comes (cardFile.ts).
  const restore = async () => {
    setBusy(true);
    await acted("files.restore", { file });
    setBusy(false);
  };
  return (
    <div className="m-canvas-gone-given" data-kind={kind} contentEditable={false}>
      <I.Trash size={20} />
      <strong>{t(kind === "list" ? "listDeleted" : "canvasDeleted")}</strong>
      {mine && <p>{sentencePlaces({ restore: <button type="button" className="m-link-button" disabled={busy} onClick={() => void restore()}>{t(kind === "list" ? "restoreList" : "restoreCanvas")}</button> }, (at) => t("deletedByMistake", at))}</p>}
    </div>
  );
}
