package store

// GroupToChannel turns a group direct message into a private channel of a
// name, placed in a workspace, as Slack's "비공개 채널로 변경": its people,
// messages and files stay.
func (w *Writer) GroupToChannel(conversation int64, name, workspace string) error {
	result, err := w.exec(`UPDATE conversations SET kind = 'private', name = ?, group_name = '' WHERE pk = ? AND kind = 'mpim'`, name, conversation)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	_, err = w.exec(`INSERT OR IGNORE INTO conversation_workspaces (conversation, workspace) VALUES (?, ?)`, conversation, workspace)
	return err
}
