// Storage: what the person uses in all, and the files they own by the space
// each takes, the largest first.
import { useRef, useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { api, FOLDER, quoted, SHORTCUT, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { fileMenu } from "../files/fileMenu";
import { useListKeys } from "../files/listKeys";
import { FileTable } from "../files/FileTable";
import { SelectionBar } from "../files/SelectionBar";
import { chipTerms } from "../files/listing";
import { ChipBar } from "../files/SearchChips";
import { asksMore, type Search } from "../files/searchQuery";
import { ListEnd, usePages } from "../files/pages";
import { useHeard } from "../files/following";
import { usePicking } from "../files/picking";
import { fileEdits, keptFiles, orderOf, ruleFor } from "../files/shown";
import { formatSize } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { DetailsButton } from "../shell/DetailsButton";
import { offItems, ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import { useIntoWorkspaces } from "./workspaceDeeds";

/** What holds nothing of its own. */
const bare = [FOLDER, SHORTCUT];

export function Storage() {
  const { about, tick, fail, settings, notify, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  const actions = useActions();
  const into = useIntoWorkspaces();
  const [chips, setChips] = useState<Search>({ words: "" });
  const [largest, setLargest] = useState(true);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [card, setCard] = useState<string | null>(null);
  const area = useRef<HTMLDivElement>(null);
  // Folders and shortcuts take no space.
  const query = ["'me' in owners", "trashed = false", ...bare.map((type) => `mimeType != ${quoted(type)}`), ...chipTerms(chips)].join(" and ");
  const order = largest ? "quotaBytesUsed desc" : "quotaBytesUsed";
  const key = `${query}\n${order}`;
  // One put in the trash or given to another leaves it at once, and one taken back out of the trash or newly put in the
  // drive comes in by its size; narrowed by its chips, only the server says what comes in.
  const narrowed = asksMore(chips);
  ruleFor(key, { belongs: (file) => (file.trashed || !file.ownedByMe || bare.includes(file.mimeType) ? false : narrowed ? undefined : true), compare: orderOf(order) });
  const heard = useHeard(!narrowed);
  const { items: files, more, all } = usePages(
    (token) => api.list(query, order, token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    key, `${tick} ${heard}`, fail, { keep: keptFiles, edits: fileEdits },
  );
  const { selected, setSelected, clear, letGo, picked, select, anchor, setAnchor, cursor, setCursor } = usePicking(files);
  const openMenu = (file: DriveFile, x: number, y: number) =>
    setMenu({
      items: fileMenu(selected.has(file.id) ? picked : [file], actions, {
        into,
        elsewhere: true, asksToSign: about.leafenCanRequestSignatures,
        showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
      }),
      x,
      y,
    });
  // Its list takes the keys the others do (arrows, Enter, ⌥⌘P).
  useListKeys({
    files, all, picked, setSelected, anchor, setAnchor, cursor, setCursor, layout: "list", area, actions,
    folder: null, goUp: null, openMenu, openFolderMenu: null, showCard: setCard, sounds: settings.sounds, notify,
  });
  const used = formatSize(about.storageQuota.usage);
  return (
    <div className="file-view" ref={area} tabIndex={-1} onClick={(event) => offItems(event) && letGo()}>
      <ViewTop>
        <div className="view-head storage-head">
          <h1 className="view-title">{t("nav.storage")}</h1>
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
        {picked.length > 0 ? (
          <SelectionBar files={picked} onClear={clear} onMore={(x, y) => openMenu(picked[0], x, y)} />
        ) : (
          <ChipBar search={chips} onChange={setChips} people={false} />
        )}
      </ViewTop>
      <ViewList>
        <div className="storage-summary">
          <Icon name="cloud" size={32} />
          <div className="storage-total">
            <span>{t("storage.total")}</span>
            <strong>{used}</strong>
          </div>
          {/* Past a line, what each service takes: here the drive alone holds the files. */}
          <span className="storage-line" aria-hidden />
          <div className="storage-service">
            <img src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={24} height={24} />
            <span>{t("app.name")}</span>
            <span>{used}</span>
          </div>
          {about.storageQuota.limit && (
            <div className="storage-part">
              <span>{t("storage.limit")}</span>
              <span>{formatSize(about.storageQuota.limit)}</span>
            </div>
          )}
        </div>
        {files === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : files.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("storage.emptyTitle")}</h2>
            <p>{t("storage.emptyBody")}</p>
          </div>
        ) : (
          <>
            <FileTable
              files={files}
              columns={["used"]}
              layout="list"
              bare
              selected={selected}
              onSelect={select}
              onOpen={actions.open}
              onMenu={openMenu}
              onAction={(action, file) => {
                if (action === "share") actions.share(file);
                if (action === "download") void actions.download([file]);
                if (action === "rename") actions.rename(file);
                if (action === "star") void actions.star([file]);
              }}
              hoverCards={settings.hoverCards}
              cursor={cursor}
              card={card}
              onCardClosed={() => setCard(null)}
              sorted={{ column: "used", descending: largest, by: ["used"], onSort: () => setLargest(!largest) }}
            />
            <ListEnd more={more} />
          </>
        )}
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
