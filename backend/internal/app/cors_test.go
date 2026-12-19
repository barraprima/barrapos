package app

import "testing"

func TestOriginAllowed(t *testing.T) {
	list := []string{"https://portal.barraprima.com", "http://localhost:*", "http://127.0.0.1:*"}
	for origin, want := range map[string]bool{
		"https://portal.barraprima.com":   true,
		"http://localhost:3100":           true,
		"http://localhost:3000":           true,
		"http://127.0.0.1:8080":           true,
		"http://localhost":                false,
		"http://localhost:3000.evil.com":  false,
		"http://localhost:*":              false,
		"https://evil.com":                false,
		"null":                            false,
		"https://portal.barraprima.com.x": false,
	} {
		if got := originAllowed(list, origin); got != want {
			t.Errorf("%s: got %v, want %v", origin, got, want)
		}
	}
}
