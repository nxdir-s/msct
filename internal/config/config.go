// Package config builds the process configuration from the environment.
// Each option reads one variable; main lists the options it needs:
//
//	cfg, err := config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())
//
// These are start-up settings only. What the user changes in the overlay is
// stored through domain.Settings.
package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// ErrInvalidEnv is an env var whose value could not be parsed.
type ErrInvalidEnv struct {
	envVar string
	err    error
}

func (e *ErrInvalidEnv) Error() string {
	return "invalid value for env var " + e.envVar + ": " + e.err.Error()
}

func (e *ErrInvalidEnv) Unwrap() error {
	return e.err
}

// ErrNonPositiveEnv is a duration env var that is zero or below.
type ErrNonPositiveEnv struct {
	envVar string
}

func (e *ErrNonPositiveEnv) Error() string {
	return "env var " + e.envVar + " must be greater than zero"
}

// ErrNoConfigDir is the user's config directory not being known, so the
// default data directory cannot be named. Setting MSCT_DATA_DIR avoids it.
type ErrNoConfigDir struct {
	err error
}

func (e *ErrNoConfigDir) Error() string {
	return "no user config directory (set " + DataDir + "): " + e.err.Error()
}

func (e *ErrNoConfigDir) Unwrap() error {
	return e.err
}

const (
	DataDir  string = "MSCT_DATA_DIR"
	Tick     string = "MSCT_TICK"
	LogLevel string = "MSCT_LOG_LEVEL"
)

const (
	// DefaultTick is the time between two looks at the game.
	DefaultTick time.Duration = 1500 * time.Millisecond

	// DefaultLogLevel is the level used when MSCT_LOG_LEVEL is not set.
	DefaultLogLevel slog.Level = slog.LevelInfo

	// appDir is the folder under os.UserConfigDir() that holds msct's data.
	appDir string = "msct"
)

type Config struct {
	// DataDir is the absolute path of the folder holding overlay.db,
	// overlay.log, frames/ and backups/. New only names it; whoever first
	// writes there creates it.
	DataDir string

	// Tick is the time between two looks at the game window.
	Tick time.Duration

	// LogLevel is the lowest level the logger writes.
	LogLevel slog.Level
}

type Option func(c *Config) error

func New(opts ...Option) (*Config, error) {
	config := &Config{}

	if err := config.Apply(opts...); err != nil {
		return nil, err
	}

	return config, nil
}

// Apply runs opts against c in order and stops at the first error.
func (c *Config) Apply(opts ...Option) error {
	for i := range opts {
		if err := opts[i](c); err != nil {
			return err
		}
	}

	return nil
}

// WithDataDir reads MSCT_DATA_DIR. Unset, the data directory is
// os.UserConfigDir()/msct (~/Library/Application Support/msct on macOS).
func WithDataDir() Option {
	return func(c *Config) error {
		dir := os.Getenv(DataDir)
		if len(dir) == 0 {
			base, err := os.UserConfigDir()
			if err != nil {
				return &ErrNoConfigDir{err}
			}

			c.DataDir = filepath.Join(base, appDir)

			return nil
		}

		abs, err := filepath.Abs(dir)
		if err != nil {
			return &ErrInvalidEnv{DataDir, err}
		}

		c.DataDir = abs

		return nil
	}
}

// WithTick reads MSCT_TICK, a Go duration such as "1500ms" or "2s". Unset,
// the tick is DefaultTick. It must be greater than zero.
func WithTick() Option {
	return func(c *Config) error {
		tick := os.Getenv(Tick)
		if len(tick) == 0 {
			c.Tick = DefaultTick
			return nil
		}

		d, err := time.ParseDuration(tick)
		if err != nil {
			return &ErrInvalidEnv{Tick, err}
		}

		if d <= 0 {
			return &ErrNonPositiveEnv{Tick}
		}

		c.Tick = d

		return nil
	}
}

// WithLogLevel reads MSCT_LOG_LEVEL: debug, info, warn or error in any case,
// optionally with an offset such as "info+2" (slog's own spelling). Unset,
// the level is DefaultLogLevel.
func WithLogLevel() Option {
	return func(c *Config) error {
		value := os.Getenv(LogLevel)
		if len(value) == 0 {
			c.LogLevel = DefaultLogLevel
			return nil
		}

		var level slog.Level
		if err := level.UnmarshalText([]byte(value)); err != nil {
			return &ErrInvalidEnv{LogLevel, err}
		}

		c.LogLevel = level

		return nil
	}
}
