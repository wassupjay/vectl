package cli

import (
	"flag"
	"fmt"
	"net/http"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/webui"
)

func cmdUI(args []string) (int, error) {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	port := fs.Int("port", 8990, "port for the web editor")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}
	cfg, err := config.Load()
	if err != nil {
		return ExitConfig, err
	}
	addr := fmt.Sprintf("localhost:%d", *port)
	fmt.Printf("vectl web editor: http://%s (Ctrl+C to stop)\n", addr)
	if err := http.ListenAndServe(addr, webui.New(cfg).Handler()); err != nil {
		return ExitConfig, err
	}
	return ExitOK, nil
}
