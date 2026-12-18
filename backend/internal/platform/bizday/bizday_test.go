package bizday

import (
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	cases := []struct {
		utc    string
		tz     string
		cutoff string
		want   string
	}{
		{"2026-12-18T18:30:00Z", "Asia/Jakarta", "04:00", "2026-12-18"},  // 01:30 WIB on the 19th, before 04:00
		{"2026-12-18T21:30:00Z", "Asia/Jakarta", "04:00", "2026-12-19"},  // 04:30 WIB
		{"2026-12-18T17:30:00Z", "Asia/Jakarta", "00:00", "2026-12-19"},  // 00:30 WIB
		{"2026-12-18T16:30:00Z", "Asia/Makassar", "00:00", "2026-12-19"}, // 00:30 WITA
		{"2026-12-18T14:30:00Z", "Asia/Jayapura", "00:00", "2026-12-18"}, // 23:30 WIT
	}
	for _, c := range cases {
		at, _ := time.Parse(time.RFC3339, c.utc)
		got, err := Of(at, c.tz, c.cutoff)
		if err != nil {
			t.Fatal(err)
		}
		if got.Format("2006-01-02") != c.want {
			t.Errorf("Of(%s, %s, %s) = %s, want %s", c.utc, c.tz, c.cutoff, got.Format("2006-01-02"), c.want)
		}
	}
}
