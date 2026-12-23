package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Mesmas tabelas de anthropic-sdk/web/server/chat-store.ts, para o banco servir aos dois lados.
const talksSchema = `
CREATE TABLE IF NOT EXISTS chats(id TEXT PRIMARY KEY, title TEXT NOT NULL, createdAt TEXT NOT NULL, updatedAt TEXT NOT NULL, cwd TEXT);
CREATE TABLE IF NOT EXISTS messages(id TEXT PRIMARY KEY, chatId TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
 role TEXT NOT NULL, content TEXT NOT NULL, timestamp TEXT NOT NULL, images TEXT, agentName TEXT);
CREATE INDEX IF NOT EXISTS idx_messages_chat ON messages(chatId, timestamp);
-- Cada chamada de ferramenta, com argumentos e resultado (textos longos cortados).
CREATE TABLE IF NOT EXISTS tool_calls(id TEXT PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE, turnId TEXT NOT NULL,
 name TEXT NOT NULL, input TEXT NOT NULL, output TEXT, isError INTEGER, ms INTEGER);
-- Só do servidor em Go: a saída inteira, quando a de cima foi cortada. O pi já a limita a 50 KB.
CREATE TABLE IF NOT EXISTS tool_outputs(id TEXT PRIMARY KEY REFERENCES tool_calls(id) ON DELETE CASCADE,
 output TEXT NOT NULL, lines INTEGER NOT NULL, more INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS prompt_examples(id TEXT PRIMARY KEY, original TEXT NOT NULL, final TEXT NOT NULL, createdAt TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS recent_projects(path TEXT PRIMARY KEY, lastOpenedAt TEXT NOT NULL);`

// openTalks não usa storage.Open: ele converteria o arquivo, que pode ser o do Express.
func openTalks(ctx context.Context, path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	if _, err = db.ExecContext(ctx, talksSchema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type talk struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
	CWD       *string `json:"cwd"`
}

const selectTalk = `SELECT id,title,createdAt,updatedAt,cwd FROM chats `

func (t *talk) scan(row interface{ Scan(...any) error }) error {
	return row.Scan(&t.ID, &t.Title, &t.CreatedAt, &t.UpdatedAt, &t.CWD)
}

func isoNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, object{"error": message})
}

func (h *hub) talkRoutes(handle func(string, http.HandlerFunc)) {
	handle("GET /api/chats", func(w http.ResponseWriter, r *http.Request) {
		rows, err := h.talks.QueryContext(r.Context(), selectTalk+`ORDER BY updatedAt DESC`)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer rows.Close()
		out := []talk{}
		for rows.Next() {
			var t talk
			if err = t.scan(rows); err != nil {
				break
			}
			out = append(out, t)
		}
		if err = errors.Join(err, rows.Err()); err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 200, out)
	})
	handle("POST /api/chats", func(w http.ResponseWriter, r *http.Request) {
		title := bodyTitle(w, r)
		if title == "" {
			title = "New Chat"
		}
		id, now := uuid(), isoNow()
		if _, err := h.talks.ExecContext(r.Context(), `INSERT INTO chats(id,title,createdAt,updatedAt) VALUES(?,?,?,?)`, id, title, now, now); err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 201, object{"id": id, "title": title, "createdAt": now, "updatedAt": now})
	})
	handle("GET /api/chats/{id}", func(w http.ResponseWriter, r *http.Request) {
		if t, ok := h.talk(w, r); ok {
			respond(w, 200, t)
		}
	})
	handle("PATCH /api/chats/{id}", func(w http.ResponseWriter, r *http.Request) {
		title := short(strings.TrimSpace(bodyTitle(w, r)), 80)
		if title == "" {
			fail(w, 400, "title obrigatório")
			return
		}
		t, ok := h.talk(w, r)
		if !ok {
			return
		}
		t.Title, t.UpdatedAt = title, isoNow()
		if _, err := h.talks.ExecContext(r.Context(), `UPDATE chats SET title=?,updatedAt=? WHERE id=?`, t.Title, t.UpdatedAt, t.ID); err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 200, t)
	})
	handle("DELETE /api/chats/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, ok := h.talk(w, r)
		if !ok {
			return
		}
		h.forget(t.ID)
		if _, err := h.talks.ExecContext(r.Context(), `DELETE FROM chats WHERE id=?`, t.ID); err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 200, object{"success": true})
	})
	handle("GET /api/chats/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.said(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		respond(w, 200, out)
	})
}

type said struct {
	ID        string          `json:"id"`
	ChatID    string          `json:"chatId"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Timestamp string          `json:"timestamp"`
	Images    json.RawMessage `json:"images,omitempty"`
	AgentName *string         `json:"agentName"`
}

func (h *hub) said(ctx context.Context, id string) ([]said, error) {
	rows, err := h.talks.QueryContext(ctx, `SELECT id,chatId,role,content,timestamp,images,agentName FROM messages WHERE chatId=? ORDER BY timestamp ASC, rowid ASC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []said{}
	for rows.Next() {
		var m said
		var images *string
		if err = rows.Scan(&m.ID, &m.ChatID, &m.Role, &m.Content, &m.Timestamp, &images, &m.AgentName); err != nil {
			return nil, err
		}
		if images != nil && *images != "" {
			m.Images = json.RawMessage(*images)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// say grava uma mensagem e, na primeira do dono, dá título à conversa.
func (h *hub) say(id, chat, role, content, agent string) error {
	ctx := context.Background()
	tx, err := h.talks.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := isoNow()
	if _, err = tx.ExecContext(ctx, `INSERT INTO messages(id,chatId,role,content,timestamp,agentName) VALUES(?,?,?,?,?,NULLIF(?,''))`, id, chat, role, content, now, agent); err != nil {
		return err
	}
	title := short(content, 50)
	if title != content {
		title += "..."
	}
	if _, err = tx.ExecContext(ctx, `UPDATE chats SET updatedAt=?, title=CASE WHEN title='New Chat' AND ?='user' THEN ? ELSE title END WHERE id=?`, now, role, title, chat); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *hub) talk(w http.ResponseWriter, r *http.Request) (t talk, ok bool) {
	err := t.scan(h.talks.QueryRowContext(r.Context(), selectTalk+`WHERE id=?`, r.PathValue("id")))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "Chat not found")
	case err != nil:
		fail(w, 500, err.Error())
	}
	return t, err == nil
}

func bodyTitle(w http.ResponseWriter, r *http.Request) string {
	var body struct{ Title string }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	return body.Title
}
