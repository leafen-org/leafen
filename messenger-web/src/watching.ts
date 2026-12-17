// The canvases and lists open on this screen, told to the server so their
// changes come on the live line (file_sub): together, as whatever shows one
// opens and closes it, and again as the line comes back.
import { listen, sendLive } from "./liveBus";

const open = new Map<string, number>();
const tell = () => sendLive({ type: "file_sub", ids: [...open.keys()] });

/** Follows a file until the answer is called. */
export function watch(file: string): () => void {
  open.set(file, (open.get(file) ?? 0) + 1);
  tell();
  return () => {
    const left = (open.get(file) ?? 1) - 1;
    if (left > 0) open.set(file, left);
    else open.delete(file);
    tell();
  };
}

listen((event) => {
  if (event.type === "hello" && open.size > 0) tell();
});
