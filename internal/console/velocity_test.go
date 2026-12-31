package console

import (
	"context"
	"crime-buster/internal/config"
	"crime-buster/internal/domain"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
		_ = json.NewEncoder(w).Encode(map[string]any{"response": "§6line1\n<b>&line2</b>  \n"})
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
	body := `{"response":"x"}`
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
		"null field": {http.StatusOK, `{"response":null}`},
	} {
		status, body = c.status, c.body
		if _, err := v.Run(context.Background(), "x"); !errors.Is(err, domain.ErrUnavailable) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	// 空文字の response は正しい応答 (出力の無いコマンド)
	status, body = http.StatusOK, `{"response":""}`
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
