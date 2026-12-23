package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"time"

	"my-agent-server/internal/policy"
)

// judge responde se cada ferramenta pode rodar: um pedido por linha, uma resposta por linha, na mesma ordem.
// Quem pergunta é o pi-sdk/core/entrada.mjs. Pedido ilegível encerra, e sem resposta a ferramenta é recusada.
func judge(in io.Reader, out io.Writer) error {
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 4<<20)
	reply := json.NewEncoder(out)
	for lines.Scan() {
		var req struct {
			ID   uint64      `json:"id"`
			Type string      `json:"type"`
			Call policy.Call `json:"call"`
		}
		if err := json.Unmarshal(lines.Bytes(), &req); err != nil {
			return err
		}
		verdict := struct {
			ID       uint64           `json:"id"`
			Status   string           `json:"status"`
			Findings []policy.Finding `json:"findings,omitempty"`
		}{ID: req.ID, Status: "invalid"}
		if req.Type == "evaluate" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			verdict.Findings = policy.Evaluate(ctx, req.Call)
			cancel()
			verdict.Status = string(policy.Allow)
			if len(verdict.Findings) > 0 {
				verdict.Status = string(verdict.Findings[0].Outcome)
			}
		}
		if err := reply.Encode(verdict); err != nil {
			return err
		}
	}
	return lines.Err()
}
