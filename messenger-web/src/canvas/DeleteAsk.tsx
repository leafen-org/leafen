// Asking before a canvas or a list is deleted: the question, a card of it — its
// mark, its name, who made it and when —, and the red button; once a canvas is
// gone the window's top corner says so. From its ⋮ and from its line among the
// files alike.
import { joinSentences } from "@leafen/shared-web/sentenceGap";

import { act, sayGone } from "../act";
import { AskCard } from "../AskCard";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import type { Words } from "../words";

export function GivenDeleteAsk(props: {
  t: Words;
  kind: "canvas" | "list";
  id: string;
  title: string;
  // Who made it, and when (seconds).
  owner: string;
  created: number;
  me: string;
  names: Record<string, string>;
  onClose: () => void;
}) {
  const { t } = props;
  const list = props.kind === "list";
  const language = document.documentElement.lang || navigator.language;
  const remove = () => {
    props.onClose();
    if (list) void act("slackLists.delete", { list_id: props.id });
    else void act("canvases.delete", { canvas_id: props.id }).then((went) => went && sayGone(t("canvasDeleted")));
  };
  return (
    <Confirm t={t} danger onClose={props.onClose} onYes={remove} title={t(list ? "deleteList" : "deleteCanvas")} yes={t(list ? "deleteList" : "deleteCanvasYes")}
      help={list ? joinSentences([t("deleteListConfirm"), t("deleteListHelp")]) : t("deleteCanvasConfirm")}>
      <AskCard t={t} language={language} name={props.title || t("untitled")} owner={props.owner} created={props.created} me={props.me} names={props.names}
        mark={<span className="m-file-mark" data-kind={props.kind}>{list ? <I.ListTable size={20} /> : <I.Canvas size={20} />}</span>} />
    </Confirm>
  );
}
