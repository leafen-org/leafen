// A canvas on the screen: its document, edited together with whoever else
// has it open (useCanvasLive), and what it says around itself — whose it is,
// who has it —, read anew as that changes. Loaded apart from the messenger's
// screens, as it is opened.
import { useEffect, useState } from "react";

import "./canvas.css";
import "./canvasSide.css";
import "./canvasPrint.css";
import { callMethod } from "../api";
import { ReadFailed } from "../FailedLine";
import { useLive } from "../liveBus";
import { useGivenTitle } from "../useTabTitle";
import { CanvasContext, type CanvasNames } from "./blocks";
import { AskAccess } from "../AskAccess";
import { CanvasEditor } from "./CanvasEditor";
import { useCanvasLive } from "./useCanvasLive";

export type CanvasProps = CanvasNames & {
  id: string;
  me: string;
  channels: { id: string; name: string }[];
  // A section to bring into view (its link was followed).
  section?: string;
  // A thread of it to open (the activity named it).
  comment?: string;
  // Its link, and the workspace everyone with it is of.
  link: string;
  workspace: string;
  say: (text: string) => void;
  // Opens a workflow in its builder (the canvas's "자동화 관리").
  openWorkflow: (id: string) => void;
  onGone: () => void;
  // On a page of its own: the browser tab is called by its name.
  alone?: boolean;
  // In a split view beside what was open, what closes it.
  onClose?: () => void;
};

/** What a canvas says around itself (canvases.info). */
export type CanvasInfo = {
  id: string;
  title: string;
  access: "read" | "write" | "owner";
  owner: string;
  created: number;
  updated: number;
  updated_by?: string;
  everyone: "" | "read" | "comment" | "write";
  // Whether the reader may comment on it and react in it, and how many people opened it.
  can_comment?: boolean;
  viewers?: number;
  // Whether its owner alone may share it.
  owner_shares?: boolean;
  is_template: boolean;
  is_empty: boolean;
  users: { id: string; access: string }[];
  channels: { id?: string; access: string }[];
  channel_canvas_of?: string;
};

export default function CanvasPane(props: CanvasProps) {
  const { t, id } = props;
  const { live, why, again } = useCanvasLive(id);
  const [info, setInfo] = useState<CanvasInfo | null>(null);
  // Why what it is (who has it, its versions) couldn't be read: said where its menu stands.
  const [infoWhy, setInfoWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    void callMethod("canvases.info", { canvas_id: id }).then((answer) => {
      if (!alive) return;
      setInfoWhy(answer.ok ? "" : answer.error);
      if (answer.ok) setInfo(answer.canvas as CanvasInfo);
    });
    return () => {
      alive = false;
    };
  }, [id, turn, live?.access]);
  useLive((event) => {
    if (event.type === "file_change" && event.file_id === id) setTurn((n) => n + 1);
    if (event.type === "file_deleted" && event.file_id === id) props.onGone();
  });
  useGivenTitle(props.alone && info ? info.title || t("untitled") : undefined);
  if (!live && why)
    return (
      <div className="m-canvas">
        {why === "canvas_not_found" ? <AskAccess t={t} file={id} shut={t("canvasNotFound")} onOpen={again} /> : <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={again} />}
      </div>
    );
  if (!live) return <div className="m-canvas" aria-busy="true"><div className="m-older" /></div>;
  // The editor is made anew when the document is, or what may be done in it.
  return (
    <CanvasContext.Provider value={props}>
      <CanvasEditor key={`${live.doc.guid}-${live.access}`} {...props} live={live} info={info} infoWhy={infoWhy} onInfo={() => setTurn((n) => n + 1)} />
    </CanvasContext.Provider>
  );
}
