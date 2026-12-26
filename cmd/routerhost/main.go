package main

import (
	"os"
	"time"

	"openwrt.home/native"
)

func main() {
	time.AfterFunc(240*time.Second, func() { os.Exit(1) })
	native.Serve(os.Stdin, os.Stdout)
}
