package app

import (
	"math"
	"strconv"
)

// mcpActionMeasured say a number by what it measures, for the fields whose
// unit people don't read: seconds in minutes, bytes in MB or GB.
var mcpActionMeasured = map[string]func(number int64, language string) string{
	"viewLinkMaxSeconds": func(seconds int64, language string) string {
		minutes := max(1, (seconds+30)/60)
		if language == "ko" {
			return strconv.FormatInt(minutes, 10) + "분"
		}
		if minutes == 1 {
			return "1 minute"
		}
		return strconv.FormatInt(minutes, 10) + " minutes"
	},
	"storageLimitBytes": mcpActionBytes,
	"maxPackageBytes":   mcpActionBytes,
}

func mcpActionBytes(bytes int64, _ string) string {
	size, unit := float64(bytes)/(1<<20), " MB"
	if size >= 1<<10 {
		size, unit = size/(1<<10), " GB"
	}
	return strconv.FormatFloat(math.Round(size*10)/10, 'f', -1, 64) + unit
}
