// Files put in a canvas — dropped, pasted or chosen —, and its cover: each put
// on the server first and in the canvas once it is there.
import type { Editor } from "@tiptap/core";
import { useRef, useState } from "react";

import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import { upload } from "../useAttachments";
import { putBlock } from "./insert";

/** Puts a file on the server: its ID, or null — why is said. */
async function put(file: File): Promise<string | null> {
  const went = await upload(file, file.name);
  if (!("id" in went)) return broadcast({ type: "refused", why: went.why }), null;
  const answer = await callMethod("files.completeUploadExternal", { files: JSON.stringify([{ id: went.id, title: file.name }]) });
  if (!answer.ok) return broadcast({ type: "refused", why: answer.error }), null;
  return went.id;
}

export function useCanvasFiles(editorOf: () => Editor) {
  const [uploading, setUploading] = useState(0);
  // The field files are chosen with, kept on the page as it is asked.
  const picker = useRef<HTMLInputElement>(null);
  const choose = (accept: string, then: (files: File[]) => void) => {
    const input = picker.current;
    if (!input) return;
    input.accept = accept;
    input.onchange = () => {
      then([...(input.files ?? [])]);
      input.value = "";
    };
    input.click();
  };
  const putFiles = async (files: File[]) => {
    for (const file of files) {
      setUploading((n) => n + 1);
      const id = await put(file);
      setUploading((n) => n - 1);
      if (id) putBlock(editorOf(), { type: file.type.startsWith("image/") ? "image" : "file", attrs: { file: id } });
    }
  };
  const setCover = (file: string | null) => {
    const editor = editorOf();
    const title = editor.state.doc.firstChild;
    if (title) editor.view.dispatch(editor.state.tr.setNodeMarkup(0, undefined, { ...title.attrs, cover: file }));
  };
  const chooseCover = () => choose("image/*", (files) => void (files[0] && put(files[0]).then((id) => id && setCover(id))));
  return { uploading, picker, choose, putFiles, setCover, chooseCover };
}
