package cam

import (
	"encoding/base64"
	"strings"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// digestValid verifies a Digest Authorization header the way a camera would.
func digestValid(auth, method, uri, user, pass, realm string) bool {
	if !strings.HasPrefix(auth, "Digest ") {
		return false
	}
	p := map[string]string{}
	for _, m := range paramRE.FindAllStringSubmatch(auth[7:], -1) {
		v := m[2]
		if v == "" {
			v = m[3]
		}
		p[strings.ToLower(m[1])] = v
	}
	if p["username"] != user || p["realm"] != realm || p["uri"] != uri {
		return false
	}
	ha1 := md5hex(user + ":" + realm + ":" + pass)
	ha2 := md5hex(method + ":" + uri)
	var want string
	if p["qop"] == "auth" {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + p["nc"] + ":" + p["cnonce"] + ":auth:" + ha2)
	} else {
		want = md5hex(ha1 + ":" + p["nonce"] + ":" + ha2)
	}
	return p["response"] == want
}
