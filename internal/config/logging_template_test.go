package config

import (
	"os"
	"testing"
)

// A new board's logs stop growing at a set size without the sysop doing
// anything. A config.json from before the setting keeps its single file.
func TestNewBoardLogsAreCapped(t *testing.T) {
	data, err := os.ReadFile("../../templates/configs/config.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseServerConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	want := LoggingConfig{Dir: DefaultLogDir, Level: DefaultLogLevel, Cache: true, Type: LogTypeSize, MaxFiles: 5, MaxSizeKB: 10240}
	if cfg.Logging != want {
		t.Errorf("new board logs with %+v, want %+v", cfg.Logging, want)
	}
	if cfg, err = ParseServerConfig([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if cfg.Logging.Type != LogTypeNone {
		t.Errorf("an existing board's log type became %d", cfg.Logging.Type)
	}
}
