# internal/media API

Package `media` (`giv/internal/media`). Port of server/recorder.js, events.js, go2rtc.js, warmer.js,
detect.js and detect-worker.js. Standard library only. All state is package-level and mutex-guarded.

Wiring in the API layer (mirrors Node `resync`):

```go
media.SyncStreams(desiredStreams)        // go2rtc.sync   (blocks until done)
media.SyncDetect(detectWanted)           // detect.sync   camera id -> "<cam>_sub"
media.SyncRecorders(recordWanted)        // recorder.sync
media.SyncWarmer(media.BASE, warmNames)  // warmer.sync
// every 30 s: media.Watchdog();  periodically: media.CleanupEvents(d, media.DefaultMaxThumbs); media.CleanupRecordings(d, reserveBytes)
// shutdown:  media.StopRecorders(); media.StopWarmer(); media.StopDetect()
```

## Common

| Identifier | Meaning |
|---|---|
| `func SetContext(ctx context.Context)` | Parent context of all ffmpeg/helper children started afterwards; when it ends they are killed. Default `context.Background()`. |
| `var CamRE *regexp.Regexp` | `^cam_[a-f0-9]{8}_\d{1,2}$` (Node `recorder.CAM_RE`). |
| `var RecDir, FFMPEG, RTSPBase string; var AllowRootDisk bool` | `GIV_REC_DIR` (default `./recordings`), `GIV_FFMPEG`, `GIV_RTSP_URL`, `GIV_REC_ALLOW_ROOT_DISK=1`. |
| `func FFmpegAvailable() bool` | `ffmpeg -version` once, cached (`recorder.ffmpegAvailable`). |

## Recorder (recorder.go)

| Identifier | Meaning |
|---|---|
| `const SegmentSec = 300`, `const DefaultReserveBytes int64 = 10<<30` | Segment length; default free-space reserve. |
| `type Segment struct{Name string "name"; Start, End, Size int64 "start","end","size"}` | One file overlapping a range. |
| `func Segments(cam string, fromMs, toMs int64) []Segment` | `recorder.segments`; never nil (JSON `[]`). |
| `func FilePath(cam, name string) string` | `recorder.filePath`; `""` instead of `null` when invalid (path-traversal guard). |
| `type RecWant struct{Src, Codec string}` | Wanted recorder (Node `{src, codec}`). |
| `func SyncRecorders(wanted map[string]RecWant)` | `recorder.sync`. Starts/stops/restarts ffmpeg jobs. |
| `func Watchdog()` | `recorder.watchdog` (kills a recorder that wrote nothing for 2 min). |
| `func CleanupRecordings(retentionDays float64, reserveBytesMin int64) int` | `recorder.cleanup`: retention, then overwrite-oldest when free < max(reserve, 5 % of disk). Returns files removed. |
| `type RecStatus struct{Dir, FFmpeg, Disk, Total, Free, RecordingBytes, SegmentSeconds, Recorders, Usage}` (JSON `dir ffmpeg disk total free recordingBytes segmentSeconds recorders usage`) | `recorder.status()` shape. `Disk` is `DiskCheck{ok, reason?}`, `Recorders` is `map[string]RecorderInfo{state,error,since}`, `Usage` is `map[string]CamUsage{bytes,files,oldest,newest}` (oldest/newest null when no files). |
| `func RecorderStatus() RecStatus` | `recorder.status`. |
| `func StopRecorders()` | `recorder.stopAll`; also waits (max 6 s) for the ffmpeg processes to exit. |
| `type DiskSpaceInfo struct{Total, Free int64}`; `func DiskSpace() DiskSpaceInfo` | `recorder.diskSpace`. |

## Events (events.go)

| Identifier | Meaning |
|---|---|
| `type Event struct{T int64 "t"; Labels []string "labels"; Counts map[string]int "counts"; Score int "score"; Boxes []EventBox "boxes"; Thumb string "thumb"}`, `type EventBox struct{L string "l"; B [4]float64 "b"}` | Event as written to disk. |
| `func AddEvent(cam string, ev Event) error` | `events.add` (dirs 0700, files 0600). Returns an error for an invalid camera id. |
| `func SearchEvents(cams []string, from, to int64, labels []string, limit int) []store.Obj` | `events.search`; newest first, limit default 500; each item is the stored JSON object plus `"cam"` (unknown fields preserved). The API layer adds `camera`. |
| `func ThumbPath(cam, name string) string` | `events.thumbPath`; `""` when invalid. |
| `func EventCamDir(cam string) string` | `events.camDir`. |
| `func CleanupEvents(retentionDays float64, maxThumbsPerCam int)`; `const DefaultMaxThumbs = 5000` | `events.cleanup`. |

## go2rtc (go2rtc.go)

| Identifier | Meaning |
|---|---|
| `var BASE string` | `GIV_GO2RTC_URL` or `http://127.0.0.1:11984` (no trailing slash). |
| `func Alive() bool` | `go2rtc.alive`. |
| `func SyncStreams(desired map[string][]string)` | `go2rtc.sync`: name -> one or several sources (a plain string source is a 1-element slice). Serialised; errors are logged. |

## Warmer (warmer.go)

| Identifier | Meaning |
|---|---|
| `func SyncWarmer(base string, names []string)` | `warmer.sync`. |
| `func StopWarmer()` | `warmer.stopAll`. |

## Detect (detect.go, aiclient.go, ../../ai/helper.js)

| Identifier | Meaning |
|---|---|
| `var AIDir string` | `GIV_AI_DIR`, else `<exe dir>/ai` if it exists, else `./ai`. |
| `type Object struct{Label string; Score float64; Box [4]float64}` | One detection (pixels of the model input). |
| `func ValidZone(z any) bool` | `detect.validZone`; accepts decoded JSON (`[]any`) or typed polygons. |
| `func ParseZone(z any) ([][2]float64, bool)` | Same check, returns the points. |
| `func SetZones(obj map[string]any)` | `detect.setZones`. Invalid zones ignored. |
| `func Keep(cam string, objects []Object, w, h int) []Object` | `detect.keep` (MIN_CONF 0.5, MAX_AREA 0.35, zone with feet point). |
| `func SetProfile(name string) string` | `detect.setProfile`; `""` or the Thai error. |
| `func SyncDetect(wanted map[string]string)` | `detect.sync`: camera id -> SD stream name. |
| `type LiveObject{L string "l"; S int "s"; B [4]float64 "b"}`, `type LiveMessage{Objects []LiveObject "objects"}` | What `Watch` pushes (JSON identical to Node's `{objects:[{l,s,b}]}`). |
| `func Watch(cam, src string, push func(any)) (stop func(), err string)` | `detect.watch`. On failure `stop` is nil and `err` holds the Thai reason (Node returned a string instead of a function). `push` receives a `LiveMessage`. `stop` is idempotent. |
| `type DetectStatus struct{...}` (JSON `profile size profiles installed ffmpeg error cameras running frames analysed events lastMs avgMs`); `func Status() DetectStatus` | `detect.status()`. `profiles` keeps the order fast, balanced, accurate, best. |
| `func StopDetect()` | `detect.stopAll`; asks the helper to finish and release the model, waits (max 12 s) for children. |

### AI helper protocol (ai/helper.js)

`node ai/helper.js --model F --size 416|640 --threads N --min-score S --ai-dir D` (also env
`GIV_HELPER_*`). stdout: `{"type":"ready"}` or `{"type":"failed","error":..}` then exit 1. Request on stdin: a line
`{"id":N,"len":BYTES}\n` plus BYTES raw BGR bytes; answer `{"type":"result","id":N,"objects":[{label,score,box}],"error"?}`.
Reads one request at a time and pauses stdin meanwhile (backpressure). stdin EOF: finish the running job, release the
session, exit 0.

## Deliberate deviations from Node

* Names are suffixed because everything lives in one package: `CleanupRecordings`/`CleanupEvents`, `RecorderStatus`/`Status`, `StopRecorders`/`StopDetect`/`StopWarmer`, `SyncX`.
* `FilePath`/`ThumbPath` return `""` (Node `null`); `Watch` returns `(stop, errString)`.
* Segment `end` is an integer millisecond (Node: float `mtimeMs`).
* Default `RecDir`/`AIDir` are relative to the executable/working directory, not the source tree.
* AI availability additionally needs node (`GIV_NODE`, `<ai>/../runtime/node/bin/node`, or PATH) and `helper.js` (`GIV_AI_HELPER`, `<AIDir>`, `<exe>/ai`, `./ai`). `installed` in `/api/ai` reflects that.
* Recorder: when ffmpeg cannot be started, the job goes to `error` and retries after 60 s (Node stayed `recording`). SIGTERM on Linux/macOS, `TerminateProcess` on Windows (Node `SIGTERM`), then kill after 4 s.
* Helper watchdog: if the helper does not answer within 60 s it is killed and restarted lazily; after an unexpected exit restarts are delayed 5 s. Node had neither (a hung worker blocked detection forever).
* `StopRecorders` and `StopDetect` wait for children; Node only signalled.
* Event search ignores events whose `labels` is not an array when filtering (Node threw a TypeError).
* Frames from before a profile switch are dropped instead of being sent to the new model.
