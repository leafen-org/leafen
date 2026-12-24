/** Whether this page is a dialog or a pane of the drive's framed in another of the server's pages, an editor's (views/Framed.tsx). */
export const framed = new URLSearchParams(window.location.search).get("framed") === "1";
