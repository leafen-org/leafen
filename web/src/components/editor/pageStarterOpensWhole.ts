import type { EditorPageStarterActions } from "./editorRuntimeTypes";

/**
 * An empty page's starting points whose database, once started, opens the
 * page whole (`open`): a page shown in a peek that becomes a database leaves
 * the peek for its own page, as Notion's does (seen 2026-12-07 in Chrome, in
 * two tabs: a new page's "추가 대상" center peek and a page's side peek, its
 * starter's "데이터베이스" › an existing data source, a new database or a
 * template, each closed the peek and showed the database as the page, a
 * linked one with its "새 보기" window open). The press answers as it does on
 * the page itself: the page is listed as the database at once, and it opens
 * on the same frame.
 */
export function pageStarterOpensWhole(actions: EditorPageStarterActions, open: () => void): EditorPageStarterActions {
  const then = async (started: Promise<boolean>) => {
    const done = await started;
    if (done) open();
    return done;
  };
  return {
    ...actions,
    onStartTemplate: (selection, signal, name) => then(actions.onStartTemplate(selection, signal, name)),
    onStartDatabase: (view, signal, words) => then(actions.onStartDatabase(view, signal, words)),
    onStartLinkedDatabase: (source, signal) => then(actions.onStartLinkedDatabase(source, signal)),
  };
}
