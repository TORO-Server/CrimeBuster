package console

import (
	"bytes"
	"context"
	"crime-buster/internal/config"
	"crime-buster/internal/domain"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Velocity のコンソールの中継 (POST {VELOCITY_CONSOLE_URL}/console)。
//
//	リクエスト: ヘッダー X-Console-Token、本文 {"command": "..."}
//	応答:       {"ok": true, "response": "..."} / 失敗は HTTP 200 のまま {"ok": false, "response": "(部分的な出力)", "error": "..."}
//
// RCON と同じく、送ってよい人かは呼ぶ側の認可が決める。ここには方針を持たない。
const maxVelocityReply = 8 << 20 // 応答の本文の上限 (RCON の応答全体の上限と同じ)

// VelocityConsole は Velocity のコンソールの中継へ、コマンドを送る。
type VelocityConsole struct {
	URL   string // 例: http://velocity:8080 (末尾の / は付けない)
	Token string // X-Console-Token の値
	HTTP  *http.Client
}

// NewVelocityConsole は、設定から VelocityConsole を作る。接続先かトークンが空なら nil (使わない)。
func NewVelocityConsole(cfg *config.Config) *VelocityConsole {
	u, t := strings.TrimRight(cfg.ConsoleConfig.VelocityConsoleURL, "/"), cfg.ConsoleConfig.VelocityConsoleToken
	if u == "" || t == "" {
		return nil
	}
	return &VelocityConsole{URL: u, Token: t}
}

// Run は cmd を送り、ok が true なら応答の response を、そのままの文字で返す。ok が false (または無い) なら、error と response を載せた ErrUnavailable。
// 待ちの長さは ctx で決める (呼ぶ側が期限を付ける)。転送の失敗と、中継が 2xx 以外を返したときは ErrUnavailable。
func (v *VelocityConsole) Run(ctx context.Context, cmd string) (string, error) {
	body, err := json.Marshal(map[string]string{"command": cmd})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.URL+"/console", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("%w: velocity console への依頼を作れません: %v", domain.ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Console-Token", v.Token)
	cl := v.HTTP
	if cl == nil {
		// 転送先を変えられても、トークンを別の場所へ送らない (リダイレクトは辿らず、2xx 以外として扱う)
		cl = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := cl.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: velocity console につなげません: %v", domain.ErrUnavailable, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxVelocityReply+1))
	if err != nil {
		return "", fmt.Errorf("%w: velocity console の応答を読めません: %v", domain.ErrUnavailable, err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", fmt.Errorf("%w: velocity console が %d を返しました: %s", domain.ErrUnavailable, res.StatusCode, domain.OneLine(string(raw), 200))
	}
	if len(raw) > maxVelocityReply {
		return "", fmt.Errorf("velocity console: 応答が長すぎます")
	}
	var out struct {
		OK       *bool   `json:"ok"`
		Response *string `json:"response"`
		Error    *string `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Response == nil {
		return "", fmt.Errorf("%w: velocity console の応答に response がありません", domain.ErrUnavailable)
	}
	// TORO-Proxy は、未知のコマンド・完了待ちの超過・実行の例外でも HTTP 200 で返し、失敗は ok:false で伝える。
	// ok は必ず付く契約なので、無い応答は壊れた応答として扱う。
	if out.OK == nil {
		return "", fmt.Errorf("%w: velocity console の応答に ok がありません", domain.ErrUnavailable)
	}
	if !*out.OK {
		msg := "velocity console: ok:false (error の記載なし)"
		if out.Error != nil && *out.Error != "" {
			msg = *out.Error
		}
		if *out.Response != "" {
			// 完了待ちの超過などで、集まった分だけの応答がある。失わないよう、error の次の行に続ける
			msg += "\n" + *out.Response
		}
		return "", fmt.Errorf("%w: %s", domain.ErrUnavailable, msg)
	}
	return *out.Response, nil
}
