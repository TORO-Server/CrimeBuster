package console

import (
	"context"
	"crime-buster/internal/config"
	"crime-buster/internal/domain"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewVelocityConsoleNeedsBoth(t *testing.T) {
	mk := func(u, tok string) *config.Config {
		return &config.Config{ConsoleConfig: config.ConsoleConfig{VelocityConsoleURL: u, VelocityConsoleToken: tok}}
	}
	if NewVelocityConsole(mk("", "")) != nil || NewVelocityConsole(mk("http://v.example.test", "")) != nil || NewVelocityConsole(mk("", "dummy")) != nil {
		t.Fatal("片方でも空なら使わない (nil)")
	}
	if v := NewVelocityConsole(mk("http://v.example.test/", "dummy")); v == nil || v.URL != "http://v.example.test" {
		t.Fatalf("%+v", v)
	}
}

func TestVelocityRun(t *testing.T) {
	var gotPath, gotTok, gotCT string
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotTok, gotCT = r.URL.Path, r.Header.Get("X-Console-Token"), r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "response": "§6line1\n<b>&line2</b>  \n"})
	}))
	defer srv.Close()
	v := &VelocityConsole{URL: srv.URL, Token: "dummy-token"}
	got, err := v.Run(context.Background(), "glist all")
	if err != nil {
		t.Fatal(err)
	}
	if got != "§6line1\n<b>&line2</b>  \n" {
		t.Fatalf("応答が逐語でない: %q", got)
	}
	if gotPath != "/console" || gotTok != "dummy-token" || gotCT != "application/json" || gotBody["command"] != "glist all" {
		t.Fatalf("path=%q token=%q ct=%q body=%v", gotPath, gotTok, gotCT, gotBody)
	}
}

func TestVelocityRunErrors(t *testing.T) {
	status := http.StatusOK
	body := `{"ok":true,"response":"x"}`
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/elsewhere" {
			t.Error("リダイレクトを辿った")
		}
		if status == http.StatusFound {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	v := &VelocityConsole{URL: srv.URL, Token: "dummy"}
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"401":        {http.StatusUnauthorized, `{"error":"bad token"}`},
		"500":        {http.StatusInternalServerError, `oops`},
		"redirect":   {http.StatusFound, ``},
		"not json":   {http.StatusOK, `not json`},
		"no field":   {http.StatusOK, `{"other":"x"}`},
		"null field": {http.StatusOK, `{"ok":true,"response":null}`},
		"no ok":      {http.StatusOK, `{"response":"x"}`},
	} {
		status, body = c.status, c.body
		if _, err := v.Run(context.Background(), "x"); !errors.Is(err, domain.ErrUnavailable) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	// 空文字の response は正しい応答 (出力の無いコマンド)
	status, body = http.StatusOK, `{"ok":true,"response":""}`
	if got, err := v.Run(context.Background(), "x"); err != nil || got != "" {
		t.Errorf("empty: %q %v", got, err)
	}
	// つながらない
	srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := v.Run(ctx, "x"); !errors.Is(err, domain.ErrUnavailable) {
		t.Errorf("unreachable: %v", err)
	}
}

// TORO-Proxy は失敗を HTTP 200 + ok:false で返す。error を落とさず、部分的な応答も残す。
func TestVelocityRunOkFalse(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	v := &VelocityConsole{URL: srv.URL, Token: "dummy"}

	// (a) 未知のコマンド: 応答は空
	body = `{"ok":false,"response":"","error":"unknown command"}`
	got, err := v.Run(context.Background(), "nope")
	if err == nil || !errors.Is(err, domain.ErrUnavailable) || !strings.Contains(err.Error(), "unknown command") || got != "" {
		t.Fatalf("a: %q %v", got, err)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Errorf("a: 応答が空なら改行を足さない: %q", err)
	}

	// (b) 完了待ちの超過: 部分的な応答が error の次の行に残る
	body = `{"ok":false,"response":"partial line1\nline2","error":"command did not complete within 5.0 s"}`
	_, err = v.Run(context.Background(), "slow")
	if err == nil || !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("b: %v", err)
	}
	if !strings.Contains(err.Error(), "command did not complete within 5.0 s\npartial line1\nline2") {
		t.Errorf("b: error と応答が並んでいない: %q", err)
	}

	// error が無い / 空の ok:false でも、失敗として返す
	for _, b := range []string{`{"ok":false,"response":""}`, `{"ok":false,"response":"","error":""}`} {
		body = b
		if _, err := v.Run(context.Background(), "x"); err == nil || !errors.Is(err, domain.ErrUnavailable) {
			t.Errorf("%s: %v", b, err)
		}
	}
}
