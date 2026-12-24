// What a conversation's top takes on, wherever it is asked — the + at the end
// of its tabs (ConversationTabs.tsx) or its details' "탭 관리" (TabsManager.tsx):
// "파일" (a canvas or a list, there already or new), "링크", "워크플로" (its
// "워크플로 추가" window), "폴더" and a channel's "채널에 템플릿 추가"; and
// its canvases: a new one, one there already, one from a template.
// One there already that the conversation's people can't see yet is shared with
// them by standing there: asked first, with what they may do with it, and not
// put there where it isn't to be.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";

import { act, acted } from "./act";
import { mayShare } from "./askShare";
import { canvasFromTemplate } from "./canvas/builtInTemplates";
import { unseenIn, type Put } from "./canvas/GivenAttach";
import { FolderNameWindow, LinkWindow } from "./FolderWindows";
import { GivenPick } from "./GivenPick";
import { useFrontline, useGuest } from "./guest";
import * as I from "./icons";
import { useSignedInID } from "./kept";
import { emptyList } from "./list/templates";
import { broadcast } from "./liveBus";
import { useNameRules } from "./quick";
import { ShareWithAsk, type ShareLevel } from "./ShareWithAsk";
import { CanvasTemplates } from "./TemplateGallery";
import { Under } from "./Under";
import type { Folder } from "./useFolders";
import type { Tab } from "./useTabs";
import type { Words } from "./words";
import { ChannelWorkflowAdd } from "./workflow/ChannelWorkflowAdd";
import "./tabPanes.css";

export type TabAdded = "file" | "link" | "workflow" | "folder" | "template";

/** The lines of a menu that adds one: what each is for under it, where help is asked. */
// flows: whether the workflows there are the reader's to add to.
export function TabAddLines({ t, templates, flows, help, onPick }: { t: Words; templates: boolean; flows: boolean; help?: boolean; onPick: (what: TabAdded) => void }) {
  const guest = useGuest();
  // A frontline member makes no workflow here, nor adds a template (guest.ts).
  const frontline = useFrontline();
  const line = (what: TabAdded, Icon: typeof I.Files, word: string, about?: string) => (
    <button type="button" role="menuitem" onClick={() => onPick(what)}>
      <Icon size={16} />
      {help && about ? <span className="m-tab-add-about"><span>{word}</span><small>{about}</small></span> : <span>{word}</span>}
    </button>
  );
  return (
    <>
      {line("file", I.Files, t("tabFile"))}
      {line("link", I.LinkIcon, t("tabLink"))}
      {flows && !guest && !frontline && line("workflow", I.Workflow, t("tabWorkflow"), t("tabWorkflowHelp"))}
      {line("folder", I.Folder, t("tabFolder"), t("tabFolderHelp"))}
      {templates && !guest && !frontline && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={() => onPick("template")}><span>{t("ctAddToChannelMenu")}</span></button>
        </>
      )}
    </>
  );
}

/** add opens what one asked for takes, canvas one of a canvas's three ways; windows are theirs, to be drawn. own is the
 * conversation's own canvas, "" for none; onMade is told the view of what now stands there. ruled: a channel, which where
 * names; else a direct message, by its people. */
export function useTabAdding(o: { t: Words; channel: string; ruled: boolean; where: string; names: Record<string, string>; own: string; folders: Folder[]; onMade: (view: string) => void }) {
  const { t, channel } = o;
  const me = useSignedInID();
  const rules = useNameRules();
  const frontline = useFrontline();
  const [picking, setPicking] = useState<"" | "canvas" | "template" | "file">("");
  const [asked, setAsked] = useState<"" | "link" | "folder" | "workflow">("");
  // "새 항목 생성": its two kinds.
  const [making, setMaking] = useState(false);
  const [sharing, setSharing] = useState<Put | null>(null);
  const made = (id: unknown, kind: Tab["type"] = "canvas") => id && o.onMade(`${kind}:${String(id)}`);
  // The conversation's own canvas first; any after it stands on its own, at its
  // top.
  const create = async () => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    const answer = o.own ? await acted("canvases.create", { channel_id: channel }) : await acted("conversations.canvases.create", { channel_id: channel });
    if (answer.ok) made(answer.canvas_id);
  };
  const pick = async (file: string, kind: Tab["type"]) => {
    const template = picking === "template";
    setPicking("");
    if (!template && (kind === "canvas" || kind === "list") && (await unseenIn({ kind, id: file }, channel, o.ruled ? "" : me))) return setSharing({ kind, id: file });
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    if (template) {
      const answer = await canvasFromTemplate(t, file, { channel });
      if (answer.ok) made(answer.canvas_id);
    } else if (await act("conversations.tabs.add", { channel, file_id: file })) made(file, kind);
  };
  const share = async ({ kind, id }: Put, level: ShareLevel) => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    if (await act("conversations.tabs.add", { channel, file_id: id, access_level: level })) made(id, kind);
  };
  // A list made here is the conversation's people's to write.
  const createList = async () => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    // Named with its channel, so a shared channel's host makes it.
    const answer = await acted("slackLists.create", { ...emptyList(t), channel_id: channel });
    if (answer.ok && (await act("conversations.tabs.add", { channel, file_id: String(answer.list_id) }))) made(answer.list_id, "list");
  };
  // What makes a new one, at the foot of "탭 추가" ("새 항목 생성": 캔버스, 리스트).
  const makeNew = frontline ? null : (
    <span className="m-menu-holder">
      <button type="button" className="m-plain" aria-expanded={making} onClick={() => setMaking(!making)}><I.Plus size={14} /> {t("tabMakeNew")}</button>
      {making && (
        <Under label={t("tabMakeNew")} onClose={() => setMaking(false)}>
          <button type="button" role="menuitem" onClick={() => (setMaking(false), setPicking(""), void create())}><I.Canvas size={16} /><span>{t("canvas")}</span></button>
          {rules.listsMade && <button type="button" role="menuitem" onClick={() => (setMaking(false), setPicking(""), void createList())}><I.ListTable size={16} /><span>{t("listWord")}</span></button>}
        </Under>
      )}
    </span>
  );
  const add = (what: TabAdded) => {
    if (what === "file") setPicking("file");
    else if (what === "template") broadcast({ type: "open_channel_templates", channel });
    else setAsked(what);
  };
  const windows = (
    <>
      {picking === "template" && <CanvasTemplates t={t} names={o.names} onClose={() => setPicking("")} onPick={(file) => void pick(file, "canvas")} />}
      {picking && picking !== "template" && <GivenPick
        t={t}
        names={o.names}
        kind={picking === "file" ? "tab" : "canvas"}
        title={t(picking === "file" ? "tabAddTitle" : "attachCanvas")}
        look={picking === "file" ? "m-tab-pick" : "m-attach-pick"}
        foot={picking === "file" ? makeNew : undefined}
        onClose={() => (setPicking(""), setMaking(false))}
        onPick={(file, kind) => void pick(file, kind)}
      />}
      {sharing && (
        <ShareWithAsk t={t} label={t(sharing.kind === "list" ? "tabShareListAsk" : "tabShareCanvasAsk")} title={t(sharing.kind === "list" ? "tabShareListAsk" : "tabShareCanvasAsk")} no="cancel"
          onClose={() => setSharing(null)} onShare={(level) => void share(sharing, level)}>
          {sentencePlaces({ channel: <strong>{o.where}</strong> }, (at) => t(sharing.kind === "list" ? "listShareAbout" : "canvasShareAbout", at))}
        </ShareWithAsk>
      )}
      {asked === "link" && <LinkWindow t={t} channel={channel} folders={o.folders} onClose={() => setAsked("")} onAdded={(folder) => o.onMade(`folder:${folder}`)} />}
      {asked === "folder" && <FolderNameWindow t={t} channel={channel} onClose={() => setAsked("")} />}
      {asked === "workflow" && <ChannelWorkflowAdd t={t} channel={channel} onClose={() => setAsked("")} />}
    </>
  );
  return { add, canvas: (way: "new" | "there" | "template") => (way === "new" ? void create() : setPicking(way === "there" ? "canvas" : "template")), windows };
}
