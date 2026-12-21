// How long until a message's to-do is due, or since it was, said anew as time
// goes on: the message itself is drawn again only as it changes.
import { useEffect, useState } from "react";

import { fromNow, spanWords } from "./useTodos";
import type { Words } from "./words";

const AGAIN_MS = 30_000;

export function TodoDue({ t, language, due }: { t: Words; language: string; due: number }) {
  const [, again] = useState(0);
  useEffect(() => {
    const timer = window.setInterval(() => again((times) => times + 1), AGAIN_MS);
    return () => window.clearInterval(timer);
  }, []);
  const when = fromNow(language, due);
  return <>{due * 1000 < Date.now() ? t("todoOverdue", { when, span: spanWords(language, due) }) : t("todoDue", { when })}</>;
}
