package store

// documentStyles keeps the person's own default styles for documents (Format ›
// Paragraph styles › Options in a Word file, as the original keeps them for the
// account): the editor's paragraph styles as it wrote them, JSON, empty while
// the person has saved none. They are the documents' alone.
const documentStyles = `
ALTER TABLE user_settings ADD COLUMN document_styles TEXT NOT NULL DEFAULT '';
`
