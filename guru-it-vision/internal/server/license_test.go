package server

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/http/httptest"
	"testing"
	"time"

	"giv/internal/hub"
	"giv/internal/store"
)

func TestExpiredKeyLocksScreensNotStatus(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old, oldKey := hub.PublicKey, store.Str(store.Settings(), "license")
	hub.PublicKey = pub
	defer func() {
		hub.PublicKey = old
		store.SetSettings(store.Obj{"license": oldKey})
	}()

	enc := base64.RawURLEncoding.EncodeToString
	payload := []byte("old customer\n2020-01-01\n2020-02-01")
	expired := "GV1." + enc(payload) + "." + enc(ed25519.Sign(priv, append([]byte("guruview-license\n"), payload...)))
	s := &Server{}
	call := func(me *Principal, method, target string) int { // the way a real request enters
		r := httptest.NewRequest(method, target, nil)
		w := httptest.NewRecorder()
		if err := s.api(w, r, r.URL.Path, r.URL.Query(), me); err != nil {
			handleErr(w, err, false)
		}
		return w.Code
	}
	admin := &Principal{Username: "a", Role: "admin"}

	store.SetSettings(store.Obj{"license": expired})
	if c := call(admin, "GET", "/api/cameras"); c != 402 {
		t.Errorf("expired: cameras = %d", c)
	}
	if c := call(admin, "GET", "/api/me"); c != 200 {
		t.Errorf("expired: me = %d", c)
	}
	if c := call(&Principal{Username: "hub", Role: "admin", Hub: true}, "GET", "/api/cameras"); c == 402 {
		t.Error("expired: the hub lost camera status")
	}
	done := make(chan struct{})
	c := &closed{ch: make(chan struct{})}
	go closeWhenNot(func() bool { return !licenseExpired() }, done, time.Millisecond, c)
	select {
	case <-c.ch:
	case <-time.After(time.Second):
		t.Error("expired: running video was not cut")
	}
	close(done)
	good, _ := hub.NewLicense("new", "month", priv)
	store.SetSettings(store.Obj{"license": good})
	if c := call(admin, "GET", "/api/cameras"); c == 402 {
		t.Error("renewed key still locked")
	}
}

type closed struct{ ch chan struct{} }

func (c *closed) Close() error { close(c.ch); return nil }
