package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"taskos/internal/app"
	"taskos/internal/config"
)

func main() {
	logger := log.New(os.Stderr, "taskosd ", log.LstdFlags|log.LUTC)
	c, err := config.Load()
	if err != nil {
		logger.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err = app.Run(ctx, c, logger); err != nil {
		logger.Fatal(err)
	}
}
