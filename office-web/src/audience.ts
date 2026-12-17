// A presentation's audience questions, as the original's Q&A, from the
// drive (internal/drive/v3/audience.go): a session its presenter opens, the
// questions its audience asks and votes on at its short address, and the
// sessions that were. A page with no sign-in is told apart by a key it makes
// once and keeps.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";

export type Question = { id: string; text: string; askedBy: string; createdTime: string; likes: number; dislikes: number; myVote: number; mine: boolean; presented: boolean };
export type Session = {
  id: string; code: string; link: string; audience: "anyone" | "organization"; accepting: boolean; ended: boolean; startedTime: string; endedTime: string;
  title: string; presenter: string; mine: boolean; questions: Question[];
};
export type Refused = { refused: true; status: number; reason?: string };

const keyKept = "leafen:office:audience-key";
/** This page's key where it has no sign-in: made once, kept. */
function key(): string {
  let kept = window.localStorage.getItem(keyKept);
  if (!kept) {
    kept = crypto.randomUUID().replace(/-/gu, "");
    window.localStorage.setItem(keyKept, kept);
  }
  return kept;
}

async function call<T>(path: string, init: RequestInit = {}): Promise<T | Refused> {
  const headers = new Headers(init.headers);
  headers.set("X-Leafen-Audience-Key", key());
  if (init.body) headers.set("Content-Type", "application/json");
  const answer = await fetchSignedIn(path, { ...init, headers }).catch(() => null);
  if (!answer) return { refused: true, status: 0 };
  if (!answer.ok) {
    const said = (await answer.json().catch(() => null)) as { error?: { errors?: { reason?: string }[] } } | null;
    return { refused: true, status: answer.status, reason: said?.error?.errors?.[0]?.reason };
  }
  return (await answer.json()) as T;
}

export const refused = (answer: unknown): answer is Refused => Boolean((answer as Refused | null)?.refused);

const files = (fileId: string) => `/drive/v3/files/${encodeURIComponent(fileId)}/audienceSessions`;
const codes = (code: string) => `/drive/v3/audience/${encodeURIComponent(code)}`;

export const startSession = (fileId: string, audience: Session["audience"]) => call<Session>(files(fileId), { method: "POST", body: JSON.stringify({ audience }) });
export const sessionsOf = (fileId: string) => call<{ sessions: Session[] }>(files(fileId));
export const changeSession = (fileId: string, id: string, change: { accepting?: boolean; presented?: string; ended?: boolean }) =>
  call<Session>(`${files(fileId)}/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(change) });
export const sessionAt = (code: string) => call<Session>(codes(code));
export const ask = (code: string, text: string, anonymous: boolean) =>
  call<Session>(`${codes(code)}/questions`, { method: "POST", body: JSON.stringify({ text, anonymous }) });
export const vote = (code: string, question: string, value: -1 | 0 | 1) =>
  call<Session>(`${codes(code)}/questions/${encodeURIComponent(question)}/vote`, { method: "POST", body: JSON.stringify({ value }) });

/** What a presentation's editor and its presenter view tell each other, by its file. */
export const presenting = (fileId: string) => new BroadcastChannel(`leafen-presenting-${fileId}`);
/** What goes on the channel: the session on now, and the slide shown with its notes. */
export type Told = { session: Session | null } | { slide: number; total: number; notes: string } | { ask: "slide" };

/** The presentation an editor's address names, where it is one's. */
export function presentationHere(): string | null {
  const match = /^\/office\/presentation\/d\/([^/]+)\//u.exec(window.location.pathname);
  return match && decodeURIComponent(match[1]);
}
