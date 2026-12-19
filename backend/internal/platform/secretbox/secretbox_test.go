package secretbox

import "testing"

func TestSealOpen(t *testing.T) {
	b, err := New(DevKey())
	if err != nil {
		t.Fatal(err)
	}
	s, err := b.Seal([]byte("SB-Mid-server-abc"), []byte("pac_1"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Open(s, []byte("pac_1"))
	if err != nil || string(got) != "SB-Mid-server-abc" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := b.Open(s, []byte("pac_2")); err == nil {
		t.Fatal("opened with the wrong aad")
	}
}
