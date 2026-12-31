package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storyauthor"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

func main() {
	showVersion := flag.Bool("version", false, "print the product version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(game.CurrentGameVersion)
		return
	}

	root, err := storylib.DefaultRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	library, err := storylib.New(root, game.CurrentGameVersion)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	window := storyauthor.NewWindow(library)
	if err := window.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
