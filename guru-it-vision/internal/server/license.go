package server

// The install key's end date, as the running server applies it: once a dated key has run out, nobody
// can watch, play back or change anything until a new key is entered. Recording, AI events and alerts
// keep running. A copy with no key stored (installed before keys existed) is never locked.

import (
	"net/http"
	"strings"
	"time"

	"giv/internal/hub"
	"giv/internal/store"
)

// licenseState is nil when no key is stored.
func licenseState() store.Obj {
	key := store.Str(store.Settings(), "license")
	if key == "" {
		return nil
	}
	l, err := hub.CheckLicense(key)
	if err != nil { // edited by hand
		return store.Obj{"name": "", "expires": "", "expired": true}
	}
	now := time.Now()
	o := store.Obj{"name": l.Name, "expires": l.Expires, "expired": l.Expired(now)}
	if l.Expires != "" {
		o["daysLeft"] = l.DaysLeft(now)
	}
	return o
}

func licenseExpired() bool {
	st := licenseState()
	return st != nil && st["expired"] == true
}

// putLicense stores a new key (admin only).
func (s *Server) putLicense(w http.ResponseWriter, r *http.Request, me *Principal) error {
	if me.Hub || me.Role != "admin" {
		return fail(403, "ไม่อนุญาต")
	}
	b, err := readJSON(r)
	if err != nil {
		return err
	}
	key := strings.Join(strings.Fields(field(b, "key")), "")
	l, err := hub.CheckLicense(key)
	if err != nil {
		return fail(400, err.Error())
	}
	if l.Expired(time.Now()) {
		return fail(400, "รหัสติดตั้งหมดอายุแล้ว")
	}
	store.SetSettings(store.Obj{"license": key})
	send(w, 200, licenseState())
	return nil
}
