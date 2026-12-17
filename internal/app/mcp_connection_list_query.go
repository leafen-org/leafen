package app

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

var errMCPConnectionListInvalid = errors.New(errorCodeMCPConnectionListInvalid)

// parseMCPConnectionListQuery reads the connection list's query, its cursor
// aside: how many a window holds. A refusal says which parameter is wrong and
// what it takes.
func parseMCPConnectionListQuery(request *http.Request) (int, error) {
	query := request.URL.Query()
	for _, key := range slices.Sorted(maps.Keys(query)) {
		if key != "cursor" && key != "limit" {
			return 0, refuse(errMCPConnectionListInvalid, "%.80q isn't a parameter of this list, which takes cursor and limit", key)
		}
		if times := len(query[key]); times != 1 {
			return 0, refuse(errMCPConnectionListInvalid, "%s is given %d times: give it once", key, times)
		}
	}
	limit := mcpConnectionListDefaultPageSize
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > mcpConnectionListMaximumPageSize {
			return 0, refuse(errMCPConnectionListInvalid, "%s", queryCountProblem("limit", mcpConnectionListMaximumPageSize, raw))
		}
		limit = parsed
	}
	return limit, nil
}
