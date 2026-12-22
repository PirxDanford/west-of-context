package main

import (
	"fmt"
	"os"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/storyauthor"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

const gameVersion = game.CurrentGameVersion

func main() {
	root, err := storylib.DefaultRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	library, err := storylib.New(root, gameVersion)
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
