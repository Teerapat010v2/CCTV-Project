// giv-license makes an install key for one customer (run by the seller, in this folder):
//
//	go run ./cmd/giv-license month|year|forever "ชื่อลูกค้า"
//
// The key is also added to release-keys/licenses.txt, the record of who got which.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"giv/internal/hub"
)

func main() {
	fail := func(v ...any) { fmt.Fprintln(os.Stderr, v...); os.Exit(1) }
	pem, err := os.ReadFile("release-keys/update-private.pem")
	if err != nil {
		fail("no signing key:", err)
	}
	priv, err := hub.ParsePrivateKeyPEM(pem)
	if err != nil {
		fail("bad signing key:", err)
	}
	args := append(os.Args[1:], "")
	term, name := args[0], strings.TrimSpace(strings.Join(args[1:], " "))
	key, err := hub.NewLicense(name, term, priv)
	if err != nil {
		fail(`usage: giv-license month|year|forever "customer name":`, err)
	}
	if _, err := hub.CheckLicense(key); err != nil {
		fail("this signing key does not match the public key built into giv: installers would refuse the key")
	}
	f, err := os.OpenFile("release-keys/licenses.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fail(err)
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "%s\t%s\t%s\t%s\n", time.Now().Format("2006-01-02"), term, name, key); err != nil {
		fail(err)
	}
	fmt.Println(key)
}
