// A description written as in the original: a tall box, the bar of its
// formatting over the box's foot, the characters counted under it, and
// Cancel and Save. A link is put in or changed in a small card under its
// words. Escape puts the pane away and leaves what was written for when it
// is opened on the same item again (Details.tsx keeps it).
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent } from "react";
import { language, t } from "../i18n";
import { Icon } from "../icons";
import { mac } from "../shell/keys";
import { linesIn, linkAddress, nodesOf, plainLines, trimmed, wordsOf, type DescriptionLine } from "./descriptionLines";

/** How long a description may be, as the original counts it. */
const DESCRIPTION_MOST = 20000;

const TOOLS = [
  { name: "bold", command: "bold", says: "details.bold" },
  { name: "italic", command: "italic", says: "details.italic" },
  { name: "underline", command: "underline", says: "details.underline" },
  { name: "list", command: "insertUnorderedList", says: "details.bullets" },
] as const;

/** The card under a link's words: `asking` while it is written, with the words too where they are asked; else it shows where the link goes. */
type LinkCard = { range: Range; asking: boolean; words: string | null; address: string; top: number; left: number };

export function DescriptionEditor({ start, onKeep, onHide, onCancel, onSave }: {
  start: DescriptionLine[];
  /** What is written so far. */
  onKeep: (lines: DescriptionLine[]) => void;
  onHide: () => void;
  onCancel: () => void;
  onSave: (lines: DescriptionLine[]) => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLDivElement>(null);
  const [length, setLength] = useState(0);
  const [on, setOn] = useState("");
  const [card, setCard] = useState<LinkCard | null>(null);
  const keep = useRef(onKeep);
  keep.current = onKeep;

  const read = useCallback(() => {
    const lines = trimmed(linesIn(box.current!));
    setLength(wordsOf(lines).length);
    keep.current(lines);
  }, []);
  // The box's content is the browser's to edit from here on: it is put there once.
  useLayoutEffect(() => {
    const field = box.current!;
    document.execCommand("defaultParagraphSeparator", false, "div");
    field.replaceChildren(...nodesOf(start));
    field.focus();
    window.getSelection()?.selectAllChildren(field);
    window.getSelection()?.collapseToEnd();
    read();
  }, []);

  /** Where a card goes: under the line the words are in, from where they begin. */
  const under = (range: Range) => {
    const home = frame.current!.getBoundingClientRect();
    let at = range.getBoundingClientRect();
    if (!at.height) at = (range.startContainer instanceof Element ? range.startContainer : range.startContainer.parentElement!).getBoundingClientRect();
    const line = Math.min(at.bottom || home.top + 33, at.top + 22);
    return { top: line - home.top, left: Math.max(0, at.left - home.left) };
  };
  const linkAt = (node: Node | null) => {
    const link = (node instanceof Element ? node : node?.parentElement)?.closest("a[href]") ?? null;
    return link && box.current!.contains(link) ? link : null;
  };

  // The bar shows what the caret is in, and a link the caret is in where it goes.
  useEffect(() => {
    const look = () => {
      const selection = window.getSelection();
      if (!selection?.anchorNode || !box.current?.contains(selection.anchorNode)) return;
      const link = linkAt(selection.anchorNode);
      setOn([...TOOLS.filter((tool) => document.queryCommandState(tool.command)).map((tool) => tool.name), ...(link ? ["link"] : [])].join(" "));
      if (!link || !selection.isCollapsed) return setCard(null);
      const range = document.createRange();
      range.selectNodeContents(link);
      setCard({ range, asking: false, words: link.textContent ?? "", address: link.getAttribute("href") ?? "", ...under(range) });
    };
    document.addEventListener("selectionchange", look);
    return () => document.removeEventListener("selectionchange", look);
  }, []);

  // The words a link is being given stay marked while its address is typed.
  useEffect(() => {
    if (!card?.asking || !("highlights" in CSS)) return;
    CSS.highlights.set("description-link", new Highlight(card.range));
    return () => void CSS.highlights.delete("description-link");
  }, [card?.asking, card?.range]);

  const choose = (range: Range) => {
    box.current!.focus();
    const selection = window.getSelection();
    selection?.removeAllRanges();
    selection?.addRange(range);
  };
  const askLink = () => {
    const selection = window.getSelection();
    if (!selection?.rangeCount || !box.current!.contains(selection.anchorNode)) box.current!.focus();
    const link = linkAt(selection?.anchorNode ?? null);
    if (!selection?.rangeCount) return;
    const range = selection.getRangeAt(0).cloneRange();
    // Words picked are what is linked; a link the caret is in is changed whole, its words too.
    const words = !range.collapsed ? null : (link?.textContent ?? "");
    if (link && range.collapsed) range.selectNodeContents(link);
    setCard({ range, asking: true, words, address: link?.getAttribute("href") ?? "", ...under(range) });
  };
  const putLink = () => {
    const address = card && linkAddress(card.address);
    if (!card || !address || card.words?.trim() === "") return;
    choose(card.range);
    if (card.words !== null && card.words !== card.range.toString()) {
      document.execCommand("insertText", false, card.words);
      const { anchorNode: said, anchorOffset: end } = window.getSelection()!;
      if (said) window.getSelection()!.setBaseAndExtent(said, Math.max(0, end - card.words.length), said, end);
    }
    document.execCommand("createLink", false, address);
    window.getSelection()?.collapseToEnd();
    setCard(null);
    read();
  };
  const dropLink = () => {
    if (!card) return;
    choose(card.range);
    document.execCommand("unlink");
    window.getSelection()?.collapseToEnd();
    setCard(null);
    read();
  };
  const put = (command: string) => {
    box.current!.focus();
    document.execCommand(command);
    read();
  };

  const paste = (event: ClipboardEvent) => {
    event.preventDefault();
    const page = event.clipboardData.getData("text/html");
    const lines = page ? trimmed(linesIn(new DOMParser().parseFromString(page, "text/html").body, true)) : plainLines(event.clipboardData.getData("text/plain"));
    const holder = document.createElement("div");
    holder.append(...nodesOf(lines, true));
    if (holder.innerHTML) document.execCommand("insertHTML", false, holder.innerHTML);
  };
  const keys = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Escape") {
      event.stopPropagation();
      onHide();
    } else if (event.code === "KeyK" && (mac ? event.metaKey : event.ctrlKey) && !event.shiftKey && !event.altKey) {
      event.preventDefault();
      event.stopPropagation();
      askLink();
    }
  };
  const cardKeys = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Enter") {
      event.preventDefault();
      putLink();
    } else if (event.key === "Escape") {
      event.stopPropagation();
      const { range } = card!;
      setCard(null);
      choose(range);
    }
  };
  const over = length > DESCRIPTION_MOST;
  return (
    <div className="description-editor">
      <div className="description-frame" ref={frame}>
        <div
          ref={box}
          className={`description-field${length === 0 && !on.includes("list") ? " unwritten" : ""}`}
          contentEditable
          suppressContentEditableWarning
          role="textbox"
          aria-multiline
          aria-label={t("details.description")}
          data-hint={t("details.descriptionHint")}
          onInput={read}
          onPaste={paste}
          onDrop={(event) => event.preventDefault()}
          onKeyDown={keys}
          onFocus={() => setCard((now) => (now?.asking ? null : now))}
        />
        <div className="description-bar" role="toolbar" aria-label={t("details.formatting")} onMouseDown={(event) => event.preventDefault()}>
          {TOOLS.map((tool) => (
            <button key={tool.name} aria-label={t(tool.says)} aria-pressed={on.split(" ").includes(tool.name)} onClick={() => put(tool.command)}>
              <Icon name={tool.name} size={18} />
            </button>
          ))}
          <button aria-label={t("details.putLink")} aria-pressed={on.split(" ").includes("link")} onClick={askLink}>
            <Icon name="link" size={18} />
          </button>
        </div>
        {card && !card.asking && (
          <div className="description-link" style={{ top: card.top, left: `min(${card.left}px, calc(100% - 238px))` }} onMouseDown={(event) => event.preventDefault()}>
            <a href={linkAddress(card.address) ?? undefined} target="_blank" rel="noopener noreferrer nofollow">{card.address}</a>
            <button className="icon-button small" aria-label={t("details.editLink")} onClick={askLink}><Icon name="edit" size={18} /></button>
            <button className="icon-button small" aria-label={t("details.dropLink")} onClick={dropLink}><Icon name="trash" size={18} /></button>
          </div>
        )}
        {card?.asking && (
          <div className="description-ask" style={{ top: card.top }} onKeyDown={cardKeys}>
            {card.words !== null && (
              <label>
                <Icon name="text" size={16} />
                <input autoFocus aria-label={t("details.linkWords")} placeholder={t("details.linkWords")} value={card.words}
                  onFocus={(event) => event.target.select()} onChange={(event) => setCard({ ...card, words: event.target.value })} />
              </label>
            )}
            <label>
              <Icon name="link" size={16} />
              <input autoFocus={card.words === null} aria-label={t("details.linkAddress")} placeholder={t("details.linkAddress")} value={card.address}
                onChange={(event) => setCard({ ...card, address: event.target.value })} />
            </label>
            <button className="text-button primary" disabled={!linkAddress(card.address) || card.words?.trim() === ""} onClick={putLink}>{t("details.applyLink")}</button>
          </div>
        )}
      </div>
      <p className={`description-count${over ? " over" : ""}`}>
        {t("details.descriptionCount", { count: length.toLocaleString(language()), most: DESCRIPTION_MOST.toLocaleString(language()) })}
      </p>
      <div className="description-actions">
        <button className="outline-button" onClick={onCancel}>{t("dialog.cancel")}</button>
        <button className="pill-button primary" disabled={over} onClick={() => onSave(trimmed(linesIn(box.current!)))}>{t("details.save")}</button>
      </div>
    </div>
  );
}
