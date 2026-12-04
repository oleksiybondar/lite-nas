package main

import (
	"context"
	"fmt"
	"os"
	"time"

	managers "lite-nas/services/share-managers"
)

// main runs the Samba manager or prepares its databases before launching smbd.
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--prepare" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := managers.PrepareSamba(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	managers.RunSamba()
}
