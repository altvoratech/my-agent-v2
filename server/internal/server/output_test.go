package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeasure(t *testing.T) {
	for _, tc := range []struct {
		name, tool, output string
		lines, more        int
	}{
		{"vazia", "Bash", "", 0, 0},
		{"a quebra final não conta", "Bash", "um\ndois\n", 2, 0},
		{"leitura parcial", "Read", "um\ndois\n\n[208 more lines in file. Use offset=3 to continue.]", 2, 207},
		{"só faltou a quebra final", "Read", "um\ndois\n\n[1 more lines in file. Use offset=3 to continue.]", 2, 0},
		{"leitura cortada pelo pi", "Read", "um\ndois\n\n[Showing lines 1-2 of 90. Use offset=3 to continue.]", 2, 87},
		{"cortada pelo tamanho", "Read", "um\n\n[Showing lines 5-5 of 90 (50.0KB limit). Use offset=6 to continue.]", 1, 84},
		{"o aviso só vale no read", "Bash", "x\n\n[208 more lines in file. Use offset=3 to continue.]", 3, 0},
	} {
		if lines, more := measure(tc.tool, tc.output); lines != tc.lines || more != tc.more {
			t.Errorf("%s: %d linhas e %d restantes, esperado %d e %d", tc.name, lines, more, tc.lines, tc.more)
		}
	}
}

// A mensagem leva só um trecho; a saída inteira espera alguém abrir.
func TestWholeOutput(t *testing.T) {
	db, err := openTalks(t.Context(), filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := &hub{ctx: t.Context(), talks: db}
	r := &room{h: h, id: "c", calls: map[string]string{}}
	long := strings.Repeat("linha é\n", 900) + "fim"
	for _, q := range []string{
		`INSERT INTO chats(id,title,createdAt,updatedAt) VALUES('c','','','')`,
		`INSERT INTO messages(id,chatId,role,content,timestamp) VALUES('longa','c','tool','',''),('curta','c','tool','','')`,
		`INSERT INTO tool_calls(id,turnId,name,input) VALUES('longa','t','Bash','{}'),('curta','t','Bash','{}')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r.calls["1"], r.calls["2"] = "longa", "curta"
	r.toolEnd("1", event{"name": "bash", "isError": false, "ms": 5}, long)
	r.toolEnd("2", event{"name": "bash", "isError": false, "ms": 5}, "oi\n")

	used := r.used()
	got := used["longa"].(object)
	if got["cut"] != true || got["lines"] != 901 || len(got["output"].(string)) > 2200 {
		t.Errorf("longa: cut %v, lines %v, %d bytes", got["cut"], got["lines"], len(got["output"].(string)))
	}
	if got := used["curta"].(object); got["cut"] != nil || got["lines"] != 1 {
		t.Errorf("curta: %v", got)
	}
	mux := http.NewServeMux()
	h.routes(mux, func() error { return nil })
	read := func(id string) (int, string) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/tools/"+id, nil))
		var body struct{ Output string }
		_ = json.Unmarshal(w.Body.Bytes(), &body) // no 404 o corpo é outro
		return w.Code, body.Output
	}
	if code, out := read("longa"); code != 200 || out != long {
		t.Errorf("longa: %d, %d bytes de %d", code, len(out), len(long))
	}
	if code, out := read("curta"); code != 200 || out != "oi\n" {
		t.Errorf("curta: %d %q", code, out)
	}
	if code, _ := read("nada"); code != 404 {
		t.Errorf("inexistente: %d", code)
	}
	if _, err := db.Exec(`DELETE FROM chats`); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT count(*) FROM tool_outputs`).Scan(&left); err != nil || left != 0 {
		t.Errorf("apagar a conversa deixou %d saídas: %v", left, err)
	}
}
