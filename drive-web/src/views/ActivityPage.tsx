// The Activity page: not the drive's whole history but what asks the person's
// attention — requests for access to their items, approvals to give or that
// ended, items shared with them — each with the button that deals with it.
import { DetailsButton } from "../shell/DetailsButton";
import { ViewList, ViewTop } from "../shell/View";
import { leaveFor, openPlace } from "../shell/openPlace";
import { useRef, useState } from "react";
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { startOf } from "@leafen/shared-web/readingSides";
import { api, type DriveFile, type InboxItem } from "../api";
import { gridOf, useFit, type Column } from "../files/columns";
import { PersonCell } from "../files/cells";
import { fileMenu } from "../files/fileMenu";
import { Menu, type MenuItem } from "../Menu";
import { formatWhen, shownKind } from "../format";
import { useActions } from "../files/actions";
import { LayoutToggle } from "../files/LayoutToggle";
import { Thumbnail } from "../files/Thumbnail";
import { editorKind } from "../files/editors";
import { ListEnd, usePages } from "../files/pages";
import { sentences, t, type MessageKey } from "../i18n";
import { Icon, KindIcon, type IconName } from "../icons";
import { go } from "../router";
import { askedFor, roleName } from "../share/roles";
import { useDrive } from "../state";
import { restoredSaid } from "./restoredSaid";
import { useIntoWorkspaces } from "./workspaceDeeds";

/** The groups, each under its mark and name, in this order: Approvals, then Access requests, then the rest. */
const groups: { kinds: InboxItem["kind"][]; title: MessageKey; icon: IconName }[] = [
  { kinds: ["approvalRequest", "signatureRequest", "approvalResult", "signatureResult"], title: "inbox.approvalResults", icon: "person" },
  { kinds: ["accessRequest", "accessDenied"], title: "inbox.accessRequests", icon: "share" },
  { kinds: ["comment"], title: "inbox.comments", icon: "comment" },
  { kinds: ["templateRequest", "templateResult"], title: "inbox.templates", icon: "file" },
  { kinds: ["letter"], title: "inbox.letters", icon: "mail" },
  { kinds: ["restore"], title: "inbox.restores", icon: "restore" },
  { kinds: ["share"], title: "inbox.shared", icon: "people" },
];

/**
 * The list's columns past the name: what happened (256, 320 with room), the owner, where — the owner going first as it
 * narrows, then the place; its end always holds the button that deals with an item and its menu.
 */
const columns: Column[] = ["activity", "owner", "location"];
const keep: Column[] = ["activity", "location", "owner"];

/** The notices that lead to their item alone. */
const opens = new Set<InboxItem["kind"]>(["share", "letter", "accessDenied", "signatureResult", "restore"]);
/** What a line is about: its file, or a restore, which is of many files and is under its own name and picture. */
const nameOf = (item: InboxItem) => (item.kind === "restore" ? t("rewind.driveTitle") : item.file.name);
const markOf = (item: InboxItem) => (item.kind === "restore" ? <Icon name="restore" size={20} /> : <KindIcon kind={shownKind(item.file)} />);

export function ActivityPage() {
  const { about, tick, fail, layout, setFocused, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  const actions = useActions();
  const into = useIntoWorkspaces();
  const office = useServiceAnswers("office");
  const [again, setAgain] = useState(0);
  // The first page holds every request still open, then the newest notices.
  const { items, more } = usePages(
    (token) => api.inbox(token).then((answer) => ({ items: answer.items, next: answer.nextPageToken })),
    "inbox", `${tick} ${again}`, fail,
  );
  const said = (item: InboxItem) => {
    const who = item.actor.displayName || item.actor.emailAddress;
    switch (item.kind) {
      case "accessRequest":
        return item.for ? t("share.requestForLine", { name: who, whom: item.for, role: roleName(item.role) }) : t(askedFor(item.role), { who });
      case "letter":
        return t("inbox.wrote", { who, subject: item.subject ?? "" });
      case "accessDenied":
        return t("inbox.accessDenied", { who });
      case "approvalRequest":
        return t("inbox.approvalAsked", { who });
      case "approvalResult":
        return t(`approval.status.${item.role}` as MessageKey);
      case "comment":
        return t(item.role === "assigned" ? "inbox.commentAssigned" : item.role === "replied" ? "inbox.commentReplied" : "inbox.commentMentioned", { who });
      case "signatureRequest":
        return t("inbox.signatureAsked", { who });
      case "signatureResult":
        return t(item.role === "COMPLETED" ? "inbox.signed" : item.role === "DECLINED" ? "inbox.signDeclined" : "inbox.signCanceled");
      case "templateRequest":
        return t("inbox.templateAsked", { who });
      case "restore": {
        const came = item.restored ? restoredSaid(item.restored) : "";
        return item.role ? sentences([t("inbox.restoreStopped"), came]) : came;
      }
      case "templateResult":
        return t(item.role === "APPROVED" ? "inbox.templateApproved" : "inbox.templateDeclined");
    }
    return t("inbox.sharedWithYou");
  };
  // A restore leads to the page that lists the changes, where it can be taken back; any other line's item opens.
  const open = (item: InboxItem) => (item.kind === "restore" ? go("/drive/restore") : actions.open(item.file));
  const deal = (item: InboxItem) => {
    if (item.kind === "accessRequest") return actions.share(item.file, item.refId ?? "");
    if (item.kind === "signatureRequest") return openPlace(`/drive/file/d/${item.file.id}/sign`);
    if (opens.has(item.kind)) return open(item);
    if (item.kind === "comment") return openPlace(`/drive/file/d/${item.file.id}/view?disco=${encodeURIComponent(item.refId ?? "")}`);
    // A template is answered, and seen, in the gallery of its kind of file.
    // Without the office on the server, the file's own details answer it.
    if ((item.kind === "templateRequest" || item.kind === "templateResult") && office) {
      return leaveFor(`/office/${editorKind(item.file.mimeType) ?? "document"}?ftv=1&tab=organization`);
    }
    setFocused(item.file);
    setDetailsTab("approvals");
    setDetailsOpen(true);
  };
  // The button's word: managing access, signing, opening the comments, opening, or reviewing.
  const dealt = (item: InboxItem) =>
    t(item.kind === "accessRequest" ? "inbox.manageAccess" : item.kind === "signatureRequest" ? "inbox.sign" : item.kind === "comment" ? "inbox.openComments" : opens.has(item.kind) ? "inbox.open" : "inbox.review");
  return (
    <div className="file-view">
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("nav.activity")}</h1>
          {/* The layout and the details beside, and its refresh a pill under the title. */}
          <div className="view-tools">
            <LayoutToggle />
            <DetailsButton />
          </div>
        </div>
        <div className="activity-bar">
          <button className="refresh-pill" onClick={() => setAgain(again + 1)}>
            <Icon name="refresh" size={18} />
            {t("inbox.refresh")}
          </button>
        </div>
      </ViewTop>
      <ViewList>
        {items === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : items.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("inbox.emptyTitle")}</h2>
            <p>{t("inbox.emptyBody")}</p>
          </div>
        ) : layout === "grid" ? (
          <div className="file-grid" role="grid" aria-label={t("list.items")}>
            {groups.map((group) => {
              const mine = items.filter((item) => group.kinds.includes(item.kind));
              if (!mine.length) return null;
              return (
                <div key={group.title} role="rowgroup" className="activity-group">
                  <div className="grid-group" role="row">
                    <span role="gridcell">{t(group.title)}</span>
                  </div>
                  <div className="tile-row" role="row">
                    {mine.map((item) => (
                      <div key={item.id} className="tile activity-tile" role="gridcell" tabIndex={-1} onDoubleClick={() => open(item)}>
                        <div className="tile-head">
                          {markOf(item)}
                          <span className="tile-name">{nameOf(item)}</span>
                        </div>
                        <div className="tile-body">
                          {item.kind === "restore" ? <Icon name="restore" size={64} /> : <Thumbnail file={item.file} size={64} />}
                        </div>
                        <div className="activity-said">
                          {said(item)} • {formatWhen(item.time)}
                        </div>
                        <button className="text-button" onClick={() => deal(item)}>
                          {dealt(item)}
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              );
            })}
            <ListEnd more={more} />
          </div>
        ) : (
          <ActivityTable
            items={items}
            said={said}
            deal={deal}
            dealt={dealt}
            more={more}
            menuFor={(file) =>
              fileMenu([file], actions, {
                into,
                elsewhere: true, asksToSign: about.leafenCanRequestSignatures,
                showDetails: (_file, tab, part) => (setFocused(file), setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
              })
            }
            onOpen={open}
          />
        )}
      </ViewList>
    </div>
  );
}

/** The list of what asks attention, its columns fitted to its width. */
function ActivityTable({ items, said, deal, dealt, more, menuFor, onOpen }: {
  items: InboxItem[]; said: (item: InboxItem) => string; deal: (item: InboxItem) => void; dealt: (item: InboxItem) => string;
  more: Parameters<typeof ListEnd>[0]["more"]; menuFor: (file: DriveFile) => MenuItem[]; onOpen: (item: InboxItem) => void;
}) {
  const { about, layout } = useDrive();
  const box = useRef<HTMLDivElement>(null);
  const fit = useFit(box, columns, "activity", layout, keep);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const heads: Record<string, MessageKey> = { activity: "nav.activity", owner: "column.owner", location: "column.location" };
  // An item the person can't open, as one whose request was turned down, is in no place of theirs: the drive tells its name alone.
  const place = (file: DriveFile): { icon: IconName; name: string } | null =>
    file.parents?.[0] === about.rootFolderId ? { icon: "drive", name: t("nav.myDrive") }
      : file.ownedByMe || !file.capabilities ? null : { icon: "people", name: t("nav.sharedWithMe") };
  return (
    <div className="file-table activity-table" role="grid" ref={box} style={{ ["--grid" as string]: gridOf(fit) }}>
      <div className="file-row file-head" role="row">
        <span className="cell">{t("column.name")}</span>
        {fit.columns.map((column) => <span key={column} className="cell">{t(heads[column])}</span>)}
        <span />
      </div>
      {groups.map((group) => {
        const mine = items.filter((item) => group.kinds.includes(item.kind));
        if (!mine.length) return null;
        return (
          <div key={group.title} role="rowgroup">
            <div className="inbox-group"><Icon name={group.icon} size={16} />{t(group.title)}</div>
            {mine.map((item) => {
              const owner = item.file.owners?.[0];
              const where = place(item.file);
              return (
                <div key={item.id} className="file-row" role="row" onDoubleClick={() => onOpen(item)}>
                  <span className="cell">
                    {markOf(item)}
                    <span className="file-name">{nameOf(item)}</span>
                  </span>
                  {fit.columns.map((column) =>
                    column === "activity" ? (
                      <span key={column} className="cell inbox-said">
                        <span>{said(item)} • {formatWhen(item.time)}</span>
                        {/* A request's or an approval's message is read where it is dealt with. */}
                        {item.message && item.kind === "comment" && <span className="muted" data-own-words>{item.message}</span>}
                      </span>
                    ) : column === "owner" ? (
                      <span key={column} className="cell"><PersonCell person={owner} name={owner?.me ? t("owner.me") : owner?.displayName || owner?.emailAddress || ""} /></span>
                    ) : (
                      <span key={column} className="cell col-location">{where && <><Icon name={where.icon} size={18} /> <span className="file-name">{where.name}</span></>}</span>
                    ),
                  )}
                  <span className="cell inbox-actions">
                    <button className="text-button inbox-deal" onClick={() => deal(item)}>{dealt(item)}</button>
                    <button className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu"
                      // A restore is of no one item to act on: its button's place stays empty.
                      style={item.kind === "restore" ? { visibility: "hidden" } : undefined}
                      onClick={(event) => {
                        // Hung from the button's foot at its left, to the right where there is room, as every row's menu.
                        const at = event.currentTarget.getBoundingClientRect();
                        setMenu({ items: menuFor(item.file), x: startOf(at), y: at.bottom });
                      }}>
                      <Icon name="more" size={20} />
                    </button>
                  </span>
                </div>
              );
            })}
          </div>
        );
      })}
      <ListEnd more={more} />
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
