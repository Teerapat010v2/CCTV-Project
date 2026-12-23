package hub

import (
	"crypto/ed25519"
	"testing"
	"time"
)

func TestLicense(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := PublicKey
	PublicKey = pub
	defer func() { PublicKey = old }()

	key, err := NewLicense(" บริษัท ทดสอบ ", "forever", priv)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := CheckLicense("  " + key[:20] + "\r\n " + key[20:]); err != nil || l.Name != "บริษัท ทดสอบ" || l.Expired(time.Now().AddDate(50, 0, 0)) {
		t.Fatalf("genuine key: %+v %v", l, err)
	}
	_, other, _ := ed25519.GenerateKey(nil)
	forged, _ := NewLicense("x", "year", other)
	for _, bad := range []string{"", "GV1.a.b", forged, key[:len(key)-4], "GV2" + key[3:]} {
		if _, err := CheckLicense(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	month, _ := NewLicense("m", "month", priv)
	l, err := CheckLicense(month)
	end, _ := time.ParseInLocation("2006-01-02", l.Expires, time.Local)
	if err != nil || l.Expired(end.Add(23*time.Hour)) || !l.Expired(end.AddDate(0, 0, 1)) {
		t.Fatalf("month key: %+v %v", l, err)
	}
	if d := l.DaysLeft(end.AddDate(0, 0, -15)); d != 15 {
		t.Errorf("days left = %d", d)
	}
	if _, err := NewLicense("x", "week", priv); err == nil {
		t.Error("unknown term accepted")
	}
	if _, err := NewLicense("  ", "forever", priv); err == nil {
		t.Error("empty name accepted")
	}
}
