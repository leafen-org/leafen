import { setBlockRichText } from "@/collaboration";
import type { GraphBlock } from "@/contentGraph";
import { readBookmarkMetadata } from "./bookmarkMetadata";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { linkMentionSpan, type LinkPreview } from "./linkMention";

const text = (value: unknown) => typeof value === "string" ? value : "";

/**
 * A bookmark's "멘션으로 전환":
 * the block becomes a line holding a mention of its link — the same block,
 * its caption gone — named by the page's title, its icon before it and the
 * site's name in grey where the page gives one, keeping what the card shows
 * of the page for the mention's card (linkMention.ts). A card that shows no
 * name of its page (one whose address the block API wrote), or one read
 * before the site's name was kept, has its page read first (an API-made
 * card of www.wikipedia.org mentioned as "Wikipedia, the free encyclopedia"
 * with its icon, one of github.com as "GitHub" before its title); one that
 * can't be read is named by what it shows, or by its link. It is one step of
 * the page's history (`run`) with what was held as it began: ⌘Z gives the
 * card back as it was chosen, with no caret, and the next letter goes
 * nowhere. The line it becomes stays chosen the same way, as any turn from
 * the menu leaves it: one Escape lets go of it and the arrows go on to the
 * blocks beside it.
 */
export function turnBookmarkIntoMention(adapter: NativeEditorGraphAdapter, block: GraphBlock, url: string,
  run: (change: () => void) => void = (change) => change()) {
  const collaboration = adapter.collaborationDocument;
  if (adapter.readOnly || !collaboration) return;
  const mention = (preview: LinkPreview) => {
    run(() => {
      adapter.changeType([block.id], "paragraph", { ownTurn: true });
      setBlockRichText(collaboration, block.id, [linkMentionSpan(url, preview)]);
    });
  };
  const shown: LinkPreview = {
    title: text(block.content.title), description: text(block.content.description),
    iconUrl: text(block.content.iconUrl), imageUrl: text(block.content.imageUrl), provider: text(block.content.provider),
  };
  if (shown.title?.trim() && typeof block.content.provider === "string") return mention(shown);
  void readBookmarkMetadata(adapter, url).then((found) => {
    const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (!live || live.type !== "bookmark" || live.content.url !== block.content.url
      || adapter.readOnly || !adapter.isCurrent() || adapter.signal.aborted) return;
    mention(found?.title ? found : shown);
  });
}
