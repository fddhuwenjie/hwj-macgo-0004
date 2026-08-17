package httpapi

import "time"

func newID(prefix string) string {
	return prefix + time.Now().Format("20060102150405.000000000")
}
