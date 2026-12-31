import { escapeHtml } from "@/components/editor/richtextHtmlEscaping";
import { mentionServerAttribute } from "@/components/editor/richtextMentionServer";
import { clipboardServer } from "@/lib/clipboardServer";
import { newId } from "@/lib/ids";

/**
 * What copying chosen cards or table rows gives. Other apps take the
 * pages: the first's title as a heading, "# 제목", each other's as a link to
 * its page, a paragraph apart. A page in Leafen takes them as it takes a
 * copy of its own: a copy of each row's page as a sub-page where it is
 * pasted, "일 1 (1)", as a copied sub-page's block pastes (copyPageBlock);
 * the heading carries the copy's mark, which the paste matches its blocks
 * by. Cut (⌘X), each names its page as cut, and as an item: pasted, it
 * leaves its database as a sub-page there by the same ID (cutPagePaste.ts).
 * A field of words, which holds no page, takes each as a mention of its page
 * (copiedMentions.ts): its name in words was read by one who may not see it.
 */
export function rowPagesClipboard(pages: readonly { id: string; title: string; href: string }[], cut = false) {
  const copyId = newId();
  const text = pages.map(({ title }, index) => index ? title : `# ${title}`).join("\n\n");
  const html = pages.map(({ id, title, href }, index) => {
    const named = `data-mention="page" data-page-id="${escapeHtml(id)}"${mentionServerAttribute()}>${escapeHtml(title)}`;
    return index ? `<p><a href="${escapeHtml(href)}" ${named}</a></p>` : `<h1 data-leafen-copy-id="${escapeHtml(copyId)}"><span ${named}</span></h1>`;
  }).join("\n");
  const blocks = pages.map(({ id, title }) => ({
    type: "child_page", content: { rich: title ? [{ text: title }] : [], childPageId: id, ...(cut ? { cutPage: id, cutItem: true } : { copiedPage: id }) }, plainText: title,
  }));
  return { text, html, blocks: JSON.stringify({ version: 2, copyId, text, blocks, server: clipboardServer() }) };
}
