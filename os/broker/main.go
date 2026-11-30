package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	root := productionRoot
	sock := productionSock
	heartbeat := 500 * time.Millisecond
	if len(os.Args) > 1 {
		fmt.Fprintf(os.Stderr, "listen refused\n")
		os.Exit(2)
	}
	service := &broker{
		root:      root,
		sock:      sock,
		heartbeat: heartbeat,
	}
	stop := make(chan struct{})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-signals
		close(stop)
	}()
	if err := service.serve(stop); err != nil {
		fmt.Fprintf(os.Stderr, "broker: %s\n", err.Error())
		os.Exit(1)
	}
}
