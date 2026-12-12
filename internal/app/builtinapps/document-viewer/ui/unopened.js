// A file a document app couldn't open, said whole: that it couldn't, and —
// where the file was read but its engine couldn't make it out — why (it is
// damaged, or not the kind its name says) and what to do: download it and
// open it with another app. The window's head keeps Leafen's "다운로드하기"
// beside the app. A file that couldn't be read at all says only the first
// (2026-12-09: a damaged docx, pptx, PDF, HWP or HWPX said "이 문서를 열지
// 못했습니다." alone, while the spreadsheet's view said why).
//
// The words are the shared module's (appScreens, unopened), which Leafen
// hands its own document apps as context.words.shared.unopened.

/**
 * Shows on `state` that the file couldn't be opened: `failed` the app's own
 * line, `kind` the format's key among the shared words' kinds (pdf, docx,
 * pptx, hangul) when the file read but couldn't be made out, else none.
 */
export function showUnopened(state, failed, words, kind) {
  const why = kind && words?.damaged?.[kind];
  state.replaceChildren(failed);
  if (!why) return;
  const more = document.createElement("span");
  more.className = "unopened-why";
  more.textContent = [why, words.next].filter(Boolean).join(" ");
  more.style.cssText = "display: block; margin-top: 6px; font-size: 13px;";
  state.append(more);
}
