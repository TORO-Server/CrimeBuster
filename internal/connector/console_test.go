package connector

import (
	"crime-buster/internal/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// auditLines は audit.jsonl の全行。
func (e *connEnv) auditLines(t *testing.T) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, "audit.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l == "" {
			continue
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("audit の行が JSON でない: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func (e *connEnv) consoleAudit(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, m := range e.auditLines(t) {
		if m["path"] == "/v1/console" {
			out = append(out, m)
		}
	}
	return out
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("JSON でない: %s", b)
	}
	return m
}

// 検証: command が空 (空白だけを含む)・target が不明・本文が空 → 400。送らず、監査には残る。
func TestConsoleValidation(t *testing.T) {
	e := newConnEnv(t, config.ModeReview)
	cases := []struct{ name, body string }{
		{"empty command", `{"target":"paper","command":""}`},
		{"blank command", `{"target":"paper","command":"  \t\n"}`},
		{"missing command", `{"target":"velocity"}`},
		{"unknown target", `{"target":"bungee","command":"list"}`},
		{"missing target", `{"command":"list"}`},
		{"empty body", ``},
		{"not json", `{"target":`},
	}
	for _, c := range cases {
		if code, b := e.do(t, "POST", "/v1/console", c.body); code != 400 {
			t.Errorf("%s: %d %s, want 400", c.name, code, b)
		}
	}
	if n := len(e.con.RawSent()) + len(e.con.Sent()); n != 0 {
		t.Fatalf("検証に失敗したのに、コンソールへ送った: %v %v", e.con.RawSent(), e.con.Sent())
	}
	// 認証のあとの失敗は、すべて監査に残る (本文が JSON でないものも)
	lines := e.consoleAudit(t)
	if len(lines) != len(cases) {
		t.Fatalf("監査 %d 行, want %d", len(lines), len(cases))
	}
	for i, m := range lines {
		if m["status"] != float64(400) || m["outcome"] != "error" || m["actor_id"] != "42" || m["actor_name"] != "admin1" || m["error"] == nil {
			t.Errorf("case %d: %v", i, m)
		}
	}
	// 検証前の項目も残る (不明な target と、そのときのコマンド)
	if m := lines[3]; m["target"] != "bungee" || m["command"] != "list" {
		t.Errorf("unknown target の記録: %v", m)
	}
}

// 認証・認可を通らない呼び出しは、コンソールへ届かない。
func TestConsoleRequiresAdmin(t *testing.T) {
	e := newConnEnv(t, config.ModeReview)
	for tok, want := range map[string]int{"": 401, tokExpired: 401, tokMod: 403, tokStale: 503, tokOAuthRead: 403, tokModMCP: 403} {
		req, _ := http.NewRequest("POST", e.srv.URL+"/v1/console", strings.NewReader(`{"target":"paper","command":"stop"}`))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("token %q: %d, want %d", tok, res.StatusCode, want)
		}
	}
	if len(e.con.RawSent()) != 0 {
		t.Fatalf("認可の外から届いた: %v", e.con.RawSent())
	}
}

// 操作を受けないモード (observe) では送らない。
func TestConsoleRefusedInObserveMode(t *testing.T) {
	e := newConnEnv(t, config.ModeObserve)
	if code, b := e.do(t, "POST", "/v1/console", `{"target":"paper","command":"list"}`); code != 403 {
		t.Fatalf("%d %s, want 403", code, b)
	}
	if len(e.con.RawSent()) != 0 {
		t.Fatal("送ってはいけない")
	}
	if lines := e.consoleAudit(t); len(lines) != 1 || lines[0]["outcome"] != "error" {
		t.Fatalf("audit: %v", lines)
	}
}

// Paper: 許可リストを通さず、応答を逐語で (§ も改行も) 返し、全文を監査に残す。
func TestConsolePaperVerbatimAndAudit(t *testing.T) {
	e := newConnEnv(t, config.ModeReview)
	e.con.Reply = map[string][]string{"say": {"§aこんにちは <b>&", "  2 行目  "}}
	// 200 文字を超え、引用符・改行・非 ASCII・先頭の空白を含むコマンド (そのまま届き、そのまま残る)
	cmd := "say  \"quoted\" \\ back\nline2 日本語 " + strings.Repeat("x", 300)
	b, _ := json.Marshal(map[string]string{"target": "paper", "command": cmd})
	code, body := e.do(t, "POST", "/v1/console", string(b))
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	got := decode(t, body)
	if got["ok"] != true || got["target"] != "paper" || got["response"] != "§aこんにちは <b>&\n  2 行目  " {
		t.Fatalf("応答: %v", got)
	}
	if sent := e.con.RawSent(); len(sent) != 1 || sent[0] != cmd {
		t.Fatalf("コンソールへ届いたもの: %q", sent)
	}
	if len(e.con.Sent()) != 0 {
		t.Fatal("許可リストを通る経路 (Run) を使った")
	}

	lines := e.consoleAudit(t)
	if len(lines) != 1 {
		t.Fatalf("audit: %v", lines)
	}
	m := lines[0]
	if m["command"] != cmd || m["target"] != "paper" || m["outcome"] != "ok" || m["status"] != float64(200) ||
		m["actor_id"] != "42" || m["actor_name"] != "admin1" || m["method"] != "POST" || m["error"] != nil {
		t.Fatalf("audit: %v", m)
	}
	if ts, _ := m["t"].(float64); ts < 1e9 {
		t.Fatalf("時刻が無い: %v", m["t"])
	}
	if !strings.Contains(m["user"].(string), "admin1") || !strings.Contains(m["user"].(string), "42") {
		t.Fatalf("user: %v", m["user"])
	}
	if _, has := m["response"]; has {
		t.Fatalf("応答は監査に入れない: %v", m)
	}
}

// Paper の失敗 (コンソールの転送の失敗) は 503 で、失敗として全文が残る。
func TestConsolePaperFailureAudited(t *testing.T) {
	e := newConnEnv(t, config.ModeReview)
	e.con.Err = errTest
	code, body := e.do(t, "POST", "/v1/console", `{"target":"paper","command":"save-all flush"}`)
	if code != 500 {
		t.Fatalf("%d %s", code, body)
	}
	lines := e.consoleAudit(t)
	if len(lines) != 1 || lines[0]["command"] != "save-all flush" || lines[0]["outcome"] != "error" || lines[0]["status"] != float64(500) {
		t.Fatalf("audit: %v", lines)
	}
}

type testErr string

func (e testErr) Error() string { return string(e) }

const errTest = testErr("rcon down (test)")

// Velocity: 中継へ token ヘッダーつきで送り、response をそのまま返す。上流の失敗は 503 に写る。
func TestConsoleVelocityRelay(t *testing.T) {
	var gotTok, gotPath string
	var gotBody map[string]string
	status := http.StatusOK
	reply := `{"ok":true,"response":"§6[proxy] 2 players\n"}`
	vel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTok, gotPath = r.Header.Get("X-Console-Token"), r.URL.Path
		gotBody = nil
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer vel.Close()
	e := newConnEnvCfg(t, config.ModeReview, nil, func(c *config.Config) {
		c.ConsoleConfig.VelocityConsoleURL, c.ConsoleConfig.VelocityConsoleToken = vel.URL, "dummy-velocity-token"
	})

	code, body := e.do(t, "POST", "/v1/console", `{"target":"velocity","command":"glist all"}`)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	got := decode(t, body)
	if got["ok"] != true || got["target"] != "velocity" || got["response"] != "§6[proxy] 2 players\n" {
		t.Fatalf("応答: %v", got)
	}
	if gotPath != "/console" || gotTok != "dummy-velocity-token" || gotBody["command"] != "glist all" {
		t.Fatalf("path=%q token=%q body=%v", gotPath, gotTok, gotBody)
	}
	if len(e.con.RawSent()) != 0 {
		t.Fatal("velocity の呼び出しが Paper へ届いた")
	}

	// 上流の失敗 → 503、失敗として残る
	status, reply = http.StatusInternalServerError, `{"error":"boom"}`
	code, body = e.do(t, "POST", "/v1/console", `{"target":"velocity","command":"end"}`)
	if code != 503 || !strings.Contains(string(body), "500") {
		t.Fatalf("upstream error: %d %s", code, body)
	}
	if strings.Contains(string(body), "dummy-velocity-token") {
		t.Fatal("トークンが応答に出た")
	}

	lines := e.consoleAudit(t)
	if len(lines) != 2 {
		t.Fatalf("audit: %v", lines)
	}
	if m := lines[0]; m["target"] != "velocity" || m["command"] != "glist all" || m["outcome"] != "ok" {
		t.Errorf("audit[0]: %v", m)
	}
	if m := lines[1]; m["target"] != "velocity" || m["command"] != "end" || m["outcome"] != "error" || m["status"] != float64(503) {
		t.Errorf("audit[1]: %v", m)
	}
	raw, _ := os.ReadFile(filepath.Join(e.dir, "audit.jsonl"))
	if strings.Contains(string(raw), "dummy-velocity-token") {
		t.Fatal("トークンが監査に残った")
	}
}

// Velocity の設定が無ければ、分かりやすい 503。記録は残る。
func TestConsoleVelocityNotConfigured(t *testing.T) {
	e := newConnEnv(t, config.ModeReview)
	code, body := e.do(t, "POST", "/v1/console", `{"target":"velocity","command":"glist"}`)
	if code != 503 || !strings.Contains(string(body), "velocity console not configured") {
		t.Fatalf("%d %s", code, body)
	}
	lines := e.consoleAudit(t)
	if len(lines) != 1 || lines[0]["command"] != "glist" || lines[0]["outcome"] != "error" || lines[0]["status"] != float64(503) {
		t.Fatalf("audit: %v", lines)
	}
}

// Velocity の中継が HTTP 200 + ok:false を返したら、成功にせず 503、監査も outcome=error で全文つき。
func TestConsoleVelocityUpstreamNotOk(t *testing.T) {
	reply := ""
	vel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(reply))
	}))
	defer vel.Close()
	e := newConnEnvCfg(t, config.ModeReview, nil, func(c *config.Config) {
		c.ConsoleConfig.VelocityConsoleURL, c.ConsoleConfig.VelocityConsoleToken = vel.URL, "dummy-velocity-token"
	})
	cmds := []string{"this-command-does-not-exist", "slow-command --with args"}
	replies := []string{
		`{"ok":false,"response":"","error":"unknown command"}`,
		`{"ok":false,"response":"partial","error":"command did not complete within 5.0 s"}`,
	}
	wants := []string{"unknown command", "command did not complete within 5.0 s"}
	for i := range cmds {
		reply = replies[i]
		code, body := e.do(t, "POST", "/v1/console", `{"target":"velocity","command":"`+cmds[i]+`"}`)
		if code == 200 || code != 503 || !strings.Contains(string(body), wants[i]) {
			t.Fatalf("%d: %d %s", i, code, body)
		}
		if strings.Contains(string(body), `"ok":true`) || strings.Contains(string(body), "dummy-velocity-token") {
			t.Fatalf("%d: %s", i, body)
		}
	}
	lines := e.consoleAudit(t)
	if len(lines) != 2 {
		t.Fatalf("audit: %v", lines)
	}
	for i, m := range lines {
		if m["target"] != "velocity" || m["command"] != cmds[i] || m["outcome"] != "error" || m["status"] != float64(503) {
			t.Errorf("audit[%d]: %v", i, m)
		}
	}
}
