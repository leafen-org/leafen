// Why a run stopped, to its reader: the server's own words of it, else what
// its error says. What an app's step names a file may be a canvas, and is not
// one the reader could attach again.
import { whyWords } from "../FailedLine";
import type { Words } from "../words";
import type { Run } from "./model";

export const whyStopped = (t: Words, run: Run): string =>
  run.said || (run.error === "file_not_found" ? t("wfFileGone") : whyWords(t, run.error ?? ""));
