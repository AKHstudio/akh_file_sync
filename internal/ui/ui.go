package ui

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fatih/color"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-colorable"
)

var (
	logger       atomic.Pointer[slog.Logger]
	successColor = color.New(color.FgGreen)
	infoColor    = color.New(color.FgBlue)
	warnColor    = color.New(color.FgYellow)
	errorColor   = color.New(color.FgRed)
	faintColor   = color.New(color.Faint)
)

func Init(debug bool) {
	if !debug {
		logger.Store(nil)
		return
	}
	h := tint.NewTextHandler(colorable.NewColorable(os.Stderr), &tint.Options{
		Level:      slog.LevelDebug,
		TimeFormat: "15:04:05.000",
		NoColor:    color.NoColor || os.Getenv("NO_COLOR") != "",
	})
	logger.Store(slog.New(h))
}

func printLine(w io.Writer, c *color.Color, icon, msg string, args []any) {
	line := c.Sprint(icon + " " + msg)
	if s := argsFormat(args); s != "" {
		line += " " + faintColor.Sprint(s)
	}
	fmt.Fprintln(w, line)
}

func Success(msg string, args ...any) {
	if l := logger.Load(); l != nil {
		l.Info(msg, args...)
		return
	}

	printLine(color.Output, successColor, "✅️", msg, args)
}

func Info(msg string, args ...any) {
	if l := logger.Load(); l != nil {
		l.Info(msg, args...)
		return
	}

	printLine(color.Output, infoColor, "ℹ️", msg, args)
}

func Warn(msg string, args ...any) {
	if l := logger.Load(); l != nil {
		l.Warn(msg, args...)
		return
	}

	printLine(color.Error, warnColor, "⚠️", msg, args)
}

func Error(msg string, args ...any) {
	if l := logger.Load(); l != nil {
		l.Error(msg, args...)
		return
	}

	printLine(color.Error, errorColor, "❌", msg, args)
}

func Debug(msg string, args ...any) {
	if l := logger.Load(); l != nil {
		l.Debug(msg, args...)
	}
}

func argsFormat(args []any) string {
	var formatted []string
	r := slog.NewRecord(time.Time{}, slog.LevelInfo, "", 0)
	r.Add(args...)
	r.Attrs(func(a slog.Attr) bool {
		a.Value = a.Value.Resolve()
		if a.Equal(slog.Attr{}) {
			return true
		}
		formatted = append(formatted, fmt.Sprintf("%s=%s", a.Key, a.Value.String()))
		return true
	})

	return strings.Join(formatted, " ")
}
