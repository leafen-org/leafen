export declare const onMac: boolean;
/** The same keys written either way (Cmd or Mod, the modifiers in any order) as one. */
export declare const sameKeys: (keys: string) => string;
/** Whether no page in a tab has these keys: the browser, or the computer, keeps them. */
export declare const keptByBrowser: (keys: string) => boolean;
/** Whether one key press is these keys ("Mod+Shift+V"), by where the key is rather than what it types. */
export declare function pressedOnce(keys: string, event: KeyboardEvent): boolean;
/** Whether the browser alone was kept from a press, which nothing on the page has taken by that. */
export declare const keptFromBrowser: (event: Event) => boolean;
/** Has the presses that are the editor's (`editors`) be the editor's alone from now on. Answers what ends that. */
export declare function editorsAlone(editors: (event: KeyboardEvent) => boolean): () => void;
