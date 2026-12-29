// Package storageusage describes storage measured by a network member on its own disk.
package storageusage

import (
	"crypto/sha256"
	"fmt"
	"time"
)

type Policy struct {
	ChatMiB      int  `json:"chat_mib"`
	TrimPictures bool `json:"trim_pictures"`
	Auto         bool `json:"auto"`
	LimitMiB     int  `json:"limit_mib"`
	ReserveMiB   int  `json:"reserve_mib"`
	Keep         int  `json:"keep"`
}

func Default() Policy {
	return Policy{Auto: true, ChatMiB: 512, LimitMiB: 4096, ReserveMiB: 1024, Keep: 100}
}
func (p Policy) Valid() bool {
	return p.ChatMiB >= 1 && p.ChatMiB <= 512 && p.LimitMiB >= 128 && p.LimitMiB <= 1048576 && p.ReserveMiB >= 128 && p.ReserveMiB <= 1048576 && p.Keep >= 1 && p.Keep <= 10000
}

type Report struct {
	ChatBytes    int64     `json:"chat_bytes"`
	OldChatBytes int64     `json:"old_chat_bytes"`
	Measured     time.Time `json:"measured"`
	Total        int64     `json:"total"`
	Free         int64     `json:"free"`
	Databases    int64     `json:"databases"`
	GatewayBytes int64     `json:"gateway_bytes"`
	Images       int64     `json:"images"`
	Packages     int64     `json:"packages"`
	Cache        int64     `json:"cache"`
	OldImages    int64     `json:"old_images"`
	Count        int64     `json:"count"`
	Preview      string    `json:"preview,omitempty"`
	Problem      string    `json:"problem,omitempty"`
}

func (r Report) Pressure(p Policy) bool {
	return r.Total > int64(p.LimitMiB)<<20 || r.Free < int64(p.ReserveMiB)<<20
}

func Revision(value string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(value))) }
