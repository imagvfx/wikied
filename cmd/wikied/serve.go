package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/imagvfx/wikied/web"
)

const serveUsage = "usage: wikied serve [-addr host:port]"

// runServe serves the repository over HTTP until the process is stopped.
func runServe(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("addr", "localhost:8080", "")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, serveUsage)
		return nil
	}
	if err != nil {
		return err
	}
	if len(fs.Args()) != 0 {
		return errors.New(serveUsage)
	}
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	// Listen before printing, so the address is shown only when it is ready.
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	_, err = fmt.Fprintf(stdout, "serving on http://%s\n", ln.Addr())
	if err != nil {
		return err
	}
	return http.Serve(ln, web.NewHandler())
}
