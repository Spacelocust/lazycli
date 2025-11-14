package tools

import (
	"fmt"
	"time"
)

// FormatDate formats a time to a readable string
func FormatDate(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// TruncateString truncates a string to maxLen with ellipsis
func TruncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// FormatBytes converts bytes to human-readable format
func FormatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// func readFromPipeByLine() []string {
// 	reader := bufio.NewReader()
// 	lines := []string{}

// 	for {
// 		line, err := reader.ReadString('\n')
// 		if err != nil {
// 			break // Exit loop on error, typically EOF (Ctrl+D)
// 		}
// 		lines = append(lines, strings.TrimSpace(line))
// 	}
// 	return lines
// }
