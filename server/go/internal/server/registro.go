package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// O registro segue src/anthropic-sdk/ts/core/logger.ts: um arquivo JSON por linha, para jq, e um
// legível, que também aparece no terminal. Os nomes de evento são os mesmos.
var journal io.Writer = io.Discard

const logName = "my-agent-server"

// OpenLog liga os dois arquivos. O legível recebe ainda os avisos do motor.
func OpenLog(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	open := func(ext string) (*os.File, error) {
		return os.OpenFile(filepath.Join(dir, logName+ext), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	}
	lines, err := open(".jsonl")
	if err != nil {
		return "", err
	}
	text, err := open(".log")
	if err != nil {
		lines.Close()
		return "", err
	}
	journal = lines
	log.SetFlags(0)
	log.SetOutput(io.MultiWriter(text, os.Stderr))
	return text.Name(), nil
}

var logEmoji = map[string]string{"tool.pre": "🔧", "tool.post": "🔩", "chat.start": "💬", "chat.turn": "🗣️", "approval.ask": "✋", "approval.answer": "👉", "chat.usage": "🧮"}

func record(level, name string, data object) {
	ts := isoNow()
	entry := object{"ts": ts, "level": level, "event": name}
	for k, v := range data {
		entry[k] = v
	}
	if raw, err := json.Marshal(entry); err == nil {
		journal.Write(append(raw, '\n'))
	}
	emoji := logEmoji[name]
	if emoji == "" {
		emoji = map[string]string{"error": "❌", "warn": "⚠️"}[level]
	}
	raw, _ := json.Marshal(data)
	log.Printf("%s %s %s %s", emoji, ts[11:19], name, short(string(raw), 400))
}

// logEvent registra os eventos do turno, menos o texto que chega aos pedaços.
func logEvent(e event) {
	pick := func(level, name string, keys ...string) {
		data := object{"chat": e["chat"], "turn": e["turnId"]}
		for i := 0; i < len(keys); i += 2 {
			if v := e[keys[i]]; v != nil && v != "" {
				data[keys[i+1]] = v
			}
		}
		record(level, name, data)
	}
	switch e["type"] {
	case "turn_start":
		data := object{"chat": e["chat"], "turn": e["turnId"], "model": e["model"], "prompt": short(fmt.Sprint(e["prompt"]), 80)}
		record("info", "chat.start", data)
	case "tool_start":
		pick("info", "tool.pre", "name", "tool", "toolCallId", "id", "input", "input")
	case "tool_end":
		failed, _ := e["isError"].(bool)
		e = event{"chat": e["chat"], "turnId": e["turnId"], "name": e["name"], "toolCallId": e["toolCallId"], "ok": !failed, "ms": e["ms"], "detail": e["detail"]}
		level := "info"
		if failed {
			level = "warn"
		}
		pick(level, "tool.post", "name", "tool", "toolCallId", "id", "ok", "ok", "ms", "ms", "detail", "error")
	case "approval_request":
		pick("info", "approval.ask", "tool", "tool", "id", "id", "input", "input")
	case "approval_decision":
		pick("info", "approval.answer", "tool", "tool", "id", "id", "approved", "ok", "outcome", "outcome", "by", "by", "waitedMs", "ms")
	case "usage":
		pick("info", "chat.usage", "input", "input", "output", "output", "cacheRead", "cacheRead", "cacheWrite", "cacheWrite", "costTotal", "cost")
	case "turn_end":
		pick("info", "chat.turn", "outcome", "outcome", "ms", "ms")
	case "turn_error":
		pick("error", "chat.error", "error", "error")
	case "provider_error":
		pick("warn", "provider.error", "status", "status")
	case "provider_retry":
		pick("warn", "provider.retry", "phase", "phase", "attempt", "attempt", "maxAttempts", "maxAttempts", "error", "error")
	case "session_compact":
		pick("info", "session.compact", "phase", "phase", "reason", "reason", "error", "error")
	}
}
