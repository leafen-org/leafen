// Files put in a canvas — dropped, pasted or chosen —, and its cover: each put
// on the server first and in the canvas once it is there.
import type { Editor } from "@tiptap/core";
import type { Fragment } from "@tiptap/pm/model";
import { useRef, useState } from "react";

import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import { upload, type ClipFacts } from "../useAttachments";
import { fillPlace } from "./insert";

/** Puts a file on the server that keeps the canvas (holder): its ID there, or
 * null — why is said. A clip goes with what it says of itself, and its still
 * beside it. */
async function put(holder: string, file: File, clip?: ClipFacts): Promise<string | null> {
  const [went, still] = await Promise.all([upload(file, file.name), clip?.still ? upload(clip.still, "still.jpg") : null]);
  if (!("id" in went)) return broadcast({ type: "refused", why: went.why }), null;
  const media = clip && { subtype: `slack_${clip.kind}`, duration_ms: clip.duration, audio_wave_samples: clip.samples };
  const answer = await callMethod("files.completeUploadExternal", {
    file: holder,
    files: JSON.stringify([{ id: went.id, title: file.name, ...(media && { media }), ...(still && "id" in still && { thumb: still.id }) }]),
  });
  if (!answer.ok) return broadcast({ type: "refused", why: answer.error }), null;
  return answer.files?.[0]?.id ?? null;
}

const namedIn = (content: Fragment) => {
  const named = new Set<string>();
  content.descendants((node) => void (node.attrs.file && named.add(String(node.attrs.file))));
  return named;
};

/** Pasted from a canvas of another server, or into one, the files in it are
 * made ones of the server's that keeps this canvas, and named by their IDs
 * there: whoever opens it asks that one. */
async function bring(holder: string, pasted: Fragment, editorOf: () => Editor) {
  const named = [...namedIn(pasted)];
  if (named.length === 0) return;
  const answer = await callMethod("files.bring", { files: named.slice(0, 100).join(","), file: holder });
  if (!answer.ok) return broadcast({ type: "refused", why: answer.error });
  const { state, view } = editorOf(), change = state.tr.setMeta("addToHistory", false);
  state.doc.descendants((node, at) => {
    const now = answer.files[String(node.attrs.file)];
    if (now) change.setNodeAttribute(at, "file", now);
  });
  if (change.docChanged) view.dispatch(change);
}

export function useCanvasFiles(holder: string, editorOf: () => Editor) {
  const [uploading, setUploading] = useState(0);
  // The field files are chosen with, kept on the page as it is asked.
  const picker = useRef<HTMLInputElement>(null);
  const choose = (accept: string, then: (files: File[]) => void, one = false) => {
    const input = picker.current;
    if (!input) return;
    input.accept = accept;
    input.multiple = !one;
    input.onchange = () => {
      then([...(input.files ?? [])]);
      input.value = "";
    };
    input.click();
  };
  // into: the placeholder they were chosen for, "" for the caret's line.
  const putFiles = async (files: File[], into = "") => {
    for (const file of files) {
      setUploading((n) => n + 1);
      const id = await put(holder, file);
      setUploading((n) => n - 1);
      if (id) fillPlace(editorOf(), into, { type: file.type.startsWith("image/") ? "image" : "file", attrs: { file: id } });
    }
  };
  const putClip = async (file: File, clip: ClipFacts, into = "") => {
    setUploading((n) => n + 1);
    const id = await put(holder, file, clip);
    setUploading((n) => n - 1);
    if (id) fillPlace(editorOf(), into, { type: "file", attrs: { file: id } });
  };
  const setCover = (file: string | null) => {
    const editor = editorOf();
    const title = editor.state.doc.firstChild;
    if (title) editor.view.dispatch(editor.state.tr.setNodeMarkup(0, undefined, { ...title.attrs, cover: file }));
  };
  const chooseCover = () => choose("image/*", (files) => void (files[0] && put(holder, files[0]).then((id) => id && setCover(id))), true);
  return { uploading, picker, choose, putFiles, putClip, setCover, chooseCover, bringPasted: (pasted: Fragment) => void bring(holder, pasted, editorOf) };
}
