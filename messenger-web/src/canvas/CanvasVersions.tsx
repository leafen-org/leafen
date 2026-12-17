// A canvas's versions, as Slack's "버전 내역 보기": each as it stood, who
// edited it last and when, shown beside the list, and put back.
import { generateHTML } from "@tiptap/core";
import { useEffect, useMemo, useState } from "react";

import { act } from "../act";
import { callMethod, cursorOf } from "../api";
import { Over } from "../Confirm";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Words } from "../words";
import { canvasExtensions } from "./schema";
import { clockShape } from "../myPrefs";

type Version = { version: number; title: string; edited: number; user?: string };

export function CanvasVersions(props: { t: Words; language: string; names: Record<string, string>; id: string; writes: boolean; onClose: () => void }) {
  const { t, names } = props;
  const read = useRead<Version>(props.id, async (cursor) => {
    const answer = await callMethod("canvases.versions.list", { canvas_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: (answer.versions as Version[]) ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  const [chosen, setChosen] = useState<number | null>(null);
  const at = chosen ?? read.items[0]?.version ?? null;
  const [shown, setShown] = useState<{ version: number; doc: Record<string, unknown> } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (at === null) return;
    let alive = true;
    setWhy("");
    void callMethod("canvases.versions.get", { canvas_id: props.id, version: String(at) }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      setShown({ version: at, doc: { type: "doc", content: [{ type: "title", content: answer.title_blocks }, ...(answer.blocks as unknown[])] } });
    });
    return () => {
      alive = false;
    };
  }, [at, props.id, turn]);
  // Drawn as words alone: the editor's own shape, with no component in it.
  const html = useMemo(() => {
    if (!shown) return "";
    try {
      return generateHTML(shown.doc, canvasExtensions(false).filter((one) => one.name !== "uniqueID"));
    } catch {
      return "";
    }
  }, [shown]);
  const when = (seconds: number) => new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(seconds * 1000));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-canvas-versions" role="dialog" aria-label={t("seeVersions")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("seeVersions")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-canvas-versions-body">
          <div className="m-canvas-words m-canvas-version">
            {why ? <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={() => setTurn((n) => n + 1)} /> : <div dangerouslySetInnerHTML={{ __html: html }} />}
          </div>
          <nav aria-label={t("seeVersions")}>
            {read.items.map((one) => (
              <button key={one.version} type="button" aria-current={one.version === at} onClick={() => setChosen(one.version)}>
                <strong>{when(one.edited)}</strong>
                <small>{names[one.user ?? ""] ?? ""}</small>
              </button>
            ))}
            <ReadEnd t={t} read={read} />
            {read.known && read.items.length === 0 && <p className="m-empty">{t("noVersions")}</p>}
          </nav>
        </div>
        {props.writes && at !== null && (
          <div className="m-modal-buttons">
            <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => void act("canvases.versions.restore", { canvas_id: props.id, version: String(at) }).then((went) => went && props.onClose())}>{t("restoreVersion")}</button>
          </div>
        )}
      </div>
    </Over>
  );
}
