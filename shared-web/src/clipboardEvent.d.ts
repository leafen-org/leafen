/** A clipboard event of this kind with this data, as the browser's own; `more` is what else it is made with. */
export function clipboardEvent(kind: "copy" | "cut" | "paste", data: DataTransfer, more?: EventInit): ClipboardEvent;
