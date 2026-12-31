package console

import (
	"context"
	"strings"
	"testing"
	"time"
)

// RunRaw: 許可リストを通さず、複数パケットの応答を全部つなぎ、§ の書式コードも残す (Run は取る)。
func TestRconRunRaw(t *testing.T) {
	// 1 パケットの上限 (4096 バイト) を超える応答を、断片に分けて返す
	long := strings.Repeat("0123456789abcdef", 600) // 9600 バイト
	frags := []string{"§aPlugins (2): ", long[:4096], long[4096:8192], long[8192:] + "§r end\n"}
	f := &fakeRcon{password: "pw", replies: map[string][]string{"stop-not-allowed cmd": frags}}
	allow, err := NewAllow("")
	if err != nil {
		t.Fatal(err)
	}
	rc := &RconConsole{Addr: f.serve(t), Password: "pw", Allow: allow}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 許可リストの外のコマンドが送れる (Run は断る)
	if _, err := rc.Run(ctx, "stop-not-allowed cmd"); err == nil {
		t.Fatal("Run は許可リストで断るはず")
	}
	got, err := rc.RunRaw(ctx, "stop-not-allowed cmd")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(frags, "")
	if got != want {
		t.Fatalf("応答が逐語でない: len got=%d want=%d", len(got), len(want))
	}
	if !strings.Contains(got, "§a") || !strings.Contains(got, "§r end\n") {
		t.Fatal("書式コードや末尾の改行が消えた")
	}
	if len(f.got) != 1 || f.got[0] != "stop-not-allowed cmd" {
		t.Fatalf("server got %q", f.got)
	}
}

// 出力の無いコマンド (本文が空の返事) は、期限まで待たずに、空の応答として返す。
func TestRconRunRawEmptyReply(t *testing.T) {
	f := &fakeRcon{password: "pw", replies: map[string][]string{"whitelist reload": {""}}}
	rc := &RconConsole{Addr: f.serve(t), Password: "pw"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	got, err := rc.RunRaw(ctx, "whitelist reload")
	if err != nil || got != "" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("空の返事で期限まで待った: %s", d)
	}
}
