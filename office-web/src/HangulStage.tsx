// Where the Hangul editor's page shows the file (HangulEditor.tsx): the studio
// it is edited in, or its pages to read — till the studio has the file, too —,
// and in their place its password asked for, or why there is nothing to show.
import type { RefObject } from "react";
import { PasswordAsked, type Asked } from "./sealed";
import type { MessageKey } from "./i18n";
import { StageSaid } from "./EditorDialogs";
import { Waiting } from "./Waiting";

export type Phase = { kind: "loading" } | { kind: "editing" } | { kind: "reading" } | { kind: "message"; key: MessageKey; values?: Record<string, string> };

export function HangulStage({ fileId, phase, asked, pagesWaited, looked, opening, stage, pages }: {
  fileId: string;
  phase: Phase;
  /** The file's password, asked for. */
  asked: Asked | null;
  /** The band says that its pages are still to be made (Waiting.tsx waitsForPages). */
  pagesWaited: boolean;
  /** Its pages are drawn, before the studio has the file. */
  looked: boolean;
  /** The studio hasn't the file yet; "under" once it has it and is drawn under its pages. */
  opening: boolean | "under";
  stage: RefObject<HTMLDivElement | null>;
  pages: RefObject<HTMLElement | null>;
}) {
  return (
    <div className="office-stage">
      {phase.kind === "message" && <StageSaid fileId={fileId} said={phase} />}
      {phase.kind === "editing" && opening && <div className={`office-opening covered${looked ? " looked" : ""}`} />}
      {asked ? <PasswordAsked asked={asked} /> : !pagesWaited && (phase.kind === "editing" ? opening === true : phase.kind !== "message") && <Waiting of={fileId} light={pages} />}
      <div className={`studio-stage${!looked || !opening ? "" : opening === "under" ? " under" : " behind"}`} ref={stage} hidden={phase.kind !== "editing"} />
      <main className="hwp-pages" ref={pages} hidden={!(phase.kind === "reading" || (looked && (phase.kind === "loading" || (phase.kind === "editing" && opening))))} />
    </div>
  );
}
