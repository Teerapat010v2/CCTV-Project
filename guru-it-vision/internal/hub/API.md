# internal/hub

Port of server/tunnel.js, server/updater.js, server/apply-update.js (+ tools/release.js packaging).
Standard library plus `giv/internal/store`. The wire protocol is unchanged: a Go site can dial a Node hub and the reverse.

## Tunnel protocol (unchanged)
Site -> hub: `GET <hub path>/api/tunnel`, headers `Connection: Upgrade`, `Upgrade: giv-tunnel`, `Authorization: Bearer <site token>`.
Hub -> site: `HTTP/1.1 101 Switching Protocols\r\nUpgrade: giv-tunnel\r\nConnection: Upgrade\r\n\r\n`. After that the hub speaks
plain HTTP/1.1 (or a websocket upgrade) on the socket and the site serves it with its normal handler. Site keeps 6 idle sockets,
replaces a socket as soon as the hub sends its first byte, rotates unused ones after 4 min, 15 s handshake timeout, backoff 4 s doubling to 60 s (reset on success).
Hub waits 5 s in Take for a socket, then "tunnel offline".

## Hub side (hub.go)
- `var ErrOffline error` -- "tunnel offline".
- `var TakeTimeout time.Duration` -- default 5 s, used by DialContext/Transport.
- `func BearerToken(r *http.Request) string` -- token of `Authorization: Bearer x` ("" if none). The API layer compares it with the site token (constant time) before calling ServeUpgrade.
- `type Hub`, `func NewHub() *Hub`, `var Default *Hub` -- idle socket pool per site id.
- `func (h *Hub) Accept(conn net.Conn, siteID string) error` -- (Node accept) answers 101, keeps the socket idle or gives it to a waiting Take. Closes conn on error.
- `func (h *Hub) ServeUpgrade(w http.ResponseWriter, r *http.Request, siteID string) error` -- hijacks the request and calls Accept (the `/api/tunnel` route body after auth).
- `func (h *Hub) Take(siteID string, timeout time.Duration) (net.Conn, error)` -- oldest live idle socket, else waits; ErrOffline on timeout.
- `func (h *Hub) TakeContext(ctx context.Context, siteID string, timeout time.Duration) (net.Conn, error)` -- Take that honours ctx.
- `func (h *Hub) IdleCount(siteID string) int` / `SeenAt(siteID string) int64` -- Node idleCount / seenAt (Unix ms, 0 = never).
- `func (h *Hub) DialContext(siteID string) func(ctx context.Context, network, addr string) (net.Conn, error)` -- for http.Transport.DialContext.
- `func (h *Hub) Transport(siteID string) *http.Transport` -- cached; one tunnel socket per request, no reuse (Node tunnelAgent). Use URL `http://tunnel.invalid/...`.
- `func (h *Hub) Forget(siteID string)` -- drop and close everything of a site (site deleted).
- `func (h *Hub) Close()` -- close all idle sockets, fail waiters, refuse further Accepts.
- `func Splice(a, b net.Conn)` -- bidirectional copy, closes both; the websocket path of pipeUpgrade (Take, write the upgrade request to the socket, Splice with the hijacked client conn).
- Package-level wrappers on Default: `Accept`, `Take`, `IdleCount`, `SeenAt`.

## Site side (client.go)
- `type ClientStatus struct{URL string "url"; Connected bool "connected"; Error string "error"; Since int64 "since"}` -- Node clientStatus() JSON (merge into `{hub,name,...}`).
- `type Client`, `func NewClient() *Client`
- `func (c *Client) Connect(handler http.Handler, hubURL, token string)` -- (re)start dialling; empty hubURL stops. Serves handler on tunnel sockets.
- `func (c *Client) Status() ClientStatus`, `func (c *Client) Close()` -- Close kills all sockets including in-flight ones.
- `func Connect(handler, hubURL, token)`, `func TunnelStatus() ClientStatus`, `func Disconnect()`, `func Stop()` -- default client.
- Tunables (set before Connect): `Pool=6`, `Rotate=4m`, `HandshakeTimeout=15s`, `BackoffStart=2s`, `BackoffMax=60s`.

## Updater (updater.go)
- `var Version string` ("0.1.0", override with `-ldflags "-X giv/internal/hub.Version=x.y.z"`), `var PublicKey ed25519.PublicKey` (embedded update-public.pem; tests replace it).
- `const ExitCodeRestart = 3`, `const MaxUpdateBytes = 300 MiB`.
- `func ParsePublicKeyPEM([]byte) (ed25519.PublicKey, error)`, `func ParsePrivateKeyPEM([]byte) (ed25519.PrivateKey, error)` (the existing release-keys/update-private.pem works).
- `func Newer(a, b string) bool` -- version ordering.
- `type Manifest`, `func ManifestName(goos, goarch string) string` (`latest-<os>-<arch>.json`), `func PackageName(goos, goarch, version string) string` (`giv-<os>-<arch>[-<version>].tar.gz`).
- `type Status` (JSON the UI reads: current,state,error,checkedAt,latest{version,notes,date,size}|null,source,canApply,lastResult), `type Latest`, `type Result`.
- `type Updater` (fields Version, Dir, ReleaseDir, SourceFn, GOOS, GOARCH, ExePath, SelfUpdate, HTTP, Exit, ExitDelay, Now; all default sensibly), `func NewUpdater() *Updater`, `var DefaultUpdater`.
  - `Check() Status`, `Apply() (Status, error)`, `Status() Status`, `CanApply() bool`, `ReleaseFile(name string) (path string, ok bool)`.
  - Package wrappers: `Check()`, `Apply()`, `UpdateStatus()`, `ReleaseFile()`.
- `func BuildRelease(binPath, version, notes, goos, goarch string, priv ed25519.PrivateKey, outDir string) (*Manifest, error)` -- Go counterpart of tools/release.js.
- `func (u *Updater) StartTrial() bool` -- call first at startup; true = the previous version was put back, exit with `ExitCodeRestart`.
- `func (u *Updater) EndTrial()` -- call once the server has run for a minute; accepts the new version and removes `<exe>.old`.

### Release layout
Per platform: `giv-<goos>-<goarch>-<version>.tar.gz` (also accepted: `giv-<goos>-<goarch>.tar.gz`) containing exactly `giv` (`giv.exe` on windows) and `VERSION`
(plain text). Manifest `latest-<goos>-<goarch>.json` with the same fields as Node's latest.json. Signature = base64 ed25519 over the exact tarball bytes.
Publish both in `<data>/releases/`; they are served at `/updates/<name>` (use ReleaseFile for validation).

## Deliberate deviations from Node
- Manifest name is per platform (`latest-<os>-<arch>.json`, files `giv-<os>-<arch>*.tar.gz`); a Node `latest.json` package (guru-it-vision-*.tar.gz) is rejected as invalid. Node sites keep using `latest.json`.
- No separate privileged applier and no GIV_UPDATE_KEY file: the key is embedded. `Apply` does download + verify + install in one call, then calls `Exit(3)` after `ExitDelay` (1.5 s) for the service manager to restart (needs Restart=always, not on-failure-with-0). Signature is verified at download and again from the file on disk before extracting; checksum, version-in-package == announced version, and downgrade (`Newer`) checks kept. Old binary kept as `<exe>.prev` (hard link) or `<exe>.old` (Windows).
- Check() while checking/downloading/installing just returns the status.
- Idle sockets on the hub are watched, so a socket the site silently closed is dropped from IdleCount at once (Node only notices when it is used or errors).
- Invalid hub URL: status error is set and nothing is dialled (Node loops forever in fill()).
- Reconnecting with Connect() closes the old configuration's idle sockets; Node left them open.
- Error text for connection failures uses a code derived from the Go error (ECONNREFUSED/ENOTFOUND/ETIMEDOUT/ECONNRESET, else the message).
