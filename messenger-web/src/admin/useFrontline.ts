// Whether the organization manages frontline access, and whether the reader,
// one of its administrators, may turn it on, mark its frontline members and
// pause their access.
import { useEffect, useState } from "react";

import { callMethod } from "../api";

export type Frontline = { on: boolean; may: boolean };

export function useFrontline(): [Frontline, (next: Frontline) => void] {
  const [frontline, setFrontline] = useState<Frontline>({ on: false, may: false });
  useEffect(() => {
    void callMethod("admin.frontline.get").then((answer) => answer.ok && setFrontline({ on: Boolean(answer.enabled), may: Boolean(answer.can_set) }));
  }, []);
  return [frontline, setFrontline];
}
