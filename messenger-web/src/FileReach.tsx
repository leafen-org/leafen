// Who a file already reaches, said in its share window before it goes on: its
// own person and those of the direct messages it is in, and the members of the
// channels it is in — of those the reader may read, as files.info answers
// them: one it is in unseen by them isn't counted.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { FileInfoAnswer } from "./filesWire.generated";
import type { Person } from "./Frame";
import type { Words } from "./words";

export function FileReach({ t, file, owner, me, people }: { t: Words; file: string; owner: string; me: string; people: Person[] }) {
  const [said, setSaid] = useState("");
  useEffect(() => {
    let here = true;
    // quiet: unread, it says nothing; sharing the file says why it can't be.
    void callMethod("files.info", { file }).then((answer) => {
      const found = (answer as Partial<FileInfoAnswer>).file;
      if (!here || !answer.ok || !found) return;
      const talks = found.ims ?? [];
      const each = new Set([owner, ...(talks.length > 0 ? [me] : []), ...people.filter((one) => one.conversation && talks.includes(one.conversation)).map((one) => one.id)].filter(Boolean));
      const places = (found.channels?.length ?? 0) + (found.groups?.length ?? 0);
      const some = t("fileReachPeople", { count: each.size });
      setSaid(places > 0 ? t("fileReach", { people: some, places: t("fileReachPlaces", { count: places }) }) : t("fileReachThem", { people: some }));
    });
    return () => void (here = false);
  }, [t, file, owner, me, people]);
  return <p className="m-file-reach">{said}</p>;
}
