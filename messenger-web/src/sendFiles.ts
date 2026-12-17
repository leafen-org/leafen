// Sending a message with files, as Slack's files.completeUploadExternal:
// the files put in the box, its words (and rich text) with them, in a
// conversation or a thread there. Answers what went wrong, null when it went.
import { callMethod } from "./api";

/** A file as its upload is completed: a clip says what it is too. */
export type SentFile = {
  id: string;
  title: string;
  // What a picture shows, in words.
  alt_txt?: string;
  media?: { subtype: string; duration_ms: number; audio_wave_samples: number[] };
  thumb?: string;
};

export async function sendFiles(channel: string, thread: string | undefined, text: string, blocks: string | undefined, files: SentFile[]): Promise<string | null> {
  const answer = await callMethod("files.completeUploadExternal", {
    files: JSON.stringify(files),
    channel_id: channel,
    initial_comment: text,
    ...(blocks ? { blocks } : {}),
    ...(thread ? { thread_ts: thread } : {}),
  });
  return answer.ok ? null : answer.error;
}
