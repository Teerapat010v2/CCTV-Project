package auth

import "testing"

// Produced by Node's crypto.scrypt (N=16384 r=8 p=1) for the password "correct horse".
const nodeHash = "scrypt$Advzx8raAU6hxcLgCpSyDA==$eqEAaRWU6noByxg1WwZmtdvGlaVQOmw+E9mWZwFfRQT0bjAJMYPHVvKsGqjvEVgFTE6Rlyb/yakcBsn9jSuuUA=="

func TestVerifiesHashMadeByNode(t *testing.T) {
	if !Verify("correct horse", nodeHash) {
		t.Fatal("Node-made hash rejected")
	}
	if Verify("wrong", nodeHash) {
		t.Fatal("wrong password accepted")
	}
}
