// Package ids creates prefixed, time-sortable identifiers such as pay_01JF....
package ids

import "github.com/oklog/ulid/v2"

// New returns "<prefix>_<ULID>".
func New(prefix string) string {
	return prefix + "_" + ulid.Make().String()
}
