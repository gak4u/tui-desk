// desk is a text-mode desktop you reach over SSH: floating windows, a taskbar
// along the bottom with a Start menu and a status area, and apps that keep
// running when you disconnect.
//
//	desk                    attach this terminal to your desktop (starts it if needed)
//	desk server             run the desktop server in the foreground
//	desk settings [PAGE]    the Settings app (network, time, appearance)
//	desk version            print the version
//
// Installed under the name desk-admin, the same binary is the root helper that
// Settings calls through doas, and it does nothing else.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/gak4u/tui-desk/internal/admin"
	"github.com/gak4u/tui-desk/internal/client"
	"github.com/gak4u/tui-desk/internal/desktop"
	"github.com/gak4u/tui-desk/internal/proto"
	"github.com/gak4u/tui-desk/internal/settings"
)

const version = "0.7.0"

func main() {
	if filepath.Base(os.Args[0]) == "desk-admin" {
		os.Exit(admin.Main(os.Args[1:]))
	}
	proto.Version = version
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "", "attach":
		err = client.Run()
	case "server":
		log.SetFlags(log.LstdFlags | log.Lmicroseconds)
		err = desktop.Serve()
	case "settings":
		page := ""
		if len(os.Args) > 2 {
			page = os.Args[2]
		}
		err = settings.Run(page)
	case "version", "--version", "-v":
		fmt.Println("desk", version)
	default:
		fmt.Fprintf(os.Stderr, "usage: desk [attach|server|settings [network|time|appearance]|version]\n")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "desk:", err)
		os.Exit(1)
	}
}
