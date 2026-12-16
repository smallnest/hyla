package terms

import "testing"

func TestRegistry(t *testing.T) {
	r := New()
	if r.Len() != 0 || r.Get("a") != nil {
		t.Fatal("new registry should be empty")
	}
	e := &Entry{Err: "failed"}
	r.Put("a", e)
	if r.Get("a") != e || r.Len() != 1 {
		t.Fatalf("registry = %+v", r)
	}
	r.Delete("a")
	if r.Get("a") != nil || r.Len() != 0 {
		t.Fatal("delete left an entry")
	}
}
