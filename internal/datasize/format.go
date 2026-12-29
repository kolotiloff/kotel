// Package datasize formats byte limits for display.
package datasize

import "strconv"

// MB formats a byte count in decimal megabytes, retaining exact small limits.
func MB(n int64) string {
	return strconv.FormatFloat(float64(n)/1_000_000, 'f', -1, 64) + " MB"
}
