// Command rawstudio opens the desktop editor, optionally with an image.
package main

import (
	"context"
	"log"
	"os"

	"github.com/archeopternix/rawstudio/gui"
)

func main() {
	if err := gui.Run(context.Background(), os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
