// giv-release packs and signs the Go builds for the update server.
//
//	bash tools/build-go.sh 0.2.0
//	go run ./cmd/giv-release 0.2.0 "release notes"
//
// Output: dist/release/ (giv-<os>-<arch>-<version>.tar.gz + latest-<os>-<arch>.json). Upload all of it to the
// update server's data/releases/ folder. The private key is release-keys/update-private.pem (never shipped).
package main

import (
	"crypto/ed25519"
	"fmt"
	"os"

	"giv/internal/hub"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: giv-release <version> [notes]")
		os.Exit(2)
	}
	version, notes := os.Args[1], ""
	if len(os.Args) > 2 {
		notes = os.Args[2]
	}
	pem, err := os.ReadFile("release-keys/update-private.pem")
	if err != nil {
		fmt.Fprintln(os.Stderr, "no signing key:", err)
		os.Exit(1)
	}
	priv, err := hub.ParsePrivateKeyPEM(pem)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bad signing key:", err)
		os.Exit(1)
	}
	// a package signed with another key is refused by every installed copy: stop instead of shipping it
	if pub, ok := priv.Public().(ed25519.PublicKey); !ok || !pub.Equal(hub.PublicKey) {
		fmt.Fprintln(os.Stderr, "this key does not match the public key built into giv: installed copies would refuse the update")
		os.Exit(1)
	}
	built := 0
	for _, t := range [][3]string{{"linux", "amd64", "giv-linux-amd64"}, {"linux", "arm64", "giv-linux-arm64"}, {"windows", "amd64", "giv-windows-amd64.exe"}} {
		if _, err := os.Stat(t[2]); err != nil {
			continue
		}
		m, err := hub.BuildRelease(t[2], version, notes, t[0], t[1], priv, "dist/release")
		if err != nil {
			fmt.Fprintln(os.Stderr, t[2]+":", err)
			os.Exit(1)
		}
		fmt.Println("signed", m.File)
		built++
	}
	if built == 0 {
		fmt.Fprintln(os.Stderr, "no giv-* binaries found: run bash tools/build-go.sh <version> first")
		os.Exit(1)
	}
}
