package store

// NewHookSecret gives a workflow a new web request address's secret: the
// address it had starts it no more.
func (w *Writer) NewHookSecret(workflow string, secret Secret) error {
	_, err := w.exec(`UPDATE workflows SET secret = ? WHERE id = ?`, secret, workflow)
	return err
}
