package main

import (
	"os"

	"github.com/SenZmaKi/chudown/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:]))
}
