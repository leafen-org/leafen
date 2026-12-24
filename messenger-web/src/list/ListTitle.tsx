// A list's name and what it is for, at its top.
import { useEffect, useRef, useState } from "react";

import type { Words } from "../words";

/** The list's title and what it is for, written in their places. */
export function ListTitle(props: { t: Words; title: string; description: string; writes: boolean; onNext: () => void; onTitle: (title: string) => void; onDescription: (text: string) => void }) {
  const { t, writes } = props;
  const [title, setTitle] = useState(props.title);
  const [description, setDescription] = useState(props.description);
  // Someone else's change comes in unless it is being written here.
  const writing = useRef("");
  useEffect(() => void (writing.current !== "title" && setTitle(props.title)), [props.title]);
  useEffect(() => void (writing.current !== "description" && setDescription(props.description)), [props.description]);
  // Enter ends it; its name's goes on to the first item.
  const onEnter = (event: React.KeyboardEvent<HTMLElement>, next?: () => void) => {
    if (event.nativeEvent.isComposing || event.key !== "Enter") return;
    event.preventDefault();
    event.currentTarget.blur();
    next?.();
  };
  return (
    <div className="m-list-title">
      <input
        value={title}
        readOnly={!writes}
        maxLength={255}
        aria-label={t("listName")}
        placeholder={t("untitledList")}
        onFocus={() => (writing.current = "title")}
        onChange={(event) => setTitle(event.target.value)}
        onKeyDown={(event) => onEnter(event, props.onNext)}
        onBlur={() => {
          writing.current = "";
          if (title.trim() && title.trim() !== props.title) props.onTitle(title.trim());
          else setTitle(props.title);
        }}
      />
      {(writes || description) && (
        <input
          className="m-list-about"
          value={description}
          readOnly={!writes}
          aria-label={t("listAbout")}
          placeholder={t("listAbout")}
          onFocus={() => (writing.current = "description")}
          onChange={(event) => setDescription(event.target.value)}
          onKeyDown={onEnter}
          onBlur={() => {
            writing.current = "";
            if (description.trim() !== props.description) props.onDescription(description);
          }}
        />
      )}
    </div>
  );
}
