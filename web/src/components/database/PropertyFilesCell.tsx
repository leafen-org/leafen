import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import {
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { getFiles } from "@atlaskit/pragmatic-drag-and-drop/external/file";
import { useTranslation } from "react-i18next";
import { dropTargetForFiles } from "@/lib/fileDropTarget";
import { placeAround, popoverRectOf, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { usePublicFileUrl } from "@/lib/publicFileUrls";
import type { UploadProgress } from "@/lib/storage";
import { safeStoredFileUrl } from "@/lib/urls";
import type { DbProperty, FileAttachment, Page } from "@/lib/types";
import { isImageAttachment, linkedFile, normalizeFileAttachments } from "./files";
import { externalDragHasFiles } from "../editor/fileDrop";
import { Download, Plus } from "../icons";
import { UploadProgressBar, UploadProgressValue } from "../import/UploadProgressBar";
import { uploadBarProgress } from "@/lib/uploadShareShown";
import { openEditorFromCellBackground } from "./PropertyCellMenu";
import { FilesEditorFrame } from "./FilesEditorFrame";
import { touchScreen } from "@/lib/screenKind";
import { useStateUnlessSame } from "@/lib/useStateUnlessSame";
import {
  FileImagePreview,
  FileThumb,
  PropertyFileOpenLink,
  PropertyFileListItem,
  resolvedFileActionUrl,
  triggerFileDownload,
  uploadProgressText,
} from "./PropertyFilesCellView";
import { FilesAddWindow } from "./PropertyFilesAddWindow";
import { FilesCardStyleContext, FilesLineContext } from "./filesCardStyle";
import { PinnedFiles, PinnedFilesRead } from "./PinnedFiles";
import { PropertyFilesGallery } from "./PropertyFilesGallery";
import { PropertyFileRenamePopover, renamedFileName } from "./PropertyFileRenamePopover";
import { PropertyFileTileMenu } from "./PropertyFileTileMenu";
import { capturePropertyCellRequest, type PropertyCellEnvironment, type PropertyCellRequest } from "./propertyCellTypes";
import { useOptionalProductToast } from "@/lib/productToast";
import styles from "./databaseSheet";
import { uploadRefusalReason } from "@/lib/uploadRefusal";
import { restoreFocusUnlessChosen } from "./tableCellKeys";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import { useDragReorder } from "@/lib/useDragReorder";
import { relationIdsMoved } from "./PropertyRelationCell";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { ownWords } from "@/lib/textDirection";


export function PropertyFilesCell({ row, prop, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
} & PropertyCellEnvironment) {
  const { t } = useTranslation(["propertyCell", "common"]);
  const publicFileUrl = usePublicFileUrl();
  const toast = useOptionalProductToast();
  const [open, setOpen] = useState(false);
  const readOnly = useCellReadOnly();
  const [addOpen, setAddOpen] = useState(false);
  // Whether the add window was opened from its "+" line, which then takes the
  // focus back once a file is added; opened by itself on an empty value, no
  // line is ringed (closeAddWindow).
  const [addFromLine, setAddFromLine] = useState(false);
  // Whether the add window closing now leaves the focus on nothing (addLink).
  const leaveFocus = useRef(false);
  const [fileMenuId, setFileMenuId] = useState<string | null>(null);
  // The file being renamed, and the "⋯" its name's window hangs from.
  const [renaming, setRenaming] = useState<{ id: string; from: HTMLElement | null } | null>(null);
  const [renameDraft, setRenameDraft] = useState("");
  const [uploadError, setUploadError] = useState("");
  const [fileDropActive, setFileDropActive] = useState(false);
  const [uploadProgress, setUploadProgress] = useStateUnlessSame<
    { fileName: string; phase: UploadProgress["phase"]; percent: number; waiting?: boolean } | null
  >(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const editorRef = useRef<HTMLDivElement>(null);
  const addLineRef = useRef<HTMLButtonElement>(null);
  const fileMenuTriggerRef = useRef<HTMLButtonElement | null>(null);
  const fileActionMenuRef = useRef<HTMLDivElement | null>(null);
  const files = normalizeFileAttachments(row.properties?.[prop.id]);
  // A page layout's card of its own lays the files out as tiles in its style (PropertyFilesGallery).
  const galleryStyle = useContext(FilesCardStyleContext);
  const gallery = galleryStyle && files.length > 0 ? galleryStyle.style : null;
  // A pinned line's are squares and a count, a press on any opening the list (PinnedFiles).
  const pinned = useContext(FilesLineContext) !== null;
  // Where a file opened in its app is saved back: this file of the row's property (fileOpenRule.ts).
  const place = { pageId: row.id, propertyId: prop.id, workspaceId: row.workspaceId };
  const uploadedFiles = files.filter((file) => file.source !== "external");
  const uploading = uploadProgress !== null;
  // Files dragged in from outside onto the open menu upload here; the shared
  // file drop place owns the drag; every file dropped is added (addUploads).
  const fileDrop = useRef({ uploading, bounds: snapshot.fileDropBounds, addUploads });
  fileDrop.current = { uploading, bounds: snapshot.fileDropBounds, addUploads };
  const dropSurfaceRef = useCallback((element: HTMLDivElement | null) => element ? dropTargetForFiles({
    element,
    canDrop: ({ source }) => !fileDrop.current.uploading && externalDragHasFiles(source.types, fileDrop.current.bounds),
    getDropEffect: () => "copy",
    onDragEnter: () => setFileDropActive(true),
    onDragLeave: () => setFileDropActive(false),
    onDrop: ({ source }) => {
      setFileDropActive(false);
      const selected = getFiles({ source }).filter((file) => file.size > 0);
      if (selected.length > 0) void fileDrop.current.addUploads(selected);
    },
  }) : undefined, []);
  // The list's ground, which holds the focus where no line should: after a
  // file is uploaded from the add window that opened by itself.
  const surfaceRef = useRef<HTMLDivElement | null>(null);
  const holdSurface = useCallback((element: HTMLDivElement | null) => {
    surfaceRef.current = element;
    return dropSurfaceRef(element);
  }, [dropSurfaceRef]);

  // An upload goes on whatever rows change meanwhile, the cell writing with
  // the table's latest ways (cellTakesLatestWays); one for another table,
  // page or session stops.
  const upload = useRef<PropertyCellRequest | null>(null);
  useEffect(() => {
    upload.current?.abort();
    setUploadProgress(null);
  }, [context.dataSourceId, context.pageId, context.sessionIdentity]);

  // The list's file menu; a tile's places itself (PropertyFileTileMenu).
  const filePlace = usePopoverPlacement(fileActionMenuRef, fileMenuId && !gallery ? (size, viewport) =>
    placeAround(popoverRectOf(fileMenuTriggerRef.current)!, size, viewport, { gap: 0 }) : null, [fileMenuId, gallery],
    undefined, { kind: "menu", inside: () => [fileMenuTriggerRef.current], onEscape: () => setFileMenuId(null),
      onOutsidePress: () => setFileMenuId(null) });

  function commit(next: FileAttachment[]) {
    void operations.setValue(row.id, prop, next.length ? next : null, context);
  }

  // A file dropped before or after another takes that place in the value's own
  // order, saved at once; ⌘Z takes it back.
  const reorder = useDragReorder(`files:${row.id}:${prop.id}`, (fileId, targetId, side) => {
    const current = currentFiles();
    const next = relationIdsMoved(current.map((file) => file.id), fileId, targetId, side);
    const byId = new Map(current.map((file) => [file.id, file]));
    if (next) commit(next.flatMap((id) => byId.get(id) ?? []));
  }, { live: true });

  function currentFiles() {
    return normalizeFileAttachments(operations.getCurrentFiles(row.id, prop.id));
  }

  // "⋯" › "삭제" lets the file go from the value at once, the list staying
  // open: uploaded or added by its link alike, saved as a rename or a move
  // is; the server lets go of a stored file no value holds any longer, after
  // a while in which it can come back.
  function removeFile(id: string) {
    const current = currentFiles();
    setFileMenuId(null);
    if (current.some((file) => file.id === id)) commit(current.filter((file) => file.id !== id));
  }

  async function addUploads(list: FileList | readonly File[] | null) {
    // Every file picked, pasted or dropped, uploaded one after another and
    // added after what the value holds. A files property has no limit, so a
    // "limit" its settings kept from the person or relation property it was
    // changed from takes nothing away: before, it took the first file,
    // replaced what the value held and let the rest go without a word.
    // Every file is kept, however many are chosen or pasted at once.
    const selected = Array.from(list ?? []);
    if (selected.length === 0) return;
    const request = capturePropertyCellRequest(context);
    upload.current = request;
    leaveFocus.current = false;
    setUploadError("");
    setOpen(!gallery);
    setAddOpen(true);
    setUploadProgress({ fileName: selected[0]?.name || t("common:labels.untitled"), phase: "preparing", percent: 0 });
    try {
      const uploaded: FileAttachment[] = [];
      for (const [index, file] of selected.entries()) {
        const uploadedFile = await operations.uploadFile(file, row, prop, (progress) => {
          if (request.signal.aborted) return;
          const base = (index / selected.length) * 100;
          const span = 100 / selected.length;
          setUploadProgress({
            fileName: file.name || t("common:labels.untitled"),
            phase: progress.phase,
            percent: base + (progress.percent / 100) * span,
            waiting: progress.waiting,
          });
        }, { signal: request.signal }, context);
        if (request.signal.aborted) return;
        uploaded.push(uploadedFile);
      }
      commit([...currentFiles(), ...uploaded]);
      closeAddWindow();
    } catch (error) {
      if (!request.signal.aborted) setUploadError(uploadRefusalReason(error) ?? t("propertyCell:fileUploadFailed"));
    } finally {
      if (!request.signal.aborted) setUploadProgress(null);
      request.abort();
      if (upload.current === request) upload.current = null;
    }
  }

  function addLink(text: string) {
    // Whatever is typed is taken; only a web address opens
    // (fileAttachmentAddress).
    const typed = text.trim();
    if (!typed) return;
    const url = /^https?:\/\//iu.test(typed) ? safeStoredFileUrl(typed) || typed : typed;
    // A file added by its link is named by the whole link.
    // One the value holds already stays the one it is: nothing is added.
    const current = currentFiles();
    if (!current.some((file) => file.source === "external" && file.url === url)) commit([...current, linkedFile(url)]);
    leaveFocus.current = !addFromLine;
    closeAddWindow();
  }

  // Added, the window closes on the list, the focus back on the line that
  // opened it, ringed. A link added in the window that opened by itself
  // leaves the focus on nothing; Tab then still leaves the list for the cell
  // beside and ⌘⇧O opens the share over it (tableCellEditorTab.ts,
  // TopBarShareFace). Uploaded files give it to the list's ground (not
  // measured). A window opened as it closes keeps the focus (Enter and ⌘⇧O at
  // once, from the empty cell's window and from the "+" line's).
  function closeAddWindow() {
    setUploadError("");
    setAddOpen(false);
    if (leaveFocus.current) return;
    giveFocusBack({ to: addFromLine ? addLineRef.current : surfaceRef.current, keepScroll: true, unlessOpened: true });
  }

  function openEditor() {
    if (readOnly) return;
    leaveFocus.current = false;
    if (!open) {
      // A touch screen's opens on its "+" line alone.
      setAddOpen(files.length === 0 && !touchScreen());
      setAddFromLine(false);
    }
    setOpen(true);
  }

  async function resolveFileAction(file: FileAttachment, action: "download" | "open") {
    const request = capturePropertyCellRequest(context);
    const url = await resolvedFileActionUrl(file, publicFileUrl);
    if (!request.isCurrent()) return;
    if (!url) {
      // A link that is no web address opens nothing; an uploaded file the
      // server can't give says so in a notice over the page, the list
      // left as it was.
      if (file.source !== "external") toast?.notify(t(action === "download" ? "propertyCell:noDownloadUrl" : "propertyCell:noOpenUrl"), "error");
      request.abort();
      return;
    }
    if (action === "download") triggerFileDownload(url, file.name);
    else window.open(url, "_blank", "noopener,noreferrer");
    request.abort();
  }

  async function downloadOne(file: FileAttachment) {
    await resolveFileAction(file, "download");
  }

  // "모두 다운로드하기" takes the uploaded files, which offers it only where
  // one is.
  async function downloadAll() {
    const request = capturePropertyCellRequest(context);
    let downloaded = 0;
    try {
      for (const file of uploadedFiles) {
        const url = await resolvedFileActionUrl(file, publicFileUrl);
        if (!request.isCurrent()) return;
        if (!url) continue;
        triggerFileDownload(url, file.name);
        downloaded += 1;
        await new Promise((resolve) => window.setTimeout(resolve, 120));
        if (!request.isCurrent()) return;
      }
      if (downloaded === 0 && request.isCurrent()) toast?.notify(t("propertyCell:noDownloadUrl"), "error");
    } finally {
      request.abort();
    }
  }

  async function openOriginal(file: FileAttachment) {
    await resolveFileAction(file, "open");
  }

  function startRename(file: FileAttachment) {
    setFileMenuId(null);
    setRenaming({ id: file.id, from: fileMenuTriggerRef.current });
    setRenameDraft(shownFileName(file.name));
  }

  function commitRename(file: FileAttachment) {
    const written = renameDraft.trim();
    setRenaming(null);
    if (!written || written === shownFileName(file.name)) return;
    const current = currentFiles();
    if (!current.some(({ id }) => id === file.id)) return;
    commit(current.map((held) => held.id === file.id ? { ...held, name: renamedFileName(written, held) } : held));
  }

  function closeMenu(restoreFocus = false) {
    setOpen(false);
    setAddOpen(false);
    setFileDropActive(false);
    setFileMenuId(null);
    setRenaming(null);
    if (restoreFocus) restoreFocusUnlessChosen(triggerRef.current);
  }

  const uploadStatus = uploadProgress && (
    <div className={styles.filesUploadProgress} role="status" aria-live="polite">
      <div className={styles.filesUploadProgressHeader}>
        <span>{uploadProgressText(uploadProgress)}</span>
        <strong>{uploadProgress.waiting ? null : <UploadProgressValue progress={uploadBarProgress(uploadProgress)} />}</strong>
      </div>
      <div className={styles.filesUploadProgressName} {...ownWords()}>{uploadProgress.fileName}</div>
      <UploadProgressBar className={styles.filesUploadProgressTrack} label={t("propertyCell:uploadingFile", { name: fileNameInLine(uploadProgress.fileName) })} progress={uploadBarProgress(uploadProgress)} />
    </div>
  );
  const fileMenuStyle = { position: "fixed" as const, right: "auto", bottom: "auto", ...popoverPlacementStyle(filePlace) };
  const menuFile = files.find((file) => file.id === fileMenuId);
  const renamed = files.find((file) => file.id === renaming?.id);
  const renameWindow = renamed ? <PropertyFileRenamePopover file={renamed} anchor={renaming?.from ?? null} wide={!gallery} draft={renameDraft}
    onDraft={setRenameDraft} onCommit={() => commitRename(renamed)} /> : null;
  // Its "+" tile opens the add window under it, as the list's "+" line does; a tile's "⋯" its actions, its new name over it.
  if (gallery) return (
    <PropertyFilesGallery files={files} styleName={gallery} place={place} mode={readOnly ? "read" : "edit"} addRef={addLineRef} adding={addOpen}
      menuFor={fileMenuId} onAdd={() => { setUploadError(""); leaveFocus.current = false; setAddFromLine(true); setAddOpen((current) => !current); }}
      onMenu={(file, trigger) => { fileMenuTriggerRef.current = trigger; setFileMenuId((current) => current === file.id ? null : file.id); }}>
      {menuFile ? <PropertyFileTileMenu file={menuFile} button={fileMenuTriggerRef} close={() => setFileMenuId(null)}
        downloadOne={downloadOne} openOriginal={openOriginal} startRename={startRename} removeFile={removeFile} /> : null}
      {renameWindow}
      {/* 3 under the "+" tile, from its start. */}
      {addOpen ? <FilesAddWindow line={addLineRef} holder={addLineRef} gap={3} returnTo={addLineRef} leavesFocus={() => leaveFocus.current} busy={uploading}
        error={uploadError} status={uploadStatus} onFiles={(list) => { if (!uploading) void addUploads(list.filter((file) => file.size > 0)); }} onLink={addLink}
        onClose={() => { setUploadError(""); setAddOpen(false); }} /> : null}
    </PropertyFilesGallery>
  );

  if (pinned && readOnly && files.length > 0) return <PinnedFilesRead files={files} place={place} name={prop.name} />;

  return (
    <div className={styles.filesCell}>
      <div
        className={styles.filesChips}
        role="group"
        aria-label={prop.name}
        data-file-attachments
        data-empty={files.length === 0 ? "true" : undefined}
        onClick={(event) => openEditorFromCellBackground(event, openEditor)}
      >
        {pinned ? <PinnedFiles files={files} /> : files.map((file) => isImageAttachment(file) ? (
          <span key={file.id} className={styles.fileImageChip}>
            <PropertyFileOpenLink file={file} className={styles.fileChipLink} ariaLabel={t("propertyCell:open", { name: fileNameInLine(file.name) })} place={place}>
              <FileImagePreview file={file} />
            </PropertyFileOpenLink>
          </span>
        ) : (
          <span key={file.id} className={styles.fileChip}>
            <PropertyFileOpenLink file={file} className={styles.fileChipLink} ariaLabel={t("propertyCell:open", { name: fileNameInLine(file.name) })} place={place}>
              <FileThumb file={file} className={styles.fileThumb} iconSize="regular" />
              <span className={styles.fileName} {...ownWords()}>{shownFileName(file.name)}</span>
            </PropertyFileOpenLink>
          </span>
        ))}
        {files.length === 0 && <span className={styles.cellEmpty}>&nbsp;</span>}
        <button ref={triggerRef} type="button" className={styles.propertyCellEditTrigger} aria-label={t("propertyCell:editFiles", { name: prop.name })} aria-haspopup="dialog" aria-expanded={open}
          {...readOnlyStop(readOnly)} onClick={openEditor}>
          <Plus size="tiny" aria-hidden="true" />
        </button>
      </div>
      {open && !readOnly && (
        // The files editor: over the cell from its top left, 240 wide or
        // the cell's width, its files' lines and under a line "모두 다운로드하기" where
        // one is uploaded and "+ 파일 또는 이미지를 추가하세요", which opens the add window
        // under it (FilesAddWindow) — open at once on an empty value, drawn once
        // the list is placed: its layer then stands over the list's, and Escape
        // closes it alone, the list staying.
        <FilesEditorFrame label={t("propertyCell:editFilesProperty")} triggerRef={triggerRef} editorRef={editorRef} onClose={() => closeMenu(true)}>
          {(placed) => <div ref={holdSurface} tabIndex={-1} className={styles.filesMenuDropSurface} data-files-list data-file-drop-zone="true"
            data-file-drop-active={fileDropActive ? "true" : undefined} data-empty={files.length === 0 ? "true" : undefined}
            aria-busy={uploading}>
            {files.length > 0 && (
              <div className={styles.filesMenuList} role="list">
                {files.map((file, index) => (
                  <PropertyFileListItem
                    key={file.id}
                    file={file}
                    place={place}
                    reorder={reorder}
                    neighbours={{ above: files[index - 1]?.id, below: files[index + 1]?.id }}
                    fileMenuId={fileMenuId}
                    fileMenuPlacement={filePlace?.side === "above" ? "above" : "below"}
                    fileMenuStyle={fileMenuStyle}
                    fileMenuTriggerRef={fileMenuTriggerRef}
                    fileActionMenuRef={fileActionMenuRef}
                    closeFileMenu={() => setFileMenuId(null)}
                    toggleFileMenu={(id, trigger) => { fileMenuTriggerRef.current = trigger; setFileMenuId((current) => current === id ? null : id); }}
                    downloadOne={downloadOne}
                    openOriginal={openOriginal}
                    startRename={startRename}
                    removeFile={removeFile}
                  />
                ))}
              </div>
            )}
            {renameWindow}
            {files.length > 0 && <div className={styles.filesMenuRule} role="separator" />}
            <div className={styles.filesMenuAdd}>
              {uploadedFiles.length > 0 && (
                <button type="button" className={styles.filesMenuAction} data-files-download-all onClick={() => void downloadAll()}>
                  <Download size="small" aria-hidden="true" /><span>{t("propertyCell:downloadAll")}</span>
                </button>
              )}
              <button ref={addLineRef} type="button" className={styles.filesMenuAction} aria-haspopup="dialog" aria-expanded={addOpen}
                data-files-add-line onClick={() => { setUploadError(""); leaveFocus.current = false; setAddFromLine(true); setAddOpen((current) => !current); }}>
                <Plus size="small" aria-hidden="true" /><span>{t("propertyCell:addFileOrImage")}</span>
              </button>
            </div>
            {addOpen && placed && (
              <FilesAddWindow line={addLineRef} holder={editorRef} returnTo={addFromLine ? addLineRef : surfaceRef}
                leavesFocus={() => leaveFocus.current} ringsFirst={!addFromLine} busy={uploading} error={uploadError}
                status={uploadStatus}
                onFiles={(list) => { if (!uploading) void addUploads(list.filter((file) => file.size > 0)); }} onLink={addLink}
                onClose={() => { setUploadError(""); setAddOpen(false); }} />
            )}
          </div>}
        </FilesEditorFrame>
      )}
    </div>
  );
}
