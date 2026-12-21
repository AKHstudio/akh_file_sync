package ui

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/fatih/color"
)

type redactedSecret string

func (redactedSecret) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

type nestedValuer struct {
	inner slog.LogValuer
}

func (n nestedValuer) LogValue() slog.Value {
	return slog.AnyValue(n.inner)
}

type groupValuer struct {
	name string
	id   int
}

func (g groupValuer) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("name", g.name),
		slog.Int("id", g.id),
	)
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() failed: %v", err)
	}

	origStderr := os.Stderr
	os.Stderr = w
	t.Cleanup(func() {
		os.Stderr = origStderr
		Init(false)
	})

	outCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		b, readErr := io.ReadAll(r)
		if readErr != nil {
			errCh <- readErr
			return
		}
		outCh <- string(b)
	}()

	func() {
		defer func() {
			Init(false)
			os.Stderr = origStderr
			_ = w.Close()
		}()
		fn()
	}()

	defer r.Close()
	select {
	case readErr := <-errCh:
		t.Fatalf("reading stderr pipe failed: %v", readErr)
	case out := <-outCh:
		return out
	}
	return ""
}

func TestArgsFormat(t *testing.T) {
	tests := []struct {
		name string
		args []any
		want string
	}{
		{
			name: "nil args",
			args: nil,
			want: "",
		},
		{
			name: "empty args",
			args: []any{},
			want: "",
		},
		{
			name: "single pair has no trailing space",
			args: []any{"addon", "sample"},
			want: "addon=sample",
		},
		{
			name: "multiple pairs separated by single spaces",
			args: []any{"addon", "sample", "count", 3, "ok", true},
			want: "addon=sample count=3 ok=true",
		},
		{
			name: "slog Attr values",
			args: []any{slog.String("src", "a/b"), slog.Int("files", 12)},
			want: "src=a/b files=12",
		},
		{
			name: "resolves LogValuer key-value pair",
			args: []any{"token", redactedSecret("super-secret"), "user", "alex"},
			want: "token=[REDACTED] user=alex",
		},
		{
			name: "resolves LogValuer in slog.Any",
			args: []any{slog.Any("token", redactedSecret("super-secret"))},
			want: "token=[REDACTED]",
		},
		{
			name: "resolves nested LogValuer recursively",
			args: []any{"nested", nestedValuer{inner: redactedSecret("hidden")}},
			want: "nested=[REDACTED]",
		},
		{
			name: "resolves group LogValuer",
			args: []any{"pack", groupValuer{name: "bp", id: 7}},
			want: "pack=[name=bp id=7]",
		},
		{
			name: "skips zero slog.Attr without extra spaces",
			args: []any{"first", "1", slog.Attr{}, "second", "2"},
			want: "first=1 second=2",
		},
		{
			name: "odd bare arg uses slog BADKEY",
			args: []any{"orphan"},
			want: "!BADKEY=orphan",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := argsFormat(tc.args)
			if got != tc.want {
				t.Fatalf("argsFormat(%v) = %q, want %q", tc.args, got, tc.want)
			}
			if strings.Contains(got, "  ") {
				t.Errorf("argsFormat(%v) contains double space: %q", tc.args, got)
			}
			if got != strings.TrimSpace(got) {
				t.Errorf("argsFormat(%v) has leading or trailing whitespace: %q", tc.args, got)
			}
		})
	}
}

func TestNonDebugLogging(t *testing.T) {
	origOut := color.Output
	origErr := color.Error
	origNoColor := color.NoColor
	t.Cleanup(func() {
		color.Output = origOut
		color.Error = origErr
		color.NoColor = origNoColor
		Init(false)
	})

	var outBuf, errBuf bytes.Buffer
	color.Output = &outBuf
	color.Error = &errBuf
	color.NoColor = true
	Init(false)

	Success("built", "addon", "demo", "token", redactedSecret("secret"))
	Info("plain info")
	Warn("careful", "code", 2)
	Error("failed", "reason", "boom")
	Debug("should not appear", "k", "v")

	outStr := outBuf.String()
	errStr := errBuf.String()

	if strings.Contains(outStr, "\x1b[") || strings.Contains(errStr, "\x1b[") {
		t.Fatalf("expected no ANSI codes when color.NoColor=true; out=%q err=%q", outStr, errStr)
	}

	wantOut := "✅️ built addon=demo token=[REDACTED]\nℹ️ plain info\n"
	if outStr != wantOut {
		t.Errorf("stdout = %q, want %q", outStr, wantOut)
	}

	wantErr := "⚠️ careful code=2\n❌ failed reason=boom\n"
	if errStr != wantErr {
		t.Errorf("stderr = %q, want %q", errStr, wantErr)
	}
}

func TestInitDebugColorAndNoColor(t *testing.T) {
	origNoColor := color.NoColor
	t.Cleanup(func() {
		color.NoColor = origNoColor
		Init(false)
	})

	t.Run("no ANSI when color.NoColor is true (non-TTY)", func(t *testing.T) {
		color.NoColor = true
		t.Setenv("NO_COLOR", "")

		got := captureStderr(t, func() {
			Init(true)
			Debug("dbg message", "k", "v", "secret", redactedSecret("pw"))
			Info("info message")
			Success("ok message")
			Warn("warn message")
			Error("err message")
		})

		if strings.Contains(got, "\x1b[") {
			t.Fatalf("expected no ANSI escape sequences when color.NoColor=true, got %q", got)
		}
		for _, want := range []string{
			"dbg message",
			"k=v",
			"secret=[REDACTED]",
			"info message",
			"ok message",
			"warn message",
			"err message",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected stderr output to contain %q, got %q", want, got)
			}
		}
	})

	t.Run("NO_COLOR env disables ANSI even when color.NoColor is false", func(t *testing.T) {
		color.NoColor = false
		t.Setenv("NO_COLOR", "1")

		got := captureStderr(t, func() {
			Init(true)
			Debug("no-color-env", "a", 1)
		})

		if strings.Contains(got, "\x1b[") {
			t.Fatalf("expected no ANSI escape sequences when NO_COLOR=1, got %q", got)
		}
		if !strings.Contains(got, "no-color-env") {
			t.Fatalf("expected debug message in stderr, got %q", got)
		}
	})

	t.Run("emits ANSI when color.NoColor is false and NO_COLOR is empty", func(t *testing.T) {
		color.NoColor = false
		t.Setenv("NO_COLOR", "")

		got := captureStderr(t, func() {
			Init(true)
			Debug("colored-debug", "a", 1)
		})

		if !strings.Contains(got, "\x1b[") {
			t.Fatalf("expected ANSI escape sequences when color enabled, got %q", got)
		}
		if !strings.Contains(got, "colored-debug") {
			t.Fatalf("expected debug message in stderr, got %q", got)
		}
	})

	t.Run("Init(false) clears debug logger and restores normal output", func(t *testing.T) {
		origOut := color.Output
		t.Cleanup(func() {
			color.Output = origOut
		})
		var outBuf bytes.Buffer
		color.Output = &outBuf
		color.NoColor = true

		stderrOut := captureStderr(t, func() {
			Init(true)
			Debug("while-enabled")
			Init(false)
			if logger.Load() != nil {
				t.Errorf("expected logger to be nil after Init(false)")
			}
			Debug("while-disabled")
			Info("back-to-stdout")
		})

		if !strings.Contains(stderrOut, "while-enabled") {
			t.Errorf("expected debug log while enabled, got %q", stderrOut)
		}
		if strings.Contains(stderrOut, "while-disabled") {
			t.Errorf("did not expect debug log after Init(false), got %q", stderrOut)
		}
		if !strings.Contains(outBuf.String(), "back-to-stdout") {
			t.Errorf("expected Info to write to stdout after Init(false), got %q", outBuf.String())
		}
	})
}

func TestConcurrentInitAndLogging(t *testing.T) {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("opening %s: %v", os.DevNull, err)
	}
	defer devNull.Close()

	origStderr := os.Stderr
	origOut := color.Output
	origErr := color.Error
	origNoColor := color.NoColor

	os.Stderr = devNull
	color.Output = io.Discard
	color.Error = io.Discard
	color.NoColor = true
	t.Cleanup(func() {
		Init(false)
		os.Stderr = origStderr
		color.Output = origOut
		color.Error = origErr
		color.NoColor = origNoColor
	})

	const (
		initWorkers = 4
		logWorkers  = 8
		iterations  = 200
	)

	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := range initWorkers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			for j := range iterations {
				Init((id+j)%2 == 0)
			}
		}(i)
	}

	for i := range logWorkers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			for j := range iterations {
				switch (id + j) % 5 {
				case 0:
					Success("sync ok", "worker", id, "iter", j)
				case 1:
					Info("sync info", "worker", id, "secret", redactedSecret("s"))
				case 2:
					Warn("sync warn", "worker", id)
				case 3:
					Error("sync err", "worker", id)
				case 4:
					Debug("sync dbg", "worker", id, "iter", j)
				}
			}
		}(i)
	}

	close(start)
	wg.Wait()
	Init(false)
}
