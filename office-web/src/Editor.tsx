// An editor's page: its head — the file's kind, name, save state and Share — over the engine, which opens the file
// through the drive's WOPI host (useOpenFile.ts: how it is opened, held and saved). The person holds the file's lock
// while they edit, so one person edits at a time; another reads it. Where it isn't edited — the person may only read, or
// someone else is editing, or the browser can't draw the engines — the file shows in the package's light view to read.
// What stands beside it, one at a time, is useBeside.tsx's.
import { useCallback, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import type { Kind } from "./engine";
import { t } from "./i18n";
import { download } from "./download";
import { PasswordAsked } from "./sealed";
import { AskKeeping, Introduction, Released, StageSaid, UnsavedAtIdle, useIntroduction } from "./EditorDialogs";
import { useDefaultTemplate } from "./DefaultTemplate";
import { EditorHead } from "./EditorHead";
import { useFileFate } from "./fileFate";
import { homeOf, type HomeKind } from "./kinds";
import { useMenus } from "./menus/useMenus";
import { useReadingMenus } from "./menus/reading";
import { useEditorModes } from "./editorModes";
import { useReadingPrint } from "./readingPrint";
import { useBeside } from "./useBeside";
import { useFilePage } from "./useFilePage";
import { useOpenFile } from "./useOpenFile";
import { useFileStands } from "./fileStands";
import { Band } from "./Band";
import { SignedOut } from "./SignedOut";
import { VersionHistory } from "./VersionHistory";
import { Waiting, WaitingOver, waitsForPages } from "./Waiting";
import { Said } from "./refusals";
import { editsFile } from "./wopi";

const marks: Record<Kind, string> = { docx: "W", xlsx: "X", pptx: "P" };
const homes: Record<Kind, HomeKind> = { docx: "document", xlsx: "spreadsheets", pptx: "presentation" };

export function Editor({ fileId: opened, session, language }: { fileId: string; session: Session; language: string }) {
  const file = useOpenFile({ opened, session, language });
  const { fileId, name, kind, facts, phase, control, canvas, stage, reading, sheets, printing, coming } = file;
  const { state, failing, away, banner, setBanner, holder, free, keptApart, released, unsavedAtIdle, setUnsavedAtIdle, out, unsent, asked, asking } = file;
  const { cropped, opening, looked, untouchable, lightShown, readingAs } = file;
  const { ran, present, saveAgain, takeHere, wantedPages, restore, held, toLeave, settle, letGo, named, signNow, shared, bytes } = file;
  const [naming, setNaming] = useState(false);
  // The first time a person opens an Office file, on any of their devices, the editors introduce themselves.
  const [intro, setIntro] = useIntroduction();
  const beside = useBeside();
  // The editor's version history over the page.
  const [versions, setVersions] = useState(false);
  const stands = useFileStands({
    fileId, name, facts, mark: kind && { mark: marks[kind], kindClass: `kind-${kind}` }, reading: phase.kind === "reading", banner, open: beside.which === "approvals", onOpen: () => beside.pane("approvals"),
  });
  const fate = useFileFate({ user: session.user.id, fileId, name, facts, phase: phase.kind, released, state, unsent, leaving: toLeave, onNamed: named, onFile: stands.heard, pagesWanted: wantedPages });
  const template = useDefaultTemplate({ control: released ? null : control, presentation: kind === "pptx", createdTime: facts?.createdTime, language });
  const { page, over } = useFilePage({
    fileId, name, home: facts ? homeOf(facts.mimeType) : null, facts, session, language, settle, letGo, download,
    onRename: useCallback(() => setNaming(true), []), onVersions: useCallback(() => setVersions(true), []), onComment: beside.comment,
    onShared: shared,
    onPane: beside.pane,
    onPresent: useCallback(() => present.current(), []), onFullScreen: useCallback(() => void stage.current?.requestFullscreen?.().catch(() => undefined), []), onTemplates: template.open,
    onSign: kind === "docx" && phase.kind === "editing" && !released ? signNow : undefined,
    onCitations: beside.citations, onAlternating: beside.alternating,
  });
  const modes = useEditorModes({ kind: phase.kind === "editing" && !released && control !== null ? kind : null, control, settle, bytes, base: readingAs?.base ?? null, name, language,
    reading, sheets, canvas, page });
  const readingPrint = useReadingPrint({ kind, fileId, name, language, bytes });
  const reads = useReadingMenus({ kind, page: modes.page, reading: phase.kind === "reading" || modes.shown, taken: facts?.capabilities?.canDownload !== false,
    editor: editsFile(facts), comments: facts?.capabilities?.canComment !== false, lock: stands.lock("tools"), prints: readingPrint, base: readingAs?.base ?? null, mode: modes.shown ? modes.mode : "editing" });
  const menus = useMenus({ control: released || modes.shown ? null : control, kind, page: modes.page, stem: name, download,
    pdf: printing.pdf, made: printing.made, hold: printing.hold, bytes, onPanel: beside.close, ran: useCallback(() => ran.current(), []),
    waiting: looked === "edit" && phase.kind !== "reading" && phase.kind !== "message" && !modes.shown });
  const besideFile = beside.shown({ fileId, mayComment: facts?.capabilities?.canComment !== false, reading: Boolean(modes.pill), control: released || modes.shown ? null : control,
    approvals: stands.pane })
    ?? ((!released && menus.panel) || template.panel || reads.panel || null);
  return (
    <div className="office">
      {fate}
      <EditorHead
        fileId={fileId}
        name={name}
        format={kind ? { mark: marks[kind], kindClass: `kind-${kind}`, ext: kind, home: homes[kind] } : null}
        facts={facts}
        state={phase.kind === "editing" ? (away && state === "saved" ? "away" : state) : phase.kind === "reading" ? "saved" : null}
        failing={failing} session={session}
        leaving={toLeave}
        menus={cropped && (menus.bar ?? reads.bar)}
        naming={naming}
        onNaming={modes.pill ? undefined : setNaming} mode={modes.pill} lock={kind === "docx" && stands.lock("head")}
        onNamed={named}
        onDetails={page.details}
        onComments={modes.mode === "viewing" ? undefined : beside.toggleComments}
        onPresent={kind !== "pptx" ? undefined : phase.kind === "editing" && !modes.shown ? (at, inWindow) => present.current(at, inWindow) : phase.kind === "reading" || modes.shown ? reads.present : undefined}
        presenter={phase.kind === "editing" && !modes.shown}
        onVersions={() => setVersions(true)}
        onShared={shared}
        coming={coming.mark}
      />
      {versions && (
        <VersionHistory fileId={fileId} name={name} parent={facts?.parents?.[0]} reading={readingAs} held={held} language={language}
          canRestore={phase.kind === "editing" && !released && restore.current !== null}
          onRestore={(version) => restore.current ? restore.current(version) : Promise.reject(new Said(t("versions.cantRestore")))}
          onClose={() => setVersions(false)} />
      )}
      <div>
      {cropped && (menus.tools ?? reads.tools)}
      <Band fileId={fileId} failing={released ? null : failing} free={free} banner={stands.banner} holder={holder} keptApart={keptApart} onHere={() => takeHere.current()} onClose={() => setBanner(null)} />
      {stands.band}
      </div>
      {unsavedAtIdle && <UnsavedAtIdle onKeep={() => setUnsavedAtIdle(false)} onSave={() => (setUnsavedAtIdle(false), saveAgain.current())} />}
      {released && <Released />}
      {out && <SignedOut email={session.user.email} onDownload={unsent ? () => download(unsent.bytes, unsent.name) : undefined} />}
      {asking && <AskKeeping lost={asking.lost} answer={asking.answer} />}
      {intro && phase.kind === "editing" && <Introduction onClose={() => setIntro(false)} />}
      {over}{modes.toast}
      {menus.over}
      {readingPrint.over}
      <div className={`office-body${besideFile ? " with-comments" : ""}`}>
      <div className="office-stage" ref={stage}>
        {asked && <PasswordAsked asked={asked} />}
        {phase.kind === "message" && <StageSaid fileId={fileId} said={phase} />}
        {untouchable && <div className={`office-opening ${opening}${lightShown ? " looked" : ""}`} />}
        {!asked && !waitsForPages(banner) && (phase.kind === "editing" ? opening === "covered" : phase.kind !== "message") && <Waiting of={fileId} light={reading} />}
        {modes.waits && <WaitingOver />}
        <canvas ref={canvas} hidden={phase.kind !== "editing"}
          className={`${cropped ? `crop${menus.bar || modes.shown ? " menus" : ""} ${kind}` : ""}${modes.shown ? " behind" : !lightShown ? "" : opening === "under" ? " under" : " behind"}`} />
        <main className="light" ref={reading} hidden={!lightShown && !modes.shown} />
        <nav className="sheets" ref={sheets} hidden />
      </div>
      {besideFile}</div>
    </div>
  );
}
