package config

import (
	"crime-buster/internal/testutil"
	"path/filepath"
	"strings"
	"testing"
)

// Velocity のコンソールの設定: 接続先は環境変数、トークンは RCON_PASSWORD と同じく _FILE でも読める。
func TestLoadConfigVelocityConsole(t *testing.T) {
	clearConfigEnv(t)
	c, err := LoadConfig()
	if err != nil || c.ConsoleConfig.VelocityConsoleURL != "" || c.ConsoleConfig.VelocityConsoleToken != "" {
		t.Fatalf("既定は未設定: %+v %v", c.ConsoleConfig, err)
	}

	t.Setenv("VELOCITY_CONSOLE_URL", "http://velocity.example.test:8080/")
	t.Setenv("VELOCITY_CONSOLE_TOKEN", "dummy-token-env")
	c, err = LoadConfig()
	if err != nil || c.ConsoleConfig.VelocityConsoleURL != "http://velocity.example.test:8080" || c.ConsoleConfig.VelocityConsoleToken != "dummy-token-env" {
		t.Fatalf("env: %+v %v", c.ConsoleConfig, err)
	}

	p := filepath.Join(t.TempDir(), "vtoken")
	if err := testutil.WriteFile(p, "dummy-token-file\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VELOCITY_CONSOLE_TOKEN_FILE", p)
	c, err = LoadConfig()
	if err != nil || c.ConsoleConfig.VelocityConsoleToken != "dummy-token-file" {
		t.Fatalf("file: %+v %v", c.ConsoleConfig, err)
	}
}

func TestValidateVelocityConsole(t *testing.T) {
	c := validConfig(ModeReview)
	c.ConsoleConfig.VelocityConsoleURL, c.ConsoleConfig.VelocityConsoleToken = "http://velocity.example.test:8080", "dummy"
	if err := c.Validate(); err != nil {
		t.Fatalf("揃っていれば通る: %v", err)
	}
	c.ConsoleConfig.VelocityConsoleToken = ""
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "VELOCITY_CONSOLE_TOKEN") {
		t.Fatalf("URL だけは止める: %v", err)
	}
	c.ConsoleConfig.VelocityConsoleURL, c.ConsoleConfig.VelocityConsoleToken = "", "dummy"
	if err := c.Validate(); err == nil {
		t.Fatal("トークンだけは止める")
	}
	c.ConsoleConfig.VelocityConsoleURL = "velocity.example.test:8080"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "VELOCITY_CONSOLE_URL") {
		t.Fatalf("スキームの無い URL は止める: %v", err)
	}
}
