// The box's formatting row, as Slack's: bold, italic, underline, strike,
// the paragraph menu (headings), link, lists, quote, code, code block,
// divider. A tool keeps the box's selection: pressing it doesn't take the
// focus.
import { useState, type ReactNode } from "react";

import type { LineKind } from "./editing";
import * as I from "./icons";
import { Catch } from "./Under";
import type { Words } from "./words";

type Tool = [string, ReactNode, () => void];

export function FormatTools(props: {
  t: Words;
  hidden: boolean;
  // Without the paragraph menu and the divider (a to-do's box).
  plain?: boolean;
  kind: () => LineKind;
  format: (command: string) => void;
  setKind: (kind: LineKind) => void;
  inlineCode: () => void;
  divider: () => void;
  link: () => void;
}) {
  const { t, format, setKind } = props;
  const [menu, setMenu] = useState(false);
  const tools: Tool[] = [
    [t("bold"), <I.Bold size={18} />, () => format("bold")],
    [t("italic"), <I.Italic size={18} />, () => format("italic")],
    [t("underline"), <I.Underline size={18} />, () => format("underline")],
    [t("strike"), <I.Strike size={18} />, () => format("strikeThrough")],
  ];
  const tools2: Tool[] = [
    [t("link"), <I.LinkIcon size={18} />, props.link],
    [t("orderedList"), <I.OrderedList size={18} />, () => setKind("ordered")],
    [t("bulletedList"), <I.BulletList size={18} />, () => setKind("bullet")],
  ];
  const tools3: Tool[] = [
    [t("quote"), <I.Quote size={18} />, () => setKind("quote")],
    [t("code"), <I.Code size={18} />, props.inlineCode],
    [t("codeBlock"), <I.CodeBlock size={18} />, () => setKind("pre")],
    ...(props.plain ? [] : ([[t("divider"), <I.Divider size={18} />, props.divider]] as Tool[])),
  ];
  const group = (items: Tool[]) =>
    items.map(([label, icon, run]) => (
      <button key={label} type="button" className="m-icon-button" aria-label={label} title={label} onMouseDown={(event) => event.preventDefault()} onClick={run}>
        {icon}
      </button>
    ));
  const headings: [LineKind, string, ReactNode][] = [
    ["p", t("paragraph"), <I.Paragraph size={16} />],
    ["h1", t("heading1"), <b>H1</b>],
    ["h2", t("heading2"), <b>H2</b>],
    ["h3", t("heading3"), <b>H3</b>],
  ];
  const now = menu ? props.kind() : "p";
  return (
    <div className={`m-composer-tools${props.hidden ? " m-tools-hidden" : ""}`}>
      {group(tools)}
      {!props.plain && <span className="m-pick">
        <button
          type="button"
          className="m-icon-button m-para-button"
          aria-label={t("paragraph")}
          aria-expanded={menu}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => setMenu(!menu)}
        >
          <I.Paragraph size={18} />
          <I.Caret size={12} />
        </button>
        {menu && <Catch onClose={() => setMenu(false)} />}
        {menu && (
          <div className="m-menu m-para-menu" role="menu">
            {headings.map(([kind, label, mark]) => (
              <button
                key={kind}
                type="button"
                role="menuitemradio"
                aria-checked={now === kind}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => {
                  setMenu(false);
                  if (kind === "p" || now !== kind) setKind(kind);
                }}
              >
                <span className="m-pick-check">{now === kind && <I.Check size={14} />}</span>
                <span className="m-para-mark">{mark}</span>
                <span>{label}</span>
              </button>
            ))}
          </div>
        )}
      </span>}
      <span className="m-composer-sep" />
      {group(tools2)}
      <span className="m-composer-sep" />
      {group(tools3)}
    </div>
  );
}
