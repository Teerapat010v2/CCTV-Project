package server

// Instant alerts: when the AI finds something new, send it to Telegram (with the snapshot) and/or
// LINE (text only: LINE needs a public image URL and this server sits on a LAN).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"giv/internal/media"
	"giv/internal/store"
)

var (
	telegramAPI = "https://api.telegram.org"
	lineAPI     = "https://api.line.me"

	notifyMu   sync.Mutex
	notifyLast = map[string]int64{} // camera -> time (ms) of the last alert, for the cool-down
)

var (
	telegramChatRE = regexp.MustCompile(`^(-?\d{1,20}|@\w{3,64})$`)
	lineToRE       = regexp.MustCompile(`^[UCR][0-9a-f]{32}$`)
)

const defaultNotifyLabels = "person"

// Thai names for what the detector reports (COCO class names); anything else is shown as it is.
var labelThai = map[string]string{
	"person": "คน", "bicycle": "จักรยาน", "car": "รถยนต์", "motorcycle": "มอเตอร์ไซค์", "bus": "รถบัส",
	"truck": "รถบรรทุก", "bird": "นก", "cat": "แมว", "dog": "สุนัข", "horse": "ม้า", "cow": "วัว",
	"fire": "ไฟไหม้", "smoke": "ควัน", "crash": "รถชน",
	"backpack": "กระเป๋าเป้", "handbag": "กระเป๋าถือ", "suitcase": "กระเป๋าเดินทาง",
}

type notifyCfg struct {
	telegramToken, telegramChat string
	lineToken, lineTo           string
	labels                      map[string]bool
	labelText                   string
	cooldown                    time.Duration
	health                      bool // also tell when a camera or the recording stops
}

func (c notifyCfg) telegramOn() bool { return c.telegramToken != "" && c.telegramChat != "" }
func (c notifyCfg) lineOn() bool     { return c.lineToken != "" && c.lineTo != "" }

func loadNotify() notifyCfg {
	n, _ := store.Settings()["notify"].(map[string]any)
	c := notifyCfg{
		telegramToken: store.Str(n, "telegramToken"), telegramChat: store.Str(n, "telegramChat"),
		lineToken: store.Str(n, "lineToken"), lineTo: store.Str(n, "lineTo"),
		labelText: store.Str(n, "labels"), cooldown: 60 * time.Second,
		health: n["health"] != false,
	}
	if c.labelText == "" {
		c.labelText = defaultNotifyLabels
	}
	c.labels = map[string]bool{}
	for _, l := range strings.Split(c.labelText, ",") {
		if l = strings.ToLower(strings.TrimSpace(l)); l != "" {
			c.labels[l] = true
		}
	}
	if s := store.Num(n, "cooldown"); s >= 5 {
		c.cooldown = time.Duration(s) * time.Second
	}
	return c
}

// notifyEvent is called for every stored AI event. It returns at once; sending happens in a goroutine.
func (s *Server) notifyEvent(camID string, ev media.Event) {
	c := loadNotify()
	if !c.telegramOn() && !c.lineOn() {
		return
	}
	incident := len(ev.Labels) == 1 && slices.Contains(media.IncidentLabels, ev.Labels[0])
	var hit []string
	for _, l := range ev.Labels {
		if c.labels[l] || incident { // incidents have their own on/off choice
			hit = append(hit, l)
		}
	}
	if len(hit) == 0 {
		return
	}
	notifyMu.Lock()
	// a passing car must not hold back a fire alarm
	if last, ok := notifyLast[camID]; !incident && ok && ev.T-last < c.cooldown.Milliseconds() {
		notifyMu.Unlock()
		return
	}
	notifyLast[camID] = ev.T
	notifyMu.Unlock()
	text := alertText(s.cameraName(camID), ev, hit)
	if incident {
		text = incidentText(s.cameraName(camID), ev)
	}
	go func() {
		var photo string
		if c.telegramOn() {
			photo = waitForThumb(camID, ev.Thumb)
		}
		deliver(s.ctx, text, photo, incident)
	}()
}

// incidentText says "may": the AI can be wrong, so a person has to look.
func incidentText(camera string, ev media.Event) string {
	return fmt.Sprintf("🚨 %s\nอาจเกิดเหตุ: %s\n%s\nโปรดเปิดดูกล้องเพื่อยืนยัน", camera, labelThai[ev.Labels[0]],
		time.UnixMilli(ev.T).Format("02/01/2006 15:04:05"))
}

func alertText(camera string, ev media.Event, hit []string) string {
	var parts []string
	for _, l := range hit {
		name := labelThai[l]
		if name == "" {
			name = l
		}
		parts = append(parts, fmt.Sprintf("%s ×%d", name, max(ev.Counts[l], 1)))
	}
	return fmt.Sprintf("🔔 %s\nพบ %s (%d%%)\n%s", camera, strings.Join(parts, ", "), ev.Score,
		time.UnixMilli(ev.T).Format("02/01/2006 15:04:05"))
}

// waitForThumb: ffmpeg writes the snapshot a moment after the event; give it a few seconds.
func waitForThumb(camID, name string) string {
	p := media.ThumbPath(camID, name)
	for i := 0; p != "" && i < 20; i++ {
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
		time.Sleep(500 * time.Millisecond)
	}
	return ""
}

// sendAlert sends to every configured channel and returns channel -> error (nil = sent).
func sendAlert(ctx context.Context, c notifyCfg, text, photo string) map[string]error {
	res := map[string]error{}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if c.telegramOn() {
		res["telegram"] = sendTelegram(ctx, c, text, photo)
	}
	if c.lineOn() {
		res["line"] = sendLine(ctx, c, text)
	}
	return res
}

func doNotify(req *http.Request) error {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect: %w", stripURL(err))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode/100 != 2 {
		return &notifyHTTPError{resp.StatusCode, strings.TrimSpace(string(b))}
	}
	return nil
}

// notifyHTTPError: the service was reached and said no.
type notifyHTTPError struct {
	code int
	body string
}

func (e *notifyHTTPError) Error() string { return fmt.Sprintf("HTTP %d %s", e.code, e.body) }

// stripURL: a Telegram request URL contains the bot token, so keep it out of logs and replies.
func stripURL(err error) error {
	if ue, ok := err.(interface{ Unwrap() error }); ok && ue.Unwrap() != nil {
		return ue.Unwrap()
	}
	return err
}

func sendTelegram(ctx context.Context, c notifyCfg, text, photo string) error {
	base := telegramAPI + "/bot" + c.telegramToken
	if photo != "" {
		if data, err := os.ReadFile(photo); err == nil {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			_ = w.WriteField("chat_id", c.telegramChat)
			_ = w.WriteField("caption", text)
			fw, _ := w.CreateFormFile("photo", "event.jpg")
			_, _ = fw.Write(data)
			_ = w.Close()
			req, _ := http.NewRequestWithContext(ctx, "POST", base+"/sendPhoto", &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			err := doNotify(req)
			var he *notifyHTTPError
			if !errors.As(err, &he) || he.code == 429 {
				return err
			}
			// the picture was refused: the words still matter
		}
	}
	b, _ := json.Marshal(map[string]string{"chat_id": c.telegramChat, "text": text})
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/sendMessage", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return doNotify(req)
}

func sendLine(ctx context.Context, c notifyCfg, text string) error {
	b, _ := json.Marshal(map[string]any{"to": c.lineTo, "messages": []map[string]string{{"type": "text", "text": text}}})
	req, _ := http.NewRequestWithContext(ctx, "POST", lineAPI+"/v2/bot/message/push", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.lineToken)
	return doNotify(req)
}

// ---------------------------------------------------------------- API (admin only)

func (s *Server) notifyAPI(w http.ResponseWriter, r *http.Request, p string, who store.Obj) error {
	switch {
	case p == "/api/notify" && r.Method == "GET":
	case p == "/api/notify" && r.Method == "PUT":
		b, err := readJSON(r)
		if err != nil {
			return err
		}
		n, _ := store.Settings()["notify"].(map[string]any)
		cur := map[string]any{}
		for k, v := range n {
			cur[k] = v
		}
		// the secrets are never sent back to the page: an empty token keeps the saved one
		for _, k := range []string{"telegramToken", "lineToken"} {
			if v, ok := b[k]; ok {
				if t := strings.TrimSpace(jsString(v)); t != "" {
					if len(t) > 200 || strings.ContainsAny(t, " \r\n/") {
						return fail(400, "โทเค็นไม่ถูกต้อง")
					}
					cur[k] = t
				}
			}
		}
		if v, ok := b["telegramChat"]; ok {
			t := strings.TrimSpace(jsString(v))
			if t != "" && !telegramChatRE.MatchString(t) {
				return fail(400, "Chat ID ของ Telegram ต้องเป็นตัวเลข (หรือ @ชื่อช่อง)")
			}
			cur["telegramChat"] = t
		}
		if v, ok := b["lineTo"]; ok {
			t := strings.TrimSpace(jsString(v))
			if t != "" && !lineToRE.MatchString(t) {
				return fail(400, "LINE user/group ID ต้องขึ้นต้นด้วย U, C หรือ R ตามด้วยอักขระ 32 ตัว")
			}
			cur["lineTo"] = t
		}
		if v, ok := b["labels"]; ok {
			cur["labels"] = truncRunes(strings.ToLower(strings.TrimSpace(jsString(v))), 200)
		}
		if v, ok := b["health"]; ok {
			cur["health"] = v == true
		}
		if v, ok := b["cooldown"]; ok {
			sec, err := strconv.Atoi(strings.TrimSpace(jsString(v)))
			if err != nil || sec < 5 || sec > 3600 {
				return fail(400, "ช่วงห่างระหว่างการแจ้งเตือนต้องอยู่ระหว่าง 5 ถึง 3600 วินาที")
			}
			cur["cooldown"] = float64(sec)
		}
		store.SetSettings(store.Obj{"notify": cur})
		s.audit("settings", who, store.Obj{"action": "notify"})
	case p == "/api/notify/test" && r.Method == "POST":
		c := loadNotify()
		if !c.telegramOn() && !c.lineOn() {
			return fail(400, "ยังไม่ได้ตั้งค่าช่องทางแจ้งเตือน")
		}
		out := store.Obj{}
		for ch, err := range sendAlert(r.Context(), c, "✅ ทดสอบการแจ้งเตือนจาก GuruView", "") {
			if err != nil {
				out[ch] = err.Error()
			} else {
				out[ch] = "ok"
			}
		}
		send(w, 200, out)
		return nil
	default:
		return fail(405, "Method Not Allowed")
	}
	c := loadNotify()
	send(w, 200, store.Obj{
		"telegram": c.telegramOn(), "telegramChat": c.telegramChat, "hasTelegramToken": c.telegramToken != "",
		"line": c.lineOn(), "lineTo": c.lineTo, "hasLineToken": c.lineToken != "",
		"labels": c.labelText, "cooldown": int(c.cooldown / time.Second), "health": c.health,
	})
	return nil
}
