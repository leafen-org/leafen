// The tabs under a conversation's header, as Slack's: its messages, its
// canvases — the first made in "캔버스 추가", its place then the canvas's tab
// — and lists, its folders of files and links, its pins, its files and links,
// and + for another: Slack's "파일" (a canvas or a list, there already or new),
// "링크", "워크플로" (its "워크플로 추가" window), "폴더", a channel's "채널에
// 템플릿 추가" (channelTemplates) and "탭 편집" (the details' tabs). A right-click on its messages, a canvas or a list opens that
// tab in the split view (splitView.ts), but from the split view itself.
import { useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";

import { act, acted } from "./act";
import { useAgentViews, viewWords } from "./AgentViews";
import { EmojiWords } from "./EmojiFace";
import { GivenPick } from "./GivenPick";
import { CanvasTemplates } from "./TemplateGallery";
import * as I from "./icons";
import { FolderNameWindow, LinkWindow } from "./FolderWindows";
import { FolderFilePick } from "./FolderFilePick";
import { FolderTabRemove } from "./FolderTabRemove";
import type { FrameProps } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import { useNameRules } from "./quick";
import { Submenu, SubmenuRow } from "./Submenu";
import { tabRows } from "./tabOrder";
import { AtPointer } from "./Under";
import { folderNamed, type Folder } from "./useFolders";
import { openInSplit, type SplitView } from "./splitView";
import { useTypedTitle } from "./canvas/typedTitle";
import { useTabs, type Tab } from "./useTabs";
import type { Words } from "./words";
import { useChannelWorkflowCount } from "./workflow/ChannelWorkflows";
import { ChannelWorkflowAdd } from "./workflow/ChannelWorkflowAdd";
import { mayShare } from "./askShare";
import { useChannelRules } from "./channelRules";
import { useFrontline, useGuest } from "./guest";
import { Under } from "./Under";

export function ConversationTabs(props: {
  t: Words;
  channel: string;
  names: Record<string, string>;
  archived: boolean;
  // Its name, as a folder's window says whose links go.
  where: string;
  // Whether the reader is in it: from outside it is only read; and whether
  // it is a channel, whose rule says who changes its tabs.
  member: boolean;
  ruled: boolean;
  view: FrameProps["view"];
  pins: number;
  onView?: FrameProps["onView"];
  // An agent's code channel, whose agents' tabs follow its messages.
  coded?: boolean;
  // Its details opened at their tabs ("탭 편집").
  onEditTabs?: () => void;
  // Whether a tab opens in the split view (not in the split view itself).
  splits?: boolean;
}) {
  const { t, channel, archived, view, onView } = props;
  const kept = useTabs(channel);
  const agentViews = useAgentViews(props.coded ? channel : undefined);
  const { tabs, own, hasFiles } = kept;
  const rules = useNameRules();
  // A canvas's tab follows its title as it is typed.
  const typedTitle = useTypedTitle();
  // The canvas options of a tab's menu, open under it.
  const [options, setOptions] = useState(false);
  // What is open under it: adding a canvas (from which button), a tab's own
  // menu, or picking one that is there already or a template.
  const [menu, setMenu] = useState("");
  // Where a tab's own menu (a right-click on it) opens.
  const [pointed, setPointed] = useState({ x: 0, y: 0 });
  const [picking, setPicking] = useState<"" | "canvas" | "template" | "file">("");
  // "워크플로" opens its window at once; "새 항목 생성" its two kinds.
  const [featuring, setFeaturing] = useState(false);
  const [making, setMaking] = useState(false);
  // The folders' windows: a file or a link into one (chosen there, when none is named), a
  // new folder, and one's name or its going.
  const [filing, setFiling] = useState<{ what: "file" | "link" | "make" | "rename" | "remove"; folder?: Folder } | null>(null);
  const guest = useGuest();
  // A frontline member makes no canvas, list or workflow here, nor adds a template (guest.ts).
  const frontline = useFrontline();
  const [renaming, setRenaming] = useState<{ tab: Tab; label: string } | null>(null);
  // What its folders hold is everyone's there; its tabs, as its rule says.
  const inside = props.member && !archived;
  const changes = useChannelRules(props.ruled ? channel : undefined).mayTab && inside;
  // The tab manager's "New Tab" opens the + menu here.
  useLive((event) => {
    if (event.type === "open_tab_menu" && event.channel === channel && changes) setMenu("add");
    // The channel's ⋮ › "워크플로 추가", as Slack's: the same window as its tabs' +.
    if (event.type === "open_workflow_add" && event.channel === channel) setFeaturing(true);
  });
  const workflows = useChannelWorkflowCount(channel);
  const canvases = tabs.filter((tab) => tab.type === "canvas");

  const made = (id: unknown, kind: Tab["type"] = "canvas") => id && onView?.(`${kind}:${String(id)}`);
  // The conversation's own canvas first, as Slack's; any after it stands on
  // its own, at its top.
  const create = async () => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    const answer = own ? await acted("canvases.create", { channel_id: channel }) : await acted("conversations.canvases.create", { channel_id: channel });
    if (answer.ok) made(answer.canvas_id);
  };
  const pick = async (file: string, kind: Tab["type"]) => {
    const template = picking === "template";
    setPicking("");
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    if (template) {
      const answer = await acted("canvases.copy", { canvas_id: file, channel_id: channel });
      if (answer.ok) made(answer.canvas_id);
    } else if (await act("conversations.tabs.add", { channel, file_id: file })) made(file, kind);
  };
  // A list made here is the conversation's people's to write.
  const createList = async () => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    // Named with its channel, so a shared channel's host makes it.
    const answer = await acted("slackLists.create", { name: t("untitledList"), todo_mode: "true", empty_items: "3", channel_id: channel });
    if (answer.ok && (await act("conversations.tabs.add", { channel, file_id: String(answer.list_id) }))) made(answer.list_id, "list");
  };
  // "캔버스 추가": Slack's three canvas rows (its AI drafts aside: the messenger has no AI of its own).
  const adding = (
    <>
      <div className="m-menu-catch" role="presentation" onClick={() => setMenu("")} />
      <div className="m-menu m-tabs-menu" role="menu">
        {!frontline && <button type="button" role="menuitem" onClick={() => (setMenu(""), void create())}><I.Plus size={16} /><span>{t("newBlankCanvas")}</span></button>}
        <button type="button" role="menuitem" onClick={() => (setMenu(""), setPicking("canvas"))}><I.Canvas size={16} /><span>{t("addExistingCanvas")}</span></button>
        {!frontline && <button type="button" role="menuitem" onClick={() => (setMenu(""), setPicking("template"))}><I.Copy size={16} /><span>{t("startFromTemplate")}</span></button>}
      </div>
    </>
  );
  const folders: Folder[] = kept.folders.map((one) => ({ id: one.folder, title: one.title, bookmarks: [] }));
  // The row's +, in Slack's order: 파일 · 링크 · 워크플로 · 폴더 | 채널에 템플릿 추가 | 탭 편집.
  const plus = (
    <Under label={t("tabAdd")} onClose={() => setMenu("")}>
      <button type="button" role="menuitem" onClick={() => (setMenu(""), setPicking("file"))}><I.Files size={16} /><span>{t("tabFile")}</span></button>
      <button type="button" role="menuitem" onClick={() => (setMenu(""), setFiling({ what: "link" }))}><I.LinkIcon size={16} /><span>{t("tabLink")}</span></button>
      {!guest && !frontline && <button type="button" role="menuitem" onClick={() => (setMenu(""), setFeaturing(true))}><I.Workflow size={16} /><span>{t("tabWorkflow")}</span></button>}
      <button type="button" role="menuitem" onClick={() => (setMenu(""), setFiling({ what: "make" }))}><I.Folder size={16} /><span>{t("tabFolder")}</span></button>
      {props.ruled && !guest && !frontline && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={() => (setMenu(""), broadcast({ type: "open_channel_templates", channel }))}><span>{t("ctAddToChannelMenu")}</span></button>
        </>
      )}
      {props.onEditTabs && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={() => (setMenu(""), props.onEditTabs!())}><span>{t("tabsEdit")}</span></button>
        </>
      )}
    </Under>
  );
  // What makes a new one, at the foot of "탭 추가" (Slack's "새 항목 생성": 캔버스, 리스트).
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
  // Every tab, in its order: shown as far as the row has room, the rest
  // under "더 보기" at its end, as Slack's.
  // (One that opens a menu, not a view — "캔버스 추가" — runs it from "더 보기".)
  const entries: { key: string; of: FrameProps["view"]; Icon: typeof I.Thread; words: string; node: ReactNode; run?: () => void }[] = [];
  const atPointer = (key: string) => (event: MouseEvent) => {
    if (!inside) return;
    event.preventDefault();
    setPointed({ x: event.clientX, y: event.clientY });
    setMenu(key);
  };
  // A tab's own line opening it in the split view.
  const splitLine = (what: SplitView) => props.splits && (
    <button type="button" role="menuitem" onClick={() => (setMenu(""), openInSplit(what))}><I.SidePane size={16} /><span>{t("openTabInSplit")}</span></button>
  );
  const tab = (of: FrameProps["view"], Icon: typeof I.Thread, words: string, hides?: string) =>
    entries.push({
      key: String(of),
      of,
      Icon,
      words,
      node: (
        <span key={String(of)} className="m-menu-holder">
          <button type="button" role="tab" aria-selected={view === of} className="m-tab" onClick={() => onView?.(of)}
            onContextMenu={(hides && changes) || (of === "messages" && props.splits) ? atPointer(String(of)) : undefined}>
            <Icon size={14} />
            <span className="m-tab-words">{words}</span>
          </button>
          {of === "messages" && menu === "messages" && (
            <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>{splitLine({ kind: "conversation", id: channel })}</AtPointer>
          )}
          {hides && menu === String(of) && (
            <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>
              <button type="button" role="menuitem" onClick={() => (setMenu(""), void act("conversations.tabs.setHidden", { channel, type: hides, hidden: "true" }).then((went) => went && view === of && onView?.("messages")))}>
                <span>{t("tabHide")}</span>
              </button>
            </AtPointer>
          )}
        </span>
      ),
    });
  tab("messages", I.Thread, t("tabMessages"));
  for (const one of agentViews) {
    const of: FrameProps["view"] = one.type === "canvas" && one.canvas_id ? `canvas:${one.canvas_id}` : one.type === "list" && one.list_id ? `list:${one.list_id}` : `agent:${one.view_id}`;
    tab(of, one.type === "canvas" ? I.Canvas : one.type === "list" ? I.ListTable : I.Code, viewWords(t, one));
  }
  // With no canvas yet, Slack's "캔버스 추가" right after the messages.
  if (changes && canvases.length === 0) {
    entries.push({
      key: "add-canvas",
      of: "messages",
      Icon: I.Canvas,
      words: t("tabAddCanvas"),
      run: () => setMenu("canvas"),
      node: (
        <span key="add-canvas" className="m-menu-holder">
          <button type="button" className="m-tab" aria-expanded={menu === "canvas"} onClick={() => setMenu(menu === "canvas" ? "" : "canvas")}>
            <I.Canvas size={14} />
            {t("tabAddCanvas")}
          </button>
          {menu === "canvas" && adding}
        </span>
      ),
    });
  }
  const builtIns = { pins: [I.Pin, t("tabPins")], workflows: [I.Workflow, t("wfWorkflows")], files: [I.Files, t("tabFilesLinks")] } as const;
  for (const row of tabRows(kept, { pins: props.pins > 0 && !archived, workflows: workflows > 0, files: hasFiles })) {
    if ("builtIn" in row) {
      if (row.shown) tab(row.builtIn, builtIns[row.builtIn][0], builtIns[row.builtIn][1], row.builtIn);
      continue;
    }
    if ("folder" in row) {
      const folder = folders.find((one) => one.id === row.folder.folder)!;
      const of: FrameProps["view"] = `folder:${folder.id}`;
      const words = folderNamed(t, folder.title);
      const ask = (what: "file" | "link" | "rename" | "remove") => (setMenu(""), setFiling({ what, folder }));
      entries.push({
        key: row.key, of, Icon: I.Folder, words,
        node: (
          <span className="m-menu-holder">
            <button type="button" role="tab" aria-selected={view === of} className="m-tab" onClick={() => onView?.(of)} onContextMenu={atPointer(row.key)}>
              <I.Folder size={14} />
              <span className="m-tab-words">{words}</span>
            </button>
            {menu === row.key && (
              <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>
                <button type="button" role="menuitem" onClick={() => ask("file")}><span>{t("folderFileTo")}</span></button>
                <button type="button" role="menuitem" onClick={() => ask("link")}><span>{t("folderLinkAdd")}</span></button>
                <button type="button" role="menuitem" onClick={() => ask("rename")}><span>{t("folderRename")}</span></button>
                <div className="m-menu-line" role="separator" />
                <button type="button" role="menuitem" className="m-danger-item" onClick={() => ask("remove")}><span>{t("folderRemove")}</span></button>
              </AtPointer>
            )}
          </span>
        ),
      });
      continue;
    }
    const one = row.tab;
    const named = one.label || (one.type === "canvas" ? typedTitle(one.file, one.title) : one.title) || t("untitled");
    // A file's own tab is marked as its kind is, a PDF's page or a file.
    const Icon = one.type === "list" ? I.ListTable : one.type === "file" ? (/\.pdf$/iu.test(one.title) ? I.Pdf : I.File) : I.Canvas;
    entries.push({
      key: one.id,
      of: `${one.type}:${one.file}` as FrameProps["view"],
      Icon,
      words: named,
      node: (
        <span key={one.id} className="m-menu-holder">
          <button
            type="button"
            role="tab"
            aria-selected={view === `${one.type}:${one.file}`}
            className="m-tab"
            onClick={() => onView?.(`${one.type}:${one.file}`)}
            onContextMenu={atPointer(one.id)}
          >
            <Icon size={14} />
            <span className="m-tab-words"><EmojiWords text={named} /></span>
          </button>
          {menu === one.id && (
              <AtPointer at={pointed} label={one.label || one.title || t("untitled")} className="m-tab-menu" onClose={() => (setMenu(""), setOptions(false))}>
                {one.type === "canvas" && (
                  <>
                    <button type="button" role="menuitem" onClick={() => (setMenu(""), broadcast({ type: "copy_canvas_link", file: one.file }))}><span>{t("copyCanvasLink")}</span></button>
                    <SubmenuRow open={options} onOpen={() => setOptions(true)} onClose={() => setOptions(false)} row={<><span>{t("canvasOptions")}</span><I.CaretRight size={14} /></>}>
                        <Submenu className="m-submenu-right">
                          <button type="button" role="menuitemcheckbox" aria-checked={!one.postsUpdates}
                            onClick={() => (setMenu(""), setOptions(false), void act("conversations.tabs.setPostUpdates", { channel, tab_id: one.id, post_updates: String(!one.postsUpdates) }))}>
                            <span className="m-menu-check">{!one.postsUpdates && <I.Check size={14} />}</span><span>{t("noCanvasUpdates")}</span>
                          </button>
                        </Submenu>
                    </SubmenuRow>
                  </>
                )}
                <button type="button" role="menuitem" onClick={() => (setMenu(""), setRenaming({ tab: one, label: one.label || one.title }))}><span>{t("renameTab")}</span></button>
                {one.type !== "file" && splitLine({ kind: "given", view: `${one.type}:${one.file}` })}
                {changes && <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    setMenu("");
                    void act("conversations.tabs.remove", { channel, tab_id: one.id }).then((went) => went && view === `${one.type}:${one.file}` && onView?.("messages"));
                  }}
                >
                  <span>{t("removeTab")}</span>
                </button>}
              </AtPointer>
          )}
        </span>
      ),
    });
  }
  // How many fit: every one is drawn once to be measured, before it is
  // seen, whenever the tabs or the row's width change.
  const row = useRef<HTMLDivElement>(null);
  const [fit, setFit] = useState(Infinity);
  const [width, setWidth] = useState(0);
  const order = entries.map((one) => `${one.key}:${one.words}`).join("|");
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar) return;
    const seen = new ResizeObserver(() => setWidth(bar.clientWidth));
    seen.observe(bar);
    return () => seen.disconnect();
  }, []);
  // Measured again whenever what it shows or its width changed: drawn whole
  // first, then cut where the room ends.
  const measured = useRef("");
  const key = `${order}|${width}|${changes}|${canvases.length}`;
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar || measured.current === key) return;
    if (fit !== Infinity) return void setFit(Infinity);
    measured.current = key;
    const drawn = [...bar.querySelectorAll<HTMLElement>("[data-tab-at]")];
    const left = bar.getBoundingClientRect().left;
    const end = (one: HTMLElement) => one.getBoundingClientRect().right - left;
    const room = bar.clientWidth - (bar.querySelector<HTMLElement>("[data-tab-tail]")?.offsetWidth ?? 0) - 32;
    if (drawn.every((one) => end(one) <= room)) return;
    // Room is left for "더 보기" itself.
    setFit(Math.max(1, drawn.findIndex((one) => end(one) > room - 84)));
  });
  const shown = entries.slice(0, fit), past = entries.slice(fit);
  const pastOpen = past.some((one) => !one.run && one.of === view);
  return (
    <div className="m-tabs" role="tablist" ref={row} data-view-head="">
      {shown.map((one, at) => <span key={one.key} className="m-tab-at" data-tab-at={at}>{one.node}</span>)}
      {past.length > 0 && (
        <span className="m-menu-holder">
          <button type="button" role="tab" aria-selected={pastOpen} className="m-tab" aria-expanded={menu === "past"} onClick={() => setMenu(menu === "past" ? "" : "past")}>
            <span className="m-tab-words">{t("more")}</span>
            <I.Caret size={12} />
          </button>
          {menu === "past" && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setMenu("")} />
              <div className="m-menu m-tabs-menu m-tabs-past" role="menu">
                {past.map((one) => (
                  <button key={one.key} type="button" role="menuitemradio" aria-checked={!one.run && one.of === view}
                    onClick={() => (setMenu(""), one.run ? one.run() : onView?.(one.of))}>
                    {!one.run && one.of === view ? <I.Check size={14} /> : <span className="m-tabs-past-gap" />}
                    <one.Icon size={14} />
                    <span><EmojiWords text={one.words} /></span>
                  </button>
                ))}
              </div>
            </>
          )}
        </span>
      )}
      <span className="m-tab-tail" data-tab-tail>
      {menu === "canvas" && past.some((one) => one.key === "add-canvas") && <span className="m-menu-holder">{adding}</span>}
      {changes && (
        <span className="m-menu-holder">
          <button type="button" className="m-tab" aria-label={t("tabAdd")} aria-expanded={menu === "add"} onClick={() => setMenu(menu === "add" ? "" : "add")}>
            <I.Plus size={14} />
          </button>
          {menu === "add" && plus}
        </span>
      )}
      </span>
      {picking === "template" && <CanvasTemplates t={t} names={props.names} onClose={() => setPicking("")} onPick={(file) => void pick(file, "canvas")} />}
      {picking && picking !== "template" && <GivenPick
        t={t}
        names={props.names}
        kind={picking === "file" ? "tab" : "canvas"}
        title={t(picking === "file" ? "tabAddTitle" : "attachCanvas")}
        look={picking === "file" ? "m-tab-pick" : "m-attach-pick"}
        foot={picking === "file" ? makeNew : undefined}
        onClose={() => (setPicking(""), setMaking(false))}
        onPick={(file, kind) => void pick(file, kind)}
      />}
      {filing?.what === "file" && filing.folder && <FolderFilePick t={t} names={props.names} channel={channel} folder={filing.folder.id} onClose={() => setFiling(null)} />}
      {filing?.what === "link" && <LinkWindow t={t} channel={channel} folder={filing.folder} folders={folders} onClose={() => setFiling(null)} onAdded={(folder) => onView?.(`folder:${folder}`)} />}
      {(filing?.what === "make" || filing?.what === "rename") && <FolderNameWindow t={t} channel={channel} folder={filing.folder} onClose={() => setFiling(null)} />}
      {filing?.what === "remove" && filing.folder && (
        <FolderTabRemove t={t} channel={channel} where={props.where} folder={filing.folder.id} onClose={() => setFiling(null)} onGone={() => view === `folder:${filing.folder!.id}` && onView?.("messages")} />
      )}
      {featuring && <ChannelWorkflowAdd t={t} channel={channel} onClose={() => setFeaturing(false)} />}
      {renaming && (
        <form
          className="m-tab-rename"
          onSubmit={(event) => {
            event.preventDefault();
            void act("conversations.tabs.rename", { channel, tab_id: renaming.tab.id, label: renaming.label.trim() === renaming.tab.title ? "" : renaming.label.trim() }).then((went) => went && setRenaming(null));
          }}
        >
          <input
            autoFocus
            maxLength={80}
            value={renaming.label}
            aria-label={t("renameTab")}
            onChange={(event) => setRenaming({ ...renaming, label: event.target.value })}
            onBlur={() => setRenaming(null)}
            onKeyDown={(event) => event.key === "Escape" && setRenaming(null)}
          />
        </form>
      )}
    </div>
  );
}
