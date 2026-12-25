// giv is the GuruView server and admin CLI in one binary.
//
//	giv                                   run the server
//	printf '%s' "$PASS" | giv set-user <username> [admin|viewer]
//	giv list-users
//	giv hub-token [new]
//	giv version
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"giv/internal/auth"
	"giv/internal/hub"
	"giv/internal/server"
	"giv/internal/store"
	"giv/public"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	if len(os.Args) > 1 {
		os.Exit(cli(os.Args[1:]))
	}
	if hub.DefaultUpdater.StartTrial() { // the version just installed keeps stopping: the previous one is back
		os.Exit(hub.ExitCodeRestart)
	}
	srv := server.New(server.ConfigFromEnv(public.FS))
	done := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		srv.Stop()
		close(done)
	}()
	if len(store.Users()) == 0 {
		log.Println("No users yet. Create one with: giv set-user admin admin  (password on stdin)")
	}
	if err := srv.Run(); err != nil {
		log.Fatal(err)
	}
	<-done
}

func cli(args []string) int {
	cmd := args[0]
	switch cmd {
	case "check-key", "set-key": // used by the installers: exit 0 for a genuine key still in date; set-key also keeps it
		key := strings.Join(args[1:], "")
		l, err := hub.CheckLicense(key)
		if err == nil && l.Expired(time.Now()) {
			err = errors.New("รหัสติดตั้งหมดอายุแล้ว")
		}
		if err != nil {
			return fail(err)
		}
		if cmd == "set-key" {
			store.SetSettings(store.Obj{"license": key})
		}
		fmt.Println(l.Name)
		return 0
	case "list-users":
		for _, u := range store.Users() {
			fmt.Printf("%s\t%s\n", store.Str(u, "username"), store.Str(u, "role"))
		}
		return 0
	case "set-user":
		if len(args) < 2 {
			break
		}
		username, err := auth.ValidateUsername(args[1])
		if err != nil {
			return fail(err)
		}
		role := "admin"
		if len(args) > 2 && args[2] == "viewer" {
			role = "viewer"
		}
		raw, _ := io.ReadAll(bufio.NewReader(os.Stdin))
		password, err := auth.ValidatePassword(strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r"))
		if err != nil {
			return fail(err)
		}
		hash, err := auth.Hash(password)
		if err != nil {
			return fail(err)
		}
		created := true
		err = store.UpdateUsers(func(l []store.Obj) ([]store.Obj, error) {
			for i, u := range l {
				if store.Str(u, "username") == username {
					n := make(store.Obj, len(u)+2)
					for k, v := range u {
						n[k] = v
					}
					n["role"], n["hash"], n["ver"] = role, hash, store.Num(u, "ver")+1
					l[i] = n
					created = false
					return l, nil
				}
			}
			return append(l, store.Obj{"username": username, "role": role, "hash": hash, "ver": float64(0)}), nil
		})
		if err != nil {
			return fail(err)
		}
		verb := "updated"
		if created {
			verb = "created"
		}
		fmt.Printf("%s user %q (%s)\n", verb, username, role)
		return 0
	case "connect":
		// Join a central server: giv connect <https://hub.example.com> <pairing code> [--allow-view]. Restart the service afterwards.
		// --allow-view is the customer saying yes to watching video through the hub (same switch as the settings page).
		if len(args) < 3 {
			break
		}
		_, name, _, err := server.PairHub(context.Background(), args[1], args[2])
		if err != nil {
			return fail(err)
		}
		if len(args) > 3 && args[3] == "--allow-view" {
			store.SetSettings(store.Obj{"hubView": true})
		}
		fmt.Printf("connected to %s\n", name)
		return 0
	case "version":
		fmt.Println(server.Version)
		return 0
	case "hub-token":
		// Key that lets a central GuruView hub show this server's cameras. `hub-token new` replaces it.
		t := store.HubToken()
		if t == "" || (len(args) > 1 && args[1] == "new") {
			t = store.NewHubToken()
		}
		fmt.Println(t)
		return 0
	}
	fmt.Println("usage: set-user <username> [admin|viewer]  (password on stdin) | list-users | hub-token [new] | connect <hub url> <code> | check-key <key> | set-key <key> | version")
	return 1
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "error:", err)
	return 1
}
