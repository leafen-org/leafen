// Whether the reader is an administrator of the organization itself, not of
// one workspace of it alone: who reads the whole organization's analytics.
// Asked once, as something of theirs is first drawn.
import { useEffect, useState } from "react";

import { callMethod } from "./api";

let known: boolean | null = null;

/** null until it is known; asked of one who looks after a workspace alone (asks). */
export function useOrgAdmin(asks: boolean): boolean | null {
  const [is, setIs] = useState(known);
  useEffect(() => {
    if (!asks || known !== null) return;
    void callMethod("admin.frontline.get").then((answer) => {
      // quiet: the organization's pages aren't offered meanwhile, and the server says no to who may not.
      if (answer.ok) known = Boolean(answer.can_set);
      setIs(known ?? false);
    });
  }, [asks]);
  return asks ? is : false;
}
