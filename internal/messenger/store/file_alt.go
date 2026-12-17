package store

// stepFileAlt keeps what a picture shows in words (Slack's alt_txt), given
// as its upload begins or after: the upload's until it is complete, the
// file's then.
const stepFileAlt = `
ALTER TABLE files ADD COLUMN alt_txt TEXT NOT NULL DEFAULT '';
ALTER TABLE file_uploads ADD COLUMN alt_txt TEXT NOT NULL DEFAULT '';
`

// SetUploadAlt gives an upload not yet complete its words for what it shows.
func (w *Writer) SetUploadAlt(id, alt string) error {
	_, err := w.exec(`UPDATE file_uploads SET alt_txt = ? WHERE id = ?`, alt, id)
	return err
}

// SetFileAlt gives a file its words for what it shows ("" for none).
func (w *Writer) SetFileAlt(file int64, alt string) error {
	_, err := w.exec(`UPDATE files SET alt_txt = ? WHERE pk = ?`, alt, file)
	return err
}
