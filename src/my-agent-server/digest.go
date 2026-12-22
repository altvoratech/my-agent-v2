package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"my-agent-server/internal/config"
	"my-agent-server/internal/digest"
	"my-agent-server/internal/history"
)

const digestUsage = "uso: my-agent-server digest [--html] [--dir pasta] [--branch entrada] [--session-dir pasta] [sessão]\n     my-agent-server digest <export.md | ->"

// local resume uma sessão salva da pasta atual, sem ligar o servidor nem o motor.
func local(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 2 {
		switch args[1] {
		case "-":
			return digest.Markdown(ctx, in, out)
		case "--help", "-h":
			_, err := io.WriteString(out, digestUsage+"\n")
			return err
		}
		// Arquivo ou entrada padrão não precisam de perfil nem de índice.
		if path := args[1]; path != "" && !strings.HasPrefix(path, "-") {
			info, err := os.Stat(path)
			if strings.ContainsAny(path, `/\`) || strings.HasSuffix(path, ".md") || err == nil && info.Mode().IsRegular() {
				f, err := os.Open(path)
				if err != nil {
					return err
				}
				defer f.Close()
				return digest.Markdown(ctx, f, out)
			}
		}
	}
	project, err := config.CurrentProject()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("session-dir", "", "")
	branch := flags.String("branch", "", "")
	var opts digest.Options
	flags.BoolVar(&opts.HTML, "html", false, "")
	flags.StringVar(&opts.Dir, "dir", "", "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 1 || flags.NArg() == 1 && flags.Arg(0) == "" {
		return errors.New(digestUsage)
	}
	source, err := project.SessionDir(*dir)
	if err != nil {
		return err
	}
	index, err := history.Open(ctx, project, source)
	if err != nil {
		return err
	}
	defer index.Close()
	if err := index.Refresh(ctx, false); err != nil {
		return err
	}
	return digest.Session(ctx, index, flags.Arg(0), *branch, opts, out)
}
