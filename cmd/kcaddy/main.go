// Command kcaddy is the single kCaddy2 binary: management server, agent,
// Caddy daemon + control, and the redirector compiler.
package main

import (
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/kcaddycli"
)

func main() {
	os.Exit(kcaddycli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
