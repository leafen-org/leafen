// A canvas or a list among the files, in "모든 파일": its mark, its name —
// "템플릿" after one made a template — and what is said of it — under the
// pointer, what a press does —, its owner's face, its ☆ and its ⋮: 저장됨에
// 추가 · 해야 할 일 추가 · its details, sharing it and its link | 분할 보기로
// 열기 | its owner's, deleting it. Sharing another's is offered once it is read
// whether they let it be.
import { useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { sayDone } from "./act";
import { canvasPath, listPath } from "./address";
import { callMethod } from "./api";
import { GivenDeleteAsk } from "./canvas/DeleteAsk";
import { EmojiWords } from "./EmojiFace";
import { openFileDetails } from "./fileOpening";
import { FileStar } from "./FileSections";
import { GivenShare, type Given } from "./GivenShare";
import { GivenFace } from "./GivenFace";
import * as I from "./icons";
import { MenuParts } from "./MenuParts";
import { fileTodo } from "./list/ListHead";
import { broadcast } from "./liveBus";
import { useNameRules } from "./quick";
import type { Filed } from "./readFiles";
import { isFileSaved, saveFile } from "./SavedFiles";
import { openInSplit, useSplitOffered } from "./splitView";
import { Avatar } from "./ui";
import { Under } from "./Under";
import type { Word, Words } from "./words";

/** What a line and its menu need of the messenger around them. */
export type GivenAround = {
  t: Words;
  me: string;
  names: Record<string, string>;
  team: string;
  workspace: string;
  channelName: (id: string) => string | undefined;
};

// Whom one is given to, and whether the reader may share it, read as it is
// asked for: as its own head has it (canvases.info, slackLists.info).
async function readGiven(kind: "canvas" | "list", id: string): Promise<{ given: Given; mine: boolean; writes: boolean } | null> {
  if (kind === "canvas") {
    const answer = await callMethod("canvases.info", { canvas_id: id });
    if (!answer.ok) return null;
    const given = answer.canvas as Given & { access: string };
    return { given, mine: given.access === "owner", writes: given.access !== "read" };
  }
  const answer = await callMethod("slackLists.info", { list_id: id });
  if (!answer.ok) return null;
  const list = answer.list as { id: string; title: string; user?: string; access: string };
  const { users, channels, everyone, owner_shares } = answer;
  return { given: { id, title: list.title, owner: list.user ?? "", users, channels, everyone, owner_shares }, mine: list.access === "owner", writes: list.access === "write" || list.access === "owner" };
}

/** Sharing one from where it is shown: whether the reader may (look reads it, for another's), asking for it, and its window while it is open. */
export function useGivenSharing(o: Pick<GivenAround, "t" | "me" | "names" | "channelName" | "workspace"> & { kind: "canvas" | "list"; id: string; mine: boolean; link: string }) {
  const { kind, id } = o;
  const [sharing, setSharing] = useState<Given | null>(null);
  const [may, setMay] = useState(false);
  const rules = useNameRules();
  const ownerShares = kind === "list" ? rules.listOwnerShares : rules.canvasOwnerShares;
  const looked = useRef(false);
  const look = () => {
    if (looked.current) return;
    looked.current = true;
    void readGiven(kind, id).then((read) => {
      looked.current = read !== null;
      setMay(Boolean(read && (read.mine || (read.writes && !ownerShares && !read.given.owner_shares))));
    });
  };
  return {
    may: o.mine || may,
    look,
    ask: () => void readGiven(kind, id).then((read) => setSharing(read?.given ?? null)),
    window: sharing && (
      <GivenShare t={o.t} kind={kind} names={o.names} me={o.me} channelName={o.channelName} info={sharing} link={o.link} workspace={o.workspace} say={sayDone} onClose={() => setSharing(null)} />
    ),
  };
}

export function GivenMenu(props: GivenAround & { file: Filed; kind: "canvas" | "list" }) {
  const { t, file, kind } = props;
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const offered = useSplitOffered();
  const mine = file.user === props.me;
  const link = `${linkOrigin()}${(kind === "list" ? listPath : canvasPath)(props.team, file.id)}`;
  const sharing = useGivenSharing({ t, kind, id: file.id, me: props.me, mine, names: props.names, channelName: props.channelName, workspace: props.workspace, link });
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-menu-danger" : undefined} onClick={() => (setOpen(false), run())}>
      {Icon && <Icon size={16} />}
      <span>{t(word)}</span>
    </button>
  );
  const show = () => {
    setOpen(!open);
    if (!open && !mine) sharing.look();
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open}
        onClick={show}><I.Kebab size={18} /></button>
      {open && (
        <Under label={t("moreActions")} className="m-file-under" onClose={() => setOpen(false)}>
          <div role="menu">
            <MenuParts t={t} menu="given" rows={{
              share: sharing.may && item(kind === "list" ? "rowShareList" : "rowShareCanvas", sharing.ask),
              "copy-link": item(kind === "list" ? "rowCopyListLink" : "rowCopyCanvasLink", () => void copyText(link).then((copied) => copied && sayDone(t("linkCopied")))),
              details: item("fileDetailsView", () => openFileDetails(file, props.names[file.user] ?? file.user, new Date(file.created * 1000))),
              split: offered && item("openInSplit", () => openInSplit({ kind: "given", view: `${kind}:${file.id}` }), I.SidePane),
              save: item(isFileSaved(file.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, file.id, sayDone), I.Bookmark),
              todo: item("addTodo", () => fileTodo(t, file.id, sayDone), I.CheckCircle),
              delete: mine && item(kind === "list" ? "rowDeleteList" : "deleteCanvas", () => setAsking(true), undefined, true),
            }} />
          </div>
        </Under>
      )}
      {sharing.window}
      {asking && (
        <GivenDeleteAsk t={t} kind={kind} id={file.id} title={file.title} owner={file.user} created={file.created} me={props.me} names={props.names} onClose={() => setAsking(false)} />
      )}
    </span>
  );
}

export function GivenLine(props: GivenAround & { file: Filed; kind: "canvas" | "list"; about: string }) {
  const { t, file, kind, names } = props;
  const name = names[file.user] ?? file.user;
  return (
    <div className="m-files-line m-files-row">
      <button type="button" className="m-files-open" onClick={() => broadcast({ type: `open_${kind}`, file: file.id })}>
        <GivenFace kind={kind} size={20} />
        <span className="m-attached-words">
          <span className="m-files-title">
            <strong><EmojiWords text={file.title || t("untitled")} /></strong>
            {file.template && <span className="m-template-badge">{t("templateBadge")}</span>}
          </span>
          <small className="m-file-kind">{props.about}</small>
          <small className="m-file-press">{t("openFileWord")}</small>
        </span>
      </button>
      <span className="m-file-line-tools">
        <span className="m-files-face" title={name}><Avatar name={name} size={20} id={file.user} /></span>
        <FileStar t={t} file={file.id} name={file.title || t("untitled")} />
        <GivenMenu {...props} />
      </span>
    </div>
  );
}
