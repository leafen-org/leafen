// Leafen's change to rhwp-studio's source for how soon a letter typed is seen
// in a long document. The studio asks the engine, before it draws an edit,
// which letters of the whole document are in fonts it has no widths of, to
// measure them on a canvas: at every key, the document gone through each time
// (170 ms of 190 in 150 pages). What was measured holds as the document is
// edited, so a letter typed asks only where it may be one not measured yet,
// and the document is gone through once the typing rests, and by any other
// edit as before. build-rhwp.mjs runs it.
import { join } from 'node:path'

/** `patch` replaces one piece of a source file, and stops when it isn't there. */
export function measureAtRest(studio, patch) {
  // What was typed, as it is told to be drawn.
  const typing = join(studio, 'src/engine/input-handler.ts')
  const drawn = "          this.refreshAfterOperation(desc.meta?.refresh, 'auto', desc.command.type, beforePos, newPos, {\n"
  patch(typing, drawn, `          if (['insertText', 'deleteText'].includes(desc.command.type)) this.wasm.typedLetters = (desc.command as { text?: string }).text ?? '';\n${drawn}`)
  const raw = "    if (boundaryHandled) {\n      this.afterEdit(false);\n      return;\n    }\n    if (this.shouldUsePageLocalRefresh('insertText', beforePos"
  patch(typing, raw, `    this.wasm.typedLetters = this.textarea.value;\n${raw}`)

  const session = join(studio, 'src/core/canvas-metric-session.ts')
  patch(session, '  lastError: string | null = null;\n', `  lastError: string | null = null;
  /** What the document was last gone through for, and the letters found then; null before it was. */
  private measured: { of: string; letters: Set<string> } | null = null;

  /**
   * Whether letters typed need nothing measured before they are drawn: the document was gone through with the fonts it has now, and
   * they are Hangul, whose widths need none, or among those found then, or none was found.
   */
  holds({ document, fonts }: SupplementalMetricGeneration, typed: string): boolean {
    const { of, letters } = this.measured ?? {};
    return of === \`\${document}/\${fonts}\` && (!letters?.size || [...typed].every(letter => letters.has(letter) || /[\\s\\p{Script=Hangul}]/u.test(letter)));
  }
`)
  patch(session, 'invalidate(): void { this.epoch += 1;', 'invalidate(): void { this.epoch += 1; this.measured = null;')
  patch(session, '      const selected = doc.selectCanvasMetrics(replies.length > 0);\n',
    '      const selected = doc.selectCanvasMetrics(replies.length > 0);\n      this.measured = { of: `${generation.document}/${generation.fonts}`, letters: new Set(replies.map(reply => reply.cluster)) };\n')

  const bridge = join(studio, 'src/core/wasm-bridge.ts')
  patch(bridge, '  private canvasMetrics = new CanvasMetricSession();\n',
    '  private canvasMetrics = new CanvasMetricSession();\n  /** The letters typed (none where some were taken out) in the edit told of next; null for any other edit. */\n  typedLetters: string | null = null;\n')
  patch(bridge, 'isCurrent: () => boolean = () => true, editedPage: number | null = null,\n  ): Promise<boolean> {',
    'isCurrent: () => boolean = () => true, editedPage: number | null = null, typed: string | null = null,\n  ): Promise<boolean> {')
  patch(bridge, '    if (!metricDoc || !current()) return false;\n', `    if (!metricDoc || !current()) return false;
    if (typed !== null && backend === 'canvas2d'
      && this.canvasMetrics.holds({ document: this._documentGeneration, fonts: this.canvasFontGeneration }, typed)) return false;
`)

  const view = join(studio, 'src/view/canvas-view.ts')
  patch(view, 'const AUTO_RENDERER_RESELECTION_DELAY_MS = 300;\n', 'const AUTO_RENDERER_RESELECTION_DELAY_MS = 300;\n/** How long the typing rests before the document is gone through for letters to measure. */\nconst MEASURE_REST_MS = 1_000;\n')
  patch(view, `    if (this.disposed) return null;
    // 이전 편집의`, `    const typed = this.wasm.typedLetters;
    this.wasm.typedLetters = null;
    if (this.disposed) return null;
    // 이전 편집의`)
  patch(view, '    if (!pinned) return this.selectNextDocumentRevision(true, editedPage);\n', `    if (!pinned) {
      const next = await this.selectNextDocumentRevision(true, editedPage, typed);
      if (next && typed !== null) this.scheduleAutoRendererReselection(MEASURE_REST_MS);
      return next;
    }
`)
  patch(view, '() => Promise.resolve(pinned), editedPage);\n', '() => Promise.resolve(pinned), editedPage, typed);\n')
  patch(view, '  private scheduleAutoRendererReselection(): void {\n', '  private scheduleAutoRendererReselection(rest = AUTO_RENDERER_RESELECTION_DELAY_MS): void {\n')
  patch(view, '    }, AUTO_RENDERER_RESELECTION_DELAY_MS);\n', '    }, rest);\n')
  patch(view, 'selectNextDocumentRevision(resetResources = true, editedPage: number | null = null): Promise<{', 'selectNextDocumentRevision(resetResources = true, editedPage: number | null = null, typed: string | null = null): Promise<{')
  patch(view, '      return this.rendererSession.resolve(this.wasm);\n    }, editedPage);\n', '      return this.rendererSession.resolve(this.wasm);\n    }, editedPage, typed);\n')
  patch(view, '    editedPage: number | null = null,\n  ): Promise<{ selection: RendererSessionSelection; backendChanged: boolean } | null> {',
    '    editedPage: number | null = null,\n    typed: string | null = null,\n  ): Promise<{ selection: RendererSessionSelection; backendChanged: boolean } | null> {')
  patch(view, '        () => current() && this.rendererSession.isCurrent(preparedSelection), editedPage);\n', '        () => current() && this.rendererSession.isCurrent(preparedSelection), editedPage, typed);\n')
}
