//go:build unix

package launch

import (
	"os/exec"
	"syscall"
)

// detach tira o servidor do terminal: fechar a janela ou apertar Ctrl+C não pode derrubar as outras telas.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
