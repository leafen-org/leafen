// The places the folder picker suggests: those the person last made or put
// something in, the newest first — folders, shared drives by their tops, and
// My Drive where it comes among them. They are read off what the person last
// changed, so what is asked for is as much for someone with ten folders as for
// someone with thousands.
import { useEffect, useState } from "react";
import { api, FOLDER, type DriveFile } from "../api";

/** How many are shown. */
export const SUGGESTED_MOST = 5;
/** How many are read, so that some gone or not helpful leave as many to show. */
const READ_MOST = 8;
/** How many pages of the person's changes are looked through for them: many changes in one folder are one place. */
const PAGES_MOST = 3;

/** The places by their IDs, the last one used first. */
async function placesUsed(without: string[]): Promise<string[]> {
  const used = new Map<string, string>();
  const use = (id: string | undefined, when: string) => {
    if (id && !without.includes(id) && when > (used.get(id) ?? "")) used.set(id, when);
  };
  let token: string | undefined;
  for (let page = 0; page < PAGES_MOST && used.size < READ_MOST; page++) {
    const changed = await api.changedByMe(token);
    for (const file of changed.files) {
      // A folder was made, and put where it is, when it was; renamed or shared since, no place was used.
      const when = file.mimeType === FOLDER ? file.createdTime : file.modifiedByMeTime;
      if (!when || !file.modifiedByMeTime) continue;
      if (file.mimeType === FOLDER) use(file.id, when);
      use(file.parents?.[0], when);
    }
    token = changed.nextPageToken;
    if (!token) break;
  }
  return [...used].sort(([, one], [, other]) => (one < other ? 1 : one > other ? -1 : 0)).slice(0, READ_MOST).map(([id]) => id);
}

/** What is suggested, but for the places in `without`; My Drive last where it isn't among them, null until read. */
export function useSuggestedPlaces(without: string[], root: string, fail: (error: unknown) => void): DriveFile[] | null {
  const [places, setPlaces] = useState<DriveFile[] | null>(null);
  const key = without.join(" ");
  useEffect(() => {
    let live = true;
    (async () => {
      const ids = await placesUsed(key.split(" "));
      if (!ids.includes(root) && !key.split(" ").includes(root)) ids.push(root);
      // One gone from the person's reach meanwhile is left out.
      const read = await Promise.all(ids.map((id) => api.oneOf(id).catch(() => null)));
      if (live) setPlaces(read.filter((place): place is DriveFile => place !== null && place.mimeType === FOLDER && !place.trashed));
    })().catch((error: unknown) => live && (setPlaces([]), fail(error)));
    return () => {
      live = false;
    };
    // What fails is told as the dialog opened.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, root]);
  return places;
}
