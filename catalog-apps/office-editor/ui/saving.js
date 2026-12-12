// Whether the opened file is saved, as Leafen's save answered rather than as
// the engine says: an engine counts its document saved the moment it hands
// the file over (it says the document is clean right after <app>:save, and
// asks for no answer), so a save Leafen couldn't take, or one the person
// left in Leafen's question about a newer version, still read "saved" in
// the engine's own bar. The bar here says what Leafen has, and Leafen's
// question before closing follows the same answer.

/**
 * Keeps the bar's status and Leafen's unsaved flag: changes the engine
 * tells come in through `changed`, what is typed into a cell it hasn't
 * counted yet through `typing` (cell-editing.js), the files its Save hands
 * over through `save` (one at a time). A save kept as a copy (Leafen's
 * question about a newer version) makes the copy the file in view: `copied`
 * gives the engine its name, and answers whether the engine shows it; where
 * it can't, the bar names the copy before what it says (2026-12-09: the
 * editor's title kept the original's name, so the person went on as if
 * editing the original).
 */
export function savingState({ leafen, say, status, saveButton, contentType, copied }) {
  let unsaved = false, typed = false, before = "", changes = 0, queue = Promise.resolve(), named = "";
  const show = (word) => { status.textContent = named && word ? `${named} · ${word}` : word; };
  const flag = () => leafen.setUnsaved(unsaved || typed).catch(() => undefined);
  const tell = (value) => {
    unsaved = value;
    flag();
  };
  const failed = () => {
    tell(true);
    show(say.notSaved);
    leafen.notice(say.notSavedNotice).catch(() => undefined);
  };
  return {
    changed() {
      changes++;
      tell(true);
      show(say.unsaved);
    },
    typing(value) {
      if (value === typed) return;
      typed = value;
      flag();
      // What was typed and left again leaves the bar as it was.
      if (value) before = status.textContent;
      if (!unsaved) status.textContent = value ? (named ? `${named} · ${say.unsaved}` : say.unsaved) : before;
    },
    save(bytes) {
      queue = queue.then(async () => {
        // The same file again, with nothing changed since Leafen took it, stays as it is.
        if (!unsaved) {
          show(say.saved);
          return;
        }
        const at = changes;
        show(say.saving);
        saveButton.disabled = true;
        try {
          const result = await leafen.saveFile(new Uint8Array(bytes), { contentType });
          if (result.ok) {
            const copy = result.copied?.name;
            if (copy && !await copied?.(copy).catch(() => false)) named = copy;
            // Changes made while it saved are still to save.
            if (changes === at) tell(false);
            show(changes === at ? say.saved : say.unsaved);
          } else if (result.conflict) {
            // Settled in Leafen's own question: what the person kept stays unsaved here.
            tell(true);
            show(say.unsaved);
          } else {
            failed();
          }
        } catch {
          failed();
        } finally {
          saveButton.disabled = false;
        }
      });
      return queue;
    },
  };
}
