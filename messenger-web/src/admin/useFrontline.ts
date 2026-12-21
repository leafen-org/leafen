// Whether the organization manages frontline access, and whether the reader,
// one of its administrators, may turn it on, mark its frontline members and
// pause their access. A read that failed says why, with trying again, rather
// than reading as frontline access turned off.
import { useCallback, useEffect, useState } from "react";

import { callMethod } from "./adminCalls";

export type Frontline = { on: boolean; may: boolean };

/** Why frontline access couldn't be read ("" when it was), and reading it again. */
export type FrontlineRead = { why: string; again: () => void };

export function useFrontline(): [Frontline, (next: Frontline) => void, FrontlineRead] {
  const [frontline, setFrontline] = useState<Frontline>({ on: false, may: false });
  const [why, setWhy] = useState("");
  const again = useCallback(() => {
    setWhy("");
    void callMethod("admin.frontline.get").then((answer) => {
      if (!answer.ok) return setWhy(answer.error || "network");
      setFrontline({ on: Boolean(answer.enabled), may: Boolean(answer.can_set) });
    });
  }, []);
  useEffect(again, [again]);
  return [frontline, setFrontline, { why, again }];
}
