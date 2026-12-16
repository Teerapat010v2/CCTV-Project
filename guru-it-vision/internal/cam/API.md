# package cam (`giv/internal/cam`)

Port of server/brands.js, rtsp.js, deviceinfo.js, camctl.js, discover.js. Stdlib only.
Devices are `store.Obj` with the Node JSON field names (numbers are float64). Every function that does
network I/O takes a `context.Context` first; Node timeouts are kept (RTSP 6 s, HTTP 5 s per request,
UDP discovery 2.5 s, TCP probe 0.7 s, Dahua web 1.5 s). Errors that Node raised with `.status` are `*httpx.Error`.
`*CamError` (camctl) is the Node `CamError`: the API layer should answer it with 502 + `err.Error()`
(as `cameraAct` / the `/camera` GET do).

## brands.go
- `func List() []BrandInfo` - GET /api/brands payload (`id,label,port(null),multi,custom,auto,portLabel`), Node order.
- `func RTSPParts(d store.Obj) *Parts` - `{Base, Main, Sub}`; nil for custom/onvif/unknown brand.
- `func ChannelCount(d store.Obj) int` - channels for multi brands (min 1), else 1.
- `func URL(d store.Obj, channel int, kind string) (string, error)` - source URL ("main"/"sub"); error for unknown brand (Node threw).
- `func ViewSource(src string) string` - appends `#backchannel=0` to rtsp(s) URLs without `#`.
- `func TalkSources(d store.Obj, channel int) ([]string, error)` - go2rtc talk sources.
- `func Target(d store.Obj) *HostPort` - `{Host, Port}` for the reachability check; nil if a custom URL is unparsable.
- `func Normalize(input, prev store.Obj) (store.Obj, error)` - validate/clean user input; 400 `*httpx.Error`, Thai messages verbatim.
- `func PasswordOK(pw string) bool` - the 8-16 char letter+digit rule (app.js activate / camctl password; replaces the lookahead regex).
- types `BrandInfo`, `Parts`, `HostPort`.

## rtsp.go
- `func RTSPCheck(ctx, rtspURL string) CheckResult` - `{result,status?,codec?}`; results `ok|bad-password|not-found|unreachable|error`. Constants `ResultOK` etc.
- `func RTSPDetect(ctx, base, preferMain, preferSub string) DetectResult` - `{result,label,pathMain,pathSub,codecMain,codecSub}`; stops at first bad-password/unreachable.
- `var KnownPaths []KnownPath` - the 17 brand paths tried in order.
- `func ParseChallenges(headers [][2]string) []Challenge`, `func AuthHeader(ch Challenge, method, uri, user, pass string) string` - Digest/Basic (keys of headers must be lower-case).
- types `CheckResult`, `DetectResult`, `Challenge`, `KnownPath`.

## deviceinfo.go
- `func ReadInfo(ctx, d store.Obj, hint string) store.Obj` - identity + stream info (ISAPI, Dahua CGI, ONVIF); `{}` when nothing answered or the web login was refused. `fetchedAt` is ISO-8601 with ms.
- `func ReadInfoWith(ctx, d store.Obj, o ReadOptions) store.Obj` - same with explicit `HTTPPort/ONVIFPort/Hint`.
- `func ActivateHikvision(ctx, host, password string, port int) string` - `ok|already|unreachable|refused` (port 0 = 80).
- `func Request(ctx, host string, port int, method, path, user, pass, body string, headers map[string]string) HTTPResult` - HTTP with one Digest/Basic retry on 401.
- `func Soap(ctx, host string, port int, path, user, pass, inner string) SoapResult` - ONVIF call with WS-Security, clock-skew correction, anonymous-digest fallback and the 5-minute "refused login" pause (`Paused`).
- `func Envelope(user, pass, inner string, skew time.Duration) string`, `func Esc(s string) string`, `func Tag(xml, name string) string`.
- types `HTTPResult`, `SoapResult`, `ReadOptions`.

## camctl.go
- `func GetAll(ctx, d store.Obj) (*AllInfo, error)` - JSON `{streams[],streamsError,image,imageError,time,network,ptz,media2}`; error only if the service list fails.
- `func Act(ctx, d store.Obj, action string, b store.Obj) (store.Obj, error)` - `stream|image|time|reboot|ptz|h264|network|password`; returns `{changed,already}` for h264, nil otherwise; errors are `*CamError`.
- `func CreateFirstUser(ctx, host, password string) bool`.
- types `CamError`, `AllInfo`, `Stream`, `StreamOption`, `ImageInfo`, `TimeInfo`, `NetworkInfo`.

## discover.go
- `func Discover(ctx, cidr string) ([]store.Obj, error)` - same result objects as Node (`ip,brand,model,name,nvr,channels,serial,mac,firmware,activated,rtsp,onvif,onvifPort,otherSubnet,factoryIp,via`), sorted by IP; invalid cidr -> 400.
- `func LocalRanges() []LocalRange` (`{cidr,self}`), `func InLocalRange(ip string) (LocalRange, bool)` (helper for the `localRanges().some/find(hostsOf(...).includes(ip))` idiom), `func HostsOf(cidr string) []string` (nil = invalid; replaces JS null).
- `func DHIPSetIP(ctx, p SetIPParams) bool` - Dahua UDP set-IP (the JS `dhipSetIp({mac,ip,mask,gateway,user,password})`).
- `func DahuaHTTP(ctx, ip string, port int, timeout time.Duration) *DahuaInfo` - nil = not Dahua (port 0 = 80, timeout 0 = 1.5 s).
- types `LocalRange`, `SetIPParams`, `DahuaInfo`.

Platform socket options (reuse-addr, multicast interface, group join) live in sockopt_{windows,unix,other}.go.

## Deliberate deviations from Node
1. `Normalize`: JSON `null` for `pass` counts as "not sent" (Node stored the string "null").
2. `clockSkew`: a camera reply without a plausible Year (< 2000) is ignored (Node computed a bogus ~100 year skew from `Date.UTC(0,...)`); a failed lookup is not cached if the context was cancelled.
3. `guessBrand`: Node matched the `^`-anchored words (`^ds-`, `^ipc-`, `^rlc-`, ...) against `"name model"`, so they never matched. Go matches name, model and the joined text, and sends `IPC-HFW/HDW` to Dahua before Hikvision's `^ipc-`.
4. ONVIF/web port: Node always used port 80 for device/media SOAP and ISAPI; Go uses the saved port for `brand == "onvif"` devices (the form calls that field "ONVIF/HTTP port"), else 80. Ports advertised by GetServices XAddr are honoured as before.
5. `DetectResult`/`CheckResult` omit empty fields in JSON (Node left them undefined or ''), `DetectResult` returns `error` if the context is cancelled mid-scan.
6. Cancelled context: `RTSPCheck` returns `error` (never `bad-password`/`unreachable`), so a cancel can never be mistaken for a wrong password.
7. `text()` caps by Unicode characters, not UTF-16 units (identical for Thai/ASCII).
8. UDP read errors (Windows ICMP "connection reset") are ignored while listening instead of ending the socket.
9. Go sends no `User-Agent` on camera HTTP calls (as Node), and no `Accept-Encoding`; redirects are not followed.
