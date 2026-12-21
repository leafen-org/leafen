// What a bot's message has besides its words: buttons ("actions") — one
// pressed tells the workflow that sent it, or opens an address — and a small
// line under it ("context"), such as who pressed which.
import { useState } from "react";

import { MrkdwnText } from "./MessageText";
import { linkTarget } from "./mrkdwn";
import { linkTyped } from "./typedLinks";

type Element = { type?: string; text?: { text?: string } | string; value?: string; url?: string; style?: string; verbatim?: boolean };
type Block = { type?: string; elements?: Element[] };

const words = (element: Element) => (typeof element.text === "string" ? element.text : (element.text?.text ?? ""));
// A line's words in Slack's format, its addresses written as words links unless kept verbatim.
const said = (element: Element) => (element.type === "mrkdwn" && !element.verbatim ? linkTyped(words(element)) : words(element));
const LOOKS: Record<string, string> = { primary: " m-block-primary", danger: " m-block-danger" };

export function MessageButtons(props: { blocks: unknown; names: Record<string, string>; me: string; onPress?: (value: string) => Promise<void> }) {
  const [going, setGoing] = useState(false);
  const blocks = Array.isArray(props.blocks) ? (props.blocks as Block[]) : [];
  const press = async (value: string) => {
    setGoing(true);
    await props.onPress?.(value);
    setGoing(false);
  };
  const button = (element: Element, at: number) => {
    const look = `m-block-button${LOOKS[element.style ?? ""] ?? ""}`;
    const target = element.url ? linkTarget(element.url) : undefined;
    if (target) return <a key={at} className={look} href={target} target="_blank" rel="noreferrer noopener">{words(element)}</a>;
    return <button key={at} type="button" className={look} disabled={going || !element.value || !props.onPress} onClick={() => void press(element.value!)}>{words(element)}</button>;
  };
  return blocks.map((block, at) => {
    if (block?.type === "actions") return <div key={at} className="m-block-actions">{(block.elements ?? []).filter((one) => one.type === "button").map(button)}</div>;
    if (block?.type !== "context") return null;
    return <div key={at} className="m-block-context">{(block.elements ?? []).map((element, index) => <MrkdwnText key={index} text={said(element)} names={props.names} me={props.me} />)}</div>;
  });
}
