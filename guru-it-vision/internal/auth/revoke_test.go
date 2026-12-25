package auth

import (
	"testing"

	"giv/internal/store"
)

func TestRevoke(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	u := store.Obj{"username": "bob", "ver": float64(1)}
	if err := store.UpdateUsers(func([]store.Obj) ([]store.Obj, error) { return []store.Obj{u}, nil }); err != nil {
		t.Fatal(err)
	}
	a := MakeToken(u)
	if ReadToken(a) == nil {
		t.Fatal("fresh token refused")
	}
	Revoke("junk.token")
	Revoke(a)
	if ReadToken(a) != nil {
		t.Fatal("signed-out token still works")
	}
	revoked.list = nil // a restart
	if ReadToken(a) != nil {
		t.Fatal("a restart brought the session back")
	}
	if len(revoked.list) != 1 {
		t.Fatalf("junk remembered: %v", revoked.list)
	}
}
