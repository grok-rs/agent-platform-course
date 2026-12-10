// The offline entry point: three scripted runs. The Platform entry point is byo/platform.go; its image leaves this file out.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
)

func main() {
	ctx := context.Background()
	w := os.Stdout
	scenarios := []struct {
		title, req string
		roles      []string
		answers    []string
	}{
		{"alice (mcp-admin) asks to purge; a human approves", "purge the edge cache", []string{"mcp-user", "mcp-admin"}, []string{"approve"}},
		{"bob (mcp-user) asks to purge; a human approves; the gateway denies", "purge the edge cache", []string{"mcp-user"}, []string{"approve"}},
		{"bob asks for a sum; no approval needed", "add 2 and 3", []string{"mcp-user"}, nil},
	}
	for _, s := range scenarios {
		fmt.Fprintf(w, "\n== %s\n", s.title)
		g := newGateway(s.roles...)
		ts, err := connect(ctx, g)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		wf, err := buildWorkflow(ts)
		if err == nil {
			_, err = drive(ctx, wf, w, s.req, s.answers...)
		}
		_ = ts.(io.Closer).Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
