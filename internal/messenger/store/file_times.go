package store

import (
	"context"
	"strconv"
	"strings"
)

// FileTimes are when some files were last changed and when one person last
// opened each, as the Files tab orders and says them ("최근에 확인함",
// "마지막으로 업데이트함"): by file, Viewed 0 for one they never opened.
type FileTimes struct {
	Updated, Viewed int64
}

// TimesOf are the times of some files for one person, by file.
func (store *Store) TimesOf(ctx context.Context, viewer int64, files []int64) (map[int64]FileTimes, error) {
	times := map[int64]FileTimes{}
	if len(files) == 0 {
		return times, nil
	}
	numbers := make([]string, len(files))
	for at, file := range files {
		numbers[at] = strconv.FormatInt(file, 10)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT f.pk, ifnull(f.updated_at, f.created_at), ifnull(v.seen_at, 0) FROM files AS f
		LEFT JOIN file_views AS v ON v.file = f.pk AND v.user = ? WHERE f.pk IN (SELECT value FROM json_each(?))`, viewer, "["+strings.Join(numbers, ",")+"]")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var file int64
		var one FileTimes
		if err := rows.Scan(&file, &one.Updated, &one.Viewed); err != nil {
			return nil, err
		}
		times[file] = one
	}
	return times, rows.Err()
}

// CanvasWordCounts are, of the files given, the canvases' and how many words
// each holds: its words for search, counted between spaces and lines (a run
// of them counts again, as words rarely stand so).
func (store *Store) CanvasWordCounts(ctx context.Context, files []int64) (map[int64]int, error) {
	counts := map[int64]int{}
	if len(files) == 0 {
		return counts, nil
	}
	numbers := make([]string, len(files))
	for at, file := range files {
		numbers[at] = strconv.FormatInt(file, 10)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT file, length(w) - length(replace(w, ' ', '')) + (w != '')
		FROM (SELECT file, trim(replace(replace(words, char(10), ' '), char(9), ' ')) AS w FROM canvases WHERE file IN (SELECT value FROM json_each(?)))`,
		"["+strings.Join(numbers, ",")+"]")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var file int64
		var count int
		if err := rows.Scan(&file, &count); err != nil {
			return nil, err
		}
		counts[file] = count
	}
	return counts, rows.Err()
}
