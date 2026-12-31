import { useEffect, useState } from "react";
import { api } from "@/api";
import type { BringIn } from "@/bringInWire.generated";
import { readAndFollow } from "@/lib/followAcrossTabs";
import type { Session } from "@/types";
import { bringInGoesOn } from "./bringInModel";

const EVERY_MS = 3000;
// How many of those done are asked for what of them is off still: the newest, which is where someone looks for it.
const COUNTED_AT_MOST = 20;

/** The person's imports by a link, the newest first: read as the screen opens and as `again` changes, and followed while one goes on. */
export function useBringIns(session: Session) {
  const [imports, setImports] = useState<readonly BringIn[]>([]);
  const [again, setAgain] = useState(0);
  const going = imports.filter((one) => bringInGoesOn(one.state) || one.state === "asking");
  const follows = imports.some((one) => bringInGoesOn(one.state));
  useEffect(() => {
    const controller = new AbortController();
    const stop = readAndFollow(`bring-ins:${session.user.id}`, EVERY_MS, follows,
      // quiet: a server without imports by a link, or one that doesn't answer now, has none to list here.
      () => api.listBringIns(session, { signal: controller.signal }).then(({ bringIns }) => bringIns),
      (value) => { if (Array.isArray(value)) setImports(value as BringIn[]); });
    return () => {
      stop();
      controller.abort();
    };
  }, [again, follows, session]);
  // The list says of none how much of it is off, which each one read by itself does.
  const [off, setOff] = useState<Readonly<Record<string, number>>>({});
  const done = imports.filter((one) => one.state === "done" && !one.shut).slice(0, COUNTED_AT_MOST).map((one) => one.id).join(" ");
  useEffect(() => {
    if (!done) return undefined;
    const controller = new AbortController();
    for (const id of done.split(" ")) {
      // quiet: a row without its count still opens the window that has it.
      api.readBringIn(session, id, { signal: controller.signal }).then((one) => setOff((now) => ({ ...now, [id]: one.shut })), () => undefined);
    }
    return () => controller.abort();
  }, [again, done, session]);
  const counted = (one: BringIn) => one.state === "done" && !one.shut && off[one.id] ? { ...one, shut: off[one.id]! } : one;
  return { going, ended: imports.filter((one) => !going.includes(one)).map(counted), readAgain: () => setAgain((turn) => turn + 1) };
}

export type BringIns = ReturnType<typeof useBringIns>;
