package hub

// Install keys: the seller signs the customer's name and an end date with the release key; giv checks
// it offline with the public key already built in. New installs ask for it; the server locks the
// screens (never the recording) once a dated key has run out.
//
// shortcut: not tied to a machine, so one key works on any number of PCs (the name inside shows whose
// it is). Sign a machine id as well when copying turns out to matter.

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

const (
	licenseTag    = "GV1"
	licenseDomain = "guruview-license\n" // keeps a licence signature from ever passing as anything else
)

var errLicense = errors.New("รหัสติดตั้งไม่ถูกต้อง")

// License is what a genuine key says. Expires is the last day it is good for (YYYY-MM-DD), "" = for good.
type License struct{ Name, Expires string }

// Expired reports whether the last day has passed.
func (l License) Expired(now time.Time) bool {
	return l.Expires != "" && now.Format("2006-01-02") > l.Expires
}

// DaysLeft counts the days after today that the key is still good for.
func (l License) DaysLeft(now time.Time) int {
	end, err1 := time.Parse("2006-01-02", l.Expires)
	today, err2 := time.Parse("2006-01-02", now.Format("2006-01-02"))
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(end.Sub(today).Hours() / 24)
}

// NewLicense returns the key to hand to the customer. term is "month", "year" or "forever".
func NewLicense(name, term string, priv ed25519.PrivateKey) (string, error) {
	expires := ""
	switch term {
	case "month":
		expires = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	case "year":
		expires = time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	case "forever":
	default:
		return "", errors.New(`term must be "month", "year" or "forever"`)
	}
	return signLicense(License{Name: name, Expires: expires}, priv)
}

func signLicense(l License, priv ed25519.PrivateKey) (string, error) {
	name := l.Name
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return "", errors.New("customer name is required, on one line")
	}
	payload := []byte(name + "\n" + time.Now().Format("2006-01-02") + "\n" + l.Expires)
	sig := ed25519.Sign(priv, append([]byte(licenseDomain), payload...))
	enc := base64.RawURLEncoding.EncodeToString
	return licenseTag + "." + enc(payload) + "." + enc(sig), nil
}

// CheckLicense reads a genuine key (expired or not). Spaces and line breaks picked up while
// pasting are ignored.
func CheckLicense(key string) (License, error) {
	parts := strings.Split(strings.Join(strings.Fields(key), ""), ".")
	if len(parts) != 3 || parts[0] != licenseTag || len(PublicKey) != ed25519.PublicKeySize {
		return License{}, errLicense
	}
	payload, err1 := base64.RawURLEncoding.DecodeString(parts[1])
	sig, err2 := base64.RawURLEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || !ed25519.Verify(PublicKey, append([]byte(licenseDomain), payload...), sig) {
		return License{}, errLicense
	}
	f := append(strings.Split(string(payload), "\n"), "", "")
	return License{Name: f[0], Expires: f[2]}, nil
}
