package shared

import (
	"fmt"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// FormatBytes renders a byte count with a binary suffix (B, KB, MB, GB).
func FormatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// FormatDuration renders a duration as seconds with one decimal place.
func FormatDuration(d time.Duration) string {
	seconds := d.Seconds()
	if seconds < 1 {
		return fmt.Sprintf("%.2fs", seconds)
	}
	return fmt.Sprintf("%.1fs", seconds)
}

// PercentOf returns the download progress as a fraction in [0, 1].
func PercentOf(downloaded, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(downloaded) / float64(total)
}

// ComponentIDs returns the component IDs in order, preserving duplicates-free
// identity mapping used by the download screens.
func ComponentIDs(components []entity.Component) []string {
	ids := make([]string, 0, len(components))
	for _, c := range components {
		ids = append(ids, c.ID)
	}
	return ids
}
