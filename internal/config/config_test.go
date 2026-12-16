package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clearEnv empties every env var the options read, so the host environment
// cannot leak into a case.
func clearEnv(t *testing.T) {
	t.Helper()

	t.Setenv(DataDir, "")
	t.Setenv(Tick, "")
	t.Setenv(LogLevel, "")
}

func TestNewWithoutOptions(t *testing.T) {
	clearEnv(t)

	cfg, err := New()
	require.NoError(t, err)
	assert.Equal(t, &Config{}, cfg)
}

func TestWithDataDir(t *testing.T) {
	clearEnv(t)

	base, err := os.UserConfigDir()
	require.NoError(t, err)

	wd, err := os.Getwd()
	require.NoError(t, err)

	abs := filepath.Join(t.TempDir(), "data")

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "default", value: "", want: filepath.Join(base, "msct")},
		{name: "absolute", value: abs, want: abs},
		{name: "cleaned", value: abs + string(filepath.Separator) + "." + string(filepath.Separator), want: abs},
		{name: "relative", value: "data", want: filepath.Join(wd, "data")},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(DataDir, tt.value)

			cfg, err := New(WithDataDir())
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.DataDir)
			assert.True(t, filepath.IsAbs(cfg.DataDir))

			_, statErr := os.Stat(abs)
			assert.True(t, os.IsNotExist(statErr), "New must not create the data directory")
		})
	}
}

func TestWithDataDirNoConfigDir(t *testing.T) {
	clearEnv(t)

	// os.UserConfigDir reads HOME on macOS, XDG_CONFIG_HOME then HOME on
	// Linux and AppData on Windows; with all of them empty it cannot name a
	// directory.
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")

	_, err := New(WithDataDir())
	require.Error(t, err)

	var noDir *ErrNoConfigDir
	require.ErrorAs(t, err, &noDir)
	assert.Contains(t, err.Error(), "no user config directory (set "+DataDir+")")
	assert.NotNil(t, errors.Unwrap(err))

	// An absolute path on every system.
	dir := filepath.Join(t.TempDir(), "msct-data")
	t.Setenv(DataDir, dir)

	cfg, err := New(WithDataDir())
	require.NoError(t, err)
	assert.Equal(t, dir, cfg.DataDir)
}

func TestWithTick(t *testing.T) {
	clearEnv(t)

	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr string
	}{
		{name: "default", value: "", want: DefaultTick},
		{name: "milliseconds", value: "750ms", want: 750 * time.Millisecond},
		{name: "seconds", value: "2s", want: 2 * time.Second},
		{name: "invalid", value: "soon", wantErr: "invalid value for env var " + Tick},
		{name: "bare number", value: "1500", wantErr: "invalid value for env var " + Tick},
		{name: "zero", value: "0s", wantErr: "env var " + Tick + " must be greater than zero"},
		{name: "negative", value: "-1s", wantErr: "env var " + Tick + " must be greater than zero"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(Tick, tt.value)

			cfg, err := New(WithTick())
			if len(tt.wantErr) > 0 {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, cfg)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.Tick)
		})
	}
}

func TestDefaultTick(t *testing.T) {
	assert.Equal(t, 1500*time.Millisecond, DefaultTick)
}

func TestWithLogLevel(t *testing.T) {
	clearEnv(t)

	tests := []struct {
		name    string
		value   string
		want    slog.Level
		wantErr string
	}{
		{name: "default", value: "", want: slog.LevelInfo},
		{name: "debug", value: "debug", want: slog.LevelDebug},
		{name: "info", value: "info", want: slog.LevelInfo},
		{name: "warn", value: "warn", want: slog.LevelWarn},
		{name: "error", value: "error", want: slog.LevelError},
		{name: "upper case", value: "DEBUG", want: slog.LevelDebug},
		{name: "offset", value: "info+2", want: slog.LevelInfo + 2},
		{name: "unknown", value: "loud", wantErr: "invalid value for env var " + LogLevel},
		{name: "warning", value: "warning", wantErr: "invalid value for env var " + LogLevel},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(LogLevel, tt.value)

			cfg, err := New(WithLogLevel())
			if len(tt.wantErr) > 0 {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, cfg)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.LogLevel)
		})
	}
}

func TestApplyStopsAtFirstError(t *testing.T) {
	clearEnv(t)
	t.Setenv(Tick, "soon")
	t.Setenv(LogLevel, "debug")

	cfg := &Config{}

	err := cfg.Apply(WithTick(), WithLogLevel())
	require.Error(t, err)
	assert.Equal(t, slog.LevelInfo, cfg.LogLevel, "the option after the failing one must not run")
}

func TestAllOptions(t *testing.T) {
	clearEnv(t)

	dir := t.TempDir()

	t.Setenv(DataDir, dir)
	t.Setenv(Tick, "3s")
	t.Setenv(LogLevel, "warn")

	cfg, err := New(WithDataDir(), WithTick(), WithLogLevel())
	require.NoError(t, err)
	assert.Equal(t, &Config{DataDir: dir, Tick: 3 * time.Second, LogLevel: slog.LevelWarn}, cfg)
}

func TestErrors(t *testing.T) {
	var cause error = &ErrNonPositiveEnv{envVar: Tick}

	tests := []struct {
		name   string
		err    error
		want   string
		unwrap error
	}{
		{name: "ErrInvalidEnv", err: &ErrInvalidEnv{envVar: Tick, err: cause}, want: "invalid value for env var MSCT_TICK: env var MSCT_TICK must be greater than zero", unwrap: cause},
		{name: "ErrNonPositiveEnv", err: &ErrNonPositiveEnv{envVar: Tick}, want: "env var MSCT_TICK must be greater than zero"},
		{name: "ErrNoConfigDir", err: &ErrNoConfigDir{err: cause}, want: "no user config directory (set MSCT_DATA_DIR): env var MSCT_TICK must be greater than zero", unwrap: cause},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
			assert.Equal(t, tt.unwrap, errors.Unwrap(tt.err))
		})
	}
}
