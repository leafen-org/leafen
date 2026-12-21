// What a screen asks the drive for someone who came by a link and isn't
// signed in: the one file, and what is in the one folder. The server answers
// them these and the files' content alone, and tells of a file only what is
// asked here (internal/drive/v3/anonymous_read.go).
import { api, call, downloadFrom, query, quoted, type DriveFile } from "../api";
import { zipToDownload } from "../files/downloads";
import type { OpenFileList } from "../filesWire.generated";
import { t } from "../i18n";
import { saidOf } from "../refusals";

const FIELDS = "id,name,mimeType,size,modifiedTime,parents,folderColorRgb,shortcutDetails,capabilities,hasThumbnail,thumbnailLink";

export const readLinked = (id: string) => call<DriveFile>(`/drive/v3/files/${encodeURIComponent(id)}${query({ fields: FIELDS })}`);

export type LinkedSort = { key: "name" | "modifiedTime"; descending: boolean; foldersFirst: boolean };

export const listLinked = (folder: string, sort: LinkedSort, pageToken?: string) =>
  call<Pick<OpenFileList, "nextPageToken"> & { files: DriveFile[] }>(
    `/drive/v3/files${query({
      q: `${quoted(folder)} in parents and trashed = false`,
      orderBy: `${sort.foldersFirst ? "folder," : ""}${sort.key}${sort.descending ? " desc" : ""}`,
      pageToken, pageSize: 200, fields: `nextPageToken,files(${FIELDS})`,
    })}`,
  );

/** How many items the server makes one zip of for someone not signed in (internal/drive/v3/anonymous.go anonymousPicked). */
const PICKED_MOST = 200;

/**
 * Saves one file as it is, or a folder or several as one zip; what fails is
 * told. Answers how many files a zip left out, as the person may not
 * download them.
 */
export async function saveLinked(files: DriveFile[], isFolder: (file: DriveFile) => boolean, failed: (said: string) => void): Promise<number> {
  if (files.length === 1 && !isFolder(files[0])) {
    await api.contentLink(files[0].id).then((address) => downloadFrom(address, ""), (error: unknown) => failed(saidOf(error)));
    return 0;
  }
  if (files.length > PICKED_MOST) {
    failed(t("link.tooMany", { count: PICKED_MOST }));
    return 0;
  }
  // The panel's line says that it failed, and the page why.
  const why = (error: unknown) => {
    const said = saidOf(error);
    failed(said);
    return said;
  };
  const made = await zipToDownload(files.length, (signal) => api.archive(files.map((file) => file.id), signal), why);
  return made?.leftOut ?? 0;
}
