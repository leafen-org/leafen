// Files put in the box before sending: from "+" (AttachMenu.tsx), pasted or
// dropped, each uploading at once (the Web API's files.getUploadURLExternal,
// then its bytes to the address it gives) and shown in the box as a card — a
// picture's small square, any other file's mark, name and kind — with "파일
// 제거" on hover; the message goes with them once they are all up.
import { useEffect, useId, useRef, useState, useSyncExternalStore } from "react";
import { shownFileName } from "@leafen/shared-web/fileNames";

import { act } from "./act";
import { callMethod } from "./api";
import { Wave } from "./ClipPlayer";
import { Over } from "./Confirm";
import { FileDetails } from "./FileDetails";
import { ForwardsInBox } from "./ForwardsInBox";
import { kindOf, kindWords, markOf } from "./fileKinds";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { prefNow, readMyPrefs } from "./myPrefs";
import type { ShownFile } from "./MessageFiles";
import { nameRulesNow } from "./quick";
import { clockOf } from "./recorder";
import type { Words } from "./words";
import { onLeaving } from "./leaving";
import { uploadBegun, uploadEnded, uploadsLeft } from "./uploadsBegun";
import { goingFiles, type Forwarding, type WaitingFile } from "./waitingFiles";

export type { WaitingFile };

/** What a recorded clip says of itself, with its still picture. */
export type ClipFacts = { kind: "audio" | "video"; duration: number; samples: number[]; still?: Blob | null };
type Staged = {
  key: string;
  name: string;
  size: number;
  picture?: string;
  id?: string;
  state: "uploading" | "done" | "failed";
  // Why it isn't up, and putting it up again.
  why?: string;
  again?: () => void;
  // Its name kept on this device until it is up (uploadsBegun.ts); one left unfinished by a page that closed is chosen
  // anew, where it can be.
  begun?: string;
  anew?: boolean;
  clip?: Omit<ClipFacts, "still"> & { url?: string; thumb?: string };
  // Its file details as the reader edited them: its name, and what a
  // picture shows in words (FileDetails).
  title?: string;
  alt?: string;
  // One there was already, put in from the reader's files: it stays as it is.
  picked?: boolean;
  // A canvas or a list put in: its card stands with those of the links in the words (GivenInBox.tsx).
  given?: "canvas" | "list";
  // A message to forward, in place of a file (ForwardsInBox.tsx).
  forward?: Forwarding;
};

// How many files a message takes, and the largest.
const MOST_FILES = 10;
const LARGEST = 2 ** 30;

// What each place's box holds, by the place (its conversation and thread):
// it goes on uploading while the reader is elsewhere, and is there as they
// come back.
const boxes = new Map<string, Staged[]>();
// The files a message took from a box: a draft kept a moment before, heard of after, doesn't bring them back.
const taken = new Set<string>();
const listeners = new Set<() => void>();
let count = 0;

function put(place: string, how: (now: Staged[]) => Staged[]) {
  const next = how(boxes.get(place) ?? NONE);
  if (next.length > 0) boxes.set(place, next);
  else boxes.delete(place);
  for (const heard of listeners) heard();
}
const NONE: Staged[] = [];
// A file going up, or one that didn't, is only here yet.
onLeaving(() => ![...boxes.values()].some((box) => box.some((one) => one.state !== "done")));

/** Files put in a place's draft from elsewhere (a scheduled message put back, another device), in its box too where that
 * holds some already: kept again, it would leave them out. */
export function joinBox(place: string, files: WaitingFile[]) {
  const now = boxes.get(place), come = files.filter((file) => !now?.some((one) => one.id === file.id));
  if (now && come.length > 0) put(place, () => [...now, ...come.map(stagedOf)]);
}

/** Empties a place's box, its files now a draft's elsewhere. */
export function clearBox(place: string) {
  for (const one of boxes.get(place) ?? NONE) uploadEnded(one.begun);
  put(place, () => []);
}
// The places whose boxes were asked for what an earlier page left unfinished there.
const asked = new Set<string>();
const subscribe = (heard: () => void) => {
  listeners.add(heard);
  return () => void listeners.delete(heard);
};

/** A file put on the server: its ID, or why it didn't go. */
export async function upload(file: Blob, name: string): Promise<{ id: string } | { why: string }> {
  if (file.size > LARGEST) return { why: "file_too_large" };
  const answer = await callMethod("files.getUploadURLExternal", { filename: name, length: String(file.size) });
  // The Web API's name for one larger than a file may be says what the box says
  // of it.
  if (!answer.ok) return { why: answer.error === "file_upload_size_restricted" ? "file_too_large" : answer.error };
  // Taken, the upload address says so ("OK - <size>"): a page something in the
  // way answered in its place is no upload.
  const sent = await fetch(String(answer.upload_url), { method: "POST", body: file })
    .then(async (response) => {
      if (response.ok) return (await response.text()).startsWith("OK") ? "" : "network";
      return response.status === 413 ? "file_too_large" : response.status === 507 ? "no_space" : `http_${response.status}`;
    })
    .catch(() => "network");
  return sent ? { why: sent } : { id: String(answer.file_id) };
}

const waitingOf = (one: Staged): WaitingFile => ({
  id: one.id!,
  name: one.name,
  size: one.size,
  ...(one.title && one.title !== one.name ? { title: one.title } : {}),
  ...(one.alt ? { alt_txt: one.alt } : {}),
  ...(one.given && { given: one.given }),
  ...(one.picked && { picked: true }),
  ...(one.forward && { forward: one.forward }),
  ...(one.clip && {
    media: { subtype: `slack_${one.clip.kind}`, duration_ms: one.clip.duration, audio_wave_samples: one.clip.samples },
    ...(one.clip.thumb ? { thumb: one.clip.thumb } : {}),
  }),
});

// One that waited in a draft or a scheduled message, back in a box.
const stagedOf = (file: WaitingFile): Staged => ({
  key: `f${++count}`, name: shownFileName(file.name), title: file.title, alt: file.alt_txt, size: file.size, id: file.id, state: "done", given: file.given, forward: file.forward,
  picked: file.picked, ...(file.url && file.mimetype?.startsWith("image/") && { picture: file.url }),
  clip: file.media && { kind: file.media.subtype === "slack_audio" ? "audio" : "video", duration: file.media.duration_ms, samples: file.media.audio_wave_samples, thumb: file.thumb, url: file.url },
});

/** Files a message took that wait at a place again: a scheduled one's, its words a draft's. */
export const waitsAgain = (files: WaitingFile[]) => files.forEach((one) => taken.delete(one.id));

/** The picture of a file this page put up, "" for none here. */
export const pictureHere = (id: string): string => [...boxes.values()].flat().find((one) => one.id === id && one.picture && !one.clip)?.picture ?? "";

// A file in the box as a message shows it, from this page's own copy.
const shownOf = (one: Staged, user: string): ShownFile => ({
  id: one.id!, name: one.name, title: one.title || one.name, mimetype: one.picture && !one.clip ? "image/png" : "", size: one.size,
  url: one.clip?.url ?? one.picture ?? "", download: "", user, link: "", alt: one.alt ?? "",
  ...(one.clip && { clip: { kind: one.clip.kind, duration: one.clip.duration, samples: one.clip.samples, still: one.picture } }),
});

// The boxes that take files now, by their places.
const taking = new Set<string>();
export const takesFiles = (place: string) => taking.has(place);

/**
 * The files put in a box. place is where it writes (none: a box that keeps
 * nothing once it is gone); draft are the files its draft was left with, and
 * onKept hears what there is to keep with the draft now.
 */
export function useAttachments(o: { t: Words; enabled: boolean; place?: string; draft?: WaitingFile[]; onKept?: () => void; onRefused?: (why: string) => void }) {
  const { t } = o;
  const own = useId();
  const place = o.place ?? own;
  const staged = useSyncExternalStore(subscribe, () => boxes.get(place) ?? NONE);
  // A picture looked at, its details edited; pictures a message took asked
  // for their words in turn.
  const [viewing, setViewing] = useState("");
  const [editing, setEditing] = useState("");
  const [asking, setAsking] = useState<{ id: string; name: string; picture: string }[]>([]);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => () => void (o.place ? undefined : boxes.delete(own)), []);
  // Files let go on the conversation itself come to its box (DropBand.tsx).
  useEffect(() => {
    if (!o.enabled || !o.place) return;
    taking.add(place);
    return () => void taking.delete(place);
  }, [o.enabled, place]);
  useLive((event) => {
    if (event.type === "files_dropped" && event.place === place) add(event.files as File[]);
  });
  // The files the draft here was left with, on another device or before the
  // page was loaded again: known by their IDs, as an address changes each time they are read.
  const left = (o.draft ?? []).map((file) => file.id).join();
  useEffect(() => {
    // A box of no place holds a scheduled message's, whatever took them there.
    const files = (latest.current.draft ?? []).filter((file) => !o.place || !taken.has(file.id));
    if (files.length === 0 || boxes.get(place)?.some((one) => one.why !== "left")) return;
    put(place, (now) => [...files.map(stagedOf), ...now]);
  }, [left, place]);
  // A message to forward is edited, or gone, where it stands: its card says so as the draft is heard of again.
  const told = (o.draft ?? []).flatMap((one) => (one.forward ? [`${one.id} ${one.forward.card?.text ?? ""}`] : [])).join("\n");
  useEffect(() => {
    const now = new Map((latest.current.draft ?? []).flatMap((one) => (one.forward ? [[one.id, one.forward] as const] : [])));
    if (boxes.get(place)?.some((one) => one.forward && now.has(one.id!))) put(place, (all) => all.map((one) => (one.forward ? { ...one, forward: now.get(one.id!) ?? one.forward } : one)));
  }, [told, place]);
  // The files an earlier page began there and never had up: named, the message waiting until each is chosen anew or
  // taken out.
  useEffect(() => {
    if (!o.enabled || !o.place || asked.has(place)) return;
    asked.add(place);
    void uploadsLeft(place).then((names) => {
      const cards = names.map(({ id, name, anew }) => ({ key: `f${++count}`, name: shownFileName(name), size: 0, state: "failed" as const, why: "left", begun: id, anew }));
      if (cards.length > 0) put(place, (now) => [...now, ...cards]);
    });
  }, [o.enabled, place]);

  const kept = () => latest.current.onKept?.();
  const start = (one: Omit<Staged, "state" | "key">, go: () => Promise<Partial<Staged>>) => {
    if ((boxes.get(place)?.length ?? 0) >= MOST_FILES) {
      latest.current.onRefused?.("too_many_files");
      return;
    }
    const key = `f${++count}`, begun = latest.current.place ? uploadBegun(place, one.name, !one.clip) : undefined;
    const patch = (change: Partial<Staged>) => put(place, (now) => now.map((other) => (other.key === key ? { ...other, ...change } : other)));
    const run = () => {
      patch({ state: "uploading", why: undefined });
      void go().then((change) => {
        patch({ again: run, ...change });
        if (change.state !== "done") return;
        kept();
        uploadEnded(begun);
      });
    };
    put(place, (now) => [...now, { ...one, key, begun, state: "uploading" }]);
    run();
  };
  const add = (files: File[]) => {
    if (!o.enabled) return;
    for (const file of files) {
      const picture = file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined;
      start({ name: shownFileName(file.name), size: file.size, picture }, async () => {
        const went = await upload(file, file.name);
        return "id" in went ? { state: "done", id: went.id } : { state: "failed", why: went.why };
      });
    }
  };
  /** A recorded clip: its file, and its still beside it. */
  const addClip = (file: File, facts: ClipFacts) => {
    const { still, ...rest } = facts;
    const clip = { ...rest, url: URL.createObjectURL(file) };
    start({ name: shownFileName(file.name), size: file.size, picture: still ? URL.createObjectURL(still) : undefined, clip }, async () => {
      const [went, thumb] = await Promise.all([upload(file, file.name), still ? upload(still, "still.jpg") : null]);
      if (!("id" in went)) return { state: "failed", why: went.why };
      return { state: "done", id: went.id, clip: { ...clip, thumb: thumb && "id" in thumb ? thumb.id : undefined } };
    });
  };
  /** A file there is already, put in as it is. */
  const pick = (file: ShownFile, given?: "canvas" | "list") => {
    const now = boxes.get(place) ?? NONE;
    if (!o.enabled || now.some((one) => one.id === file.id)) return;
    if (now.length >= MOST_FILES) return latest.current.onRefused?.("too_many_files");
    taken.delete(file.id);
    const { clip, url } = file;
    put(place, () => [...now, {
      key: `f${++count}`, name: shownFileName(file.name), title: file.title, alt: file.alt, size: file.size, id: file.id, state: "done", picked: true, given,
      picture: clip?.still ?? (file.mimetype.startsWith("image/") ? url : undefined),
      clip: clip && { kind: clip.kind, duration: clip.duration, samples: clip.samples, url },
    }]);
    kept();
  };
  const remove = (key: string) => {
    uploadEnded(staged.find((one) => one.key === key)?.begun);
    put(place, (now) => now.filter((one) => one.key !== key));
    kept();
  };
  // One left unfinished, picked again from this computer.
  const chooseAnew = (key: string) => {
    const input = Object.assign(document.createElement("input"), { type: "file" });
    input.onchange = () => {
      if (!input.files?.length) return;
      remove(key);
      add([...input.files]);
    };
    input.click();
  };
  const busy = staged.some((one) => one.state === "uploading");
  const waiting = () => (boxes.get(place) ?? NONE).filter((one) => one.state === "done" && one.id).map(waitingOf);

  const files = staged.filter((one) => !one.given && !one.forward), forwards = staged.filter((one) => one.forward);
  const cards =
    files.length > 0 ? (
      <div className="m-attached" role="list">
        {busy && <div className="m-attached-note" role="status">{t("processingUpload")}</div>}
        {files.map((one) => (
          <div key={one.key} role="listitem" className={`m-attached-card${one.picture ? " m-attached-picture" : ""}${one.state === "failed" ? " m-attached-failed" : ""}`}>
            {one.clip?.kind === "audio" && one.clip.url ? (
              <StagedSound t={t} clip={{ ...one.clip, url: one.clip.url }} />
            ) : one.picture && one.state !== "failed" ? (
              <>
                <button type="button" className="m-attached-look" aria-label={t("previewPicture")} onClick={() => setViewing(one.key)}>
                  <img src={one.picture} alt={one.alt || one.title || one.name} />
                </button>
                {one.clip && <span className="m-attached-play" aria-hidden="true"><I.Play size={14} filled /></span>}
              </>
            ) : (
              <>
                <span className="m-file-mark" data-kind={kindOf(one)}>{markOf(one.name)}</span>
                <span className="m-attached-words">
                  <strong>{one.name}</strong>
                  {one.state === "failed" ? (
                    <small role="alert">
                      {uploadWhy(t, one.why ?? "network")}{" "}
                      {one.again && one.why !== "file_too_large" && <button type="button" className="m-link-button" onClick={one.again}>{t("tryAgain")}</button>}
                      {one.why === "left" && one.anew && <button type="button" className="m-link-button" onClick={() => chooseAnew(one.key)}>{t("chooseAnew")}</button>}
                    </small>
                  ) : (
                    <small>{one.clip ? t(one.clip.kind === "audio" ? "clipAudio" : "clipVideo") : kindWords(t, one.name)}</small>
                  )}
                </span>
              </>
            )}
            {one.state === "uploading" && <span className="m-attached-busy" aria-hidden="true" />}
            <button type="button" className="m-attached-remove" aria-label={t("removeFile")} title={t("removeFile")} onClick={() => remove(one.key)}>
              <I.Close size={12} />
            </button>
          </div>
        ))}
      </div>
    ) : null;
  const looked = staged.find((one) => one.key === viewing && one.picture);
  const edited = staged.find((one) => one.key === editing && one.picture);
  const windows = (
    <>
      {looked && (
        <Over onClose={() => setViewing("")}>
          <div className="m-picture-look" role="dialog" aria-label={looked.title || looked.name} onClick={(event) => event.stopPropagation()}>
            <div className="m-picture-look-head">
              <div>
                <strong>{looked.title || looked.name}</strong>
                <button type="button" className="m-link-button" onClick={() => (setViewing(""), setEditing(looked.key))}>{t("fileDetails")}</button>
              </div>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setViewing("")}><I.Close size={18} /></button>
            </div>
            <img src={looked.picture} alt={looked.alt || looked.title || looked.name} />
          </div>
        </Over>
      )}
      {edited && (
        <FileDetails t={t} picture={edited.picture!} name={edited.title || edited.name} alt={edited.alt ?? ""} onClose={() => setEditing("")}
          onDone={(details) => {
            put(place, (now) => now.map((one) => (one.key === edited.key ? { ...one, title: details.name, alt: details.alt } : one)));
            setEditing("");
          }} />
      )}
      {asking[0] && (
        <FileDetails key={asking[0].id} t={t} picture={asking[0].picture} name={asking[0].name} alt="" named={false} more={asking.length > 1}
          onClose={() => setAsking([])}
          onDone={(details) => {
            if (details.alt) void act("files.edit", { file: asking[0]!.id, alt_txt: details.alt });
            setAsking((now) => now.slice(1));
          }} />
      )}
    </>
  );

  return {
    cards: (
      <>
        {cards}
        {forwards.length > 0 && <ForwardsInBox t={t} forwards={forwards.map((one) => ({ key: one.key, card: one.forward?.card }))} onRemove={remove} />}
        {windows}
      </>
    ),
    enabled: o.enabled,
    add,
    addClip,
    pick,
    has: staged.length > 0,
    busy,
    failed: staged.some((one) => one.state === "failed"),
    /** The files up, as the box's draft keeps them. */
    waiting,
    /** The files up, for the message to take, as completeUploadExternal names them. */
    files: () => goingFiles(waiting()),
    /** The canvases and lists put in, and taking one out. */
    given: staged.flatMap((one) => (one.given && one.id ? [{ kind: one.given, id: one.id, title: one.title || one.name, remove: () => remove(one.key) }] : [])),
    /** The pictures the box holds, to ask for their words once sent. */
    pictures: () => (boxes.get(place) ?? NONE).filter((one) => one.state === "done" && one.id && one.picture && !one.clip && !one.picked)
      .map((one) => ({ id: one.id!, name: one.title || one.name, picture: one.picture!, alt: one.alt ?? "" })),
    /** After a message took pictures that said nothing of what they show, asks
     * for their words in turn, where the reader (or the workspace) wants it. */
    remind: async (sent: { id: string; name: string; picture: string; alt: string }[]) => {
      const bare = sent.filter((one) => !one.alt);
      if (bare.length === 0) return;
      let wanted = nameRulesNow().altReminder === "always";
      if (!wanted) wanted = (await readMyPrefs(true)) && prefNow("alt_text_reminder") === "true";
      if (wanted) setAsking(bare);
    },
    clear: () => clearBox(place),
    /** The files as their message shows them. */
    shown: (me: string): ShownFile[] => (boxes.get(place) ?? NONE).filter((one) => one.id && !one.given && !one.forward).map((one) => shownOf(one, me)),
    /** Takes them out of the box as they go, and what puts them back. */
    take: (): { back: () => void } => {
      const gone = boxes.get(place) ?? NONE;
      for (const one of gone) if (one.id) taken.add(one.id);
      put(place, () => []);
      const back = () => {
        for (const one of gone) if (one.id) taken.delete(one.id);
        put(place, (now) => [...gone, ...now]);
      };
      return { back };
    },
  };
}

/** Why a file isn't up, as its card says it. */
function uploadWhy(t: Words, why: string): string {
  if (why === "file_too_large") return t("uploadTooLarge");
  if (why === "no_space") return t("uploadNoSpace");
  if (why === "left") return t("uploadLeft");
  return t("uploadFailed");
}

// A recorded sound in the box, heard before it goes.
function StagedSound({ t, clip }: { t: Words; clip: Omit<ClipFacts, "still"> & { url: string } }) {
  const audio = useRef<HTMLAudioElement>(null);
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  return (
    <span className="m-staged-sound">
      <audio
        ref={audio}
        src={clip.url}
        onPlay={() => setOn(true)}
        onPause={() => setOn(false)}
        onEnded={() => setAt(0)}
        onTimeUpdate={(event) => setAt(event.currentTarget.currentTime * 1000)}
      />
      <button type="button" className="m-clip-play" aria-label={t(on ? "pauseWord" : "playWord")} onClick={() => (on ? audio.current?.pause() : void audio.current?.play())}>
        {on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <Wave t={t} samples={clip.samples} at={at} duration={clip.duration} bars={16} />
      <span className="m-clip-clock">{clockOf(at || clip.duration)}</span>
    </span>
  );
}
