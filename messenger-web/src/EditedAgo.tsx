// When a canvas or a list was last edited, in the head over it: a press shows
// its versions, and pointing at it says who edited it.
import { useEffect, useState } from "react";

import { editedAgo, editedBy } from "./editedBy";
import type { Words } from "./words";

export function EditedAgo(props: { t: Words; at: number; by?: string; onVersions?: () => void }) {
  const { t, at, by } = props;
  const [, turn] = useState(0);
  useEffect(() => {
    const timer = window.setInterval(() => turn((now) => now + 1), 60_000);
    return () => window.clearInterval(timer);
  }, []);
  const words = editedAgo(t, at), who = by ? editedBy(t, by, at) : undefined;
  if (!props.onVersions) return <span className="m-given-edited" title={who}>{words}</span>;
  return <button type="button" className="m-given-edited" title={[t("seeVersions"), who].filter(Boolean).join("\n")} onClick={props.onVersions}>{words}</button>;
}
