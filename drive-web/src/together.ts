// Reads of many things at once, such as the names of the folders a list's
// items are in or who has access to each of those picked: what is asked for in
// the same moment goes as the API's batches, a hundred in each, and is
// answered one by one, so a list of any length is a few requests.
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer, asScreen, call } from "./api";

/** How many the API takes in a batch, under how many each goes on its own, and how many requests are under way at once. */
const BATCH_MOST = 100;
const FEW = 4;
const AT_ONCE = 4;

type Asked = { path: string; resolve: (value: never) => void; reject: (reason: unknown) => void };
let waiting: Asked[] = [];

/** One of many reads: its answer, or its own refusal. */
export function together<T>(path: string): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    if (!waiting.length) queueMicrotask(() => void send());
    waiting.push({ path, resolve, reject });
  });
}

async function send(): Promise<void> {
  const all = waiting;
  waiting = [];
  if (all.length < FEW) return all.forEach(alone);
  const batches = Array.from({ length: Math.ceil(all.length / BATCH_MOST) }, (_, at) => all.slice(at * BATCH_MOST, (at + 1) * BATCH_MOST));
  await atMost(batches, async (batch) => {
    const answers = await ask(batch.map(({ path }) => path)).catch(() => null);
    // A batch that didn't come, as without the server, asks for each by itself.
    if (answers?.length !== batch.length) return atMost(batch, alone);
    await Promise.all(batch.map(({ resolve, reject }, at) => answer<never>(answers[at]).then(resolve, reject)));
  });
}

const alone = ({ path, resolve, reject }: Asked): Promise<void> => call<never>(path).then(resolve, reject);

async function atMost<T>(items: T[], work: (item: T) => Promise<void>): Promise<void> {
  const left = [...items];
  const next = async () => {
    for (let item = left.shift(); item !== undefined; item = left.shift()) await work(item);
  };
  await Promise.all(Array.from({ length: AT_ONCE }, next));
}

/** The answers to some reads, in their order, asked for in one request. */
async function ask(paths: string[]): Promise<Response[] | null> {
  const mark = `together-${randomUUID()}`;
  const body = paths.map((path) => `--${mark}\r\nContent-Type: application/http\r\n\r\nGET ${asScreen(path)} HTTP/1.1\r\n\r\n\r\n`).join("") + `--${mark}--\r\n`;
  const response = await fetchSignedIn("/drive/batch/v3", { method: "POST", headers: { "Content-Type": `multipart/mixed; boundary=${mark}` }, body });
  const between = /boundary="?([^";]+)/.exec(response.headers.get("Content-Type") ?? "")?.[1];
  if (!response.ok || !between) return null;
  return (await response.text()).split(`--${between}`).slice(1, -1).map((part) => {
    // The part's own headers, then the answer it holds: its first line, its headers and its body.
    const [, head = "", ...rest] = part.split("\r\n\r\n");
    const status = Number(/^HTTP\/\S+ (\d+)/.exec(head)?.[1] ?? 0);
    return new Response(status === 204 ? null : rest.join("\r\n\r\n"), { status: status || 502, headers: { "Content-Type": "application/json" } });
  });
}
