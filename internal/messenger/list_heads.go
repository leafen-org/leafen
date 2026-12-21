package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
)

// begunNames are the names of the columns a list begins with, in the
// languages the screens say them in: a list's CSV heads them as its reader
// sees them, as Slack's does in theirs. A column renamed keeps its own.
var begunNames = map[string]map[string]string{
	"ko": {"Name": "이름", "Completed": "완료됨", "Assignee": "담당자", "Due Date": "기한"},
}

// headed are a list's columns under the names its downloader reads them by.
func (w *web) headed(ctx context.Context, me caller, columns []listdoc.Column) []listdoc.Column {
	language := w.service.workspaceLocale(ctx, me.data, me.workspace)
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK}); err == nil && w.checks.Languages != nil {
		if account := people[me.user.PK].AccountID; account != "" {
			if read, err := w.checks.Languages(ctx, []string{account}); err == nil && read[account] != "" {
				language = read[account]
			}
		}
	}
	words := begunNames[strings.SplitN(language, "-", 2)[0]]
	if words == nil {
		return columns
	}
	named := make([]listdoc.Column, len(columns))
	for at, column := range columns {
		named[at] = column
		if said, ok := words[column.Name]; ok {
			named[at].Name = said
		}
	}
	return named
}
