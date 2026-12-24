// A channel's managers one after another, as its details name them: each a way to their profile.
import { Fragment } from "react";

export function ManagerNames({ language, managers, nameOf, onOpen }: { language: string; managers: string[]; nameOf: (id: string) => string; onOpen: (id: string) => void }) {
  let at = 0;
  return new Intl.ListFormat(language, { type: "conjunction" }).formatToParts(managers.map(nameOf)).map((part, index) => {
    if (part.type !== "element") return <Fragment key={index}>{part.value}</Fragment>;
    const id = managers[at++]!;
    return <button key={index} type="button" className="m-link-button m-plain-weight" onClick={() => onOpen(id)}><bdi>{part.value}</bdi></button>;
  });
}
