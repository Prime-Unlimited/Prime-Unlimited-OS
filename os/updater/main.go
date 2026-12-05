package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	root := flag.String("root", productionRoot, "data root")
	listen := flag.String("listen", productionListen, "listen address")
	model := flag.String("model", "JC11S", "device model")
	arch := flag.String("arch", "armv7l", "device architecture")
	abi := flag.String("abi", "gnueabihf", "device ABI")
	firmware := flag.String("firmware", "5.3.0", "installed Engine firmware")
	stableURL := flag.String("stable-url", defaultStableURL, "stable manifest URL")
	developURL := flag.String("develop-url", defaultDevelopURL, "development manifest URL")
	bootManifest := flag.String("bootstrap-manifest", "", "local manifest under the data root")
	bootSignature := flag.String("bootstrap-signature", "", "local detached signature under the data root")
	bootPackage := flag.String("bootstrap-package", "", "local package under the data root")
	bootOnly := flag.Bool("bootstrap-only", false, "install the local package and exit")
	flag.Parse()
	if err := productionOK(*root, *listen); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err.Error())
		os.Exit(2)
	}
	if executable, err := os.Executable(); err == nil {
		if err := promoteSlotUpdater(*root, executable); err != nil {
			fmt.Fprintf(os.Stderr, "promote updater: %s\n", err.Error())
			os.Exit(1)
		}
	}
	updater := &server{
		root:         *root,
		model:        *model,
		architecture: *arch,
		abi:          *abi,
		firmware:     *firmware,
		stableURL:    *stableURL,
		developURL:   *developURL,
		client:       &http.Client{Timeout: 3 * time.Minute},
	}
	if err := updater.prepare(); err != nil {
		fmt.Fprintf(os.Stderr, "prepare: %s\n", err.Error())
		os.Exit(1)
	}
	if *bootManifest != "" || *bootSignature != "" || *bootPackage != "" || *bootOnly {
		if *bootManifest == "" || *bootSignature == "" || *bootPackage == "" {
			fmt.Fprintf(os.Stderr, "bootstrap paths required\n")
			os.Exit(2)
		}
		if err := updater.bootstrapLocal(*bootManifest, *bootSignature, *bootPackage); err != nil {
			fmt.Fprintf(os.Stderr, "bootstrap: %s\n", err.Error())
			os.Exit(1)
		}
		if *bootOnly {
			return
		}
	}
	listener, err := listenLocal(*listen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen: %s\n", err.Error())
		os.Exit(1)
	}
	go func() {
		_ = updater.check(context.Background())
	}()
	if err := http.Serve(listener, updater); err != nil {
		fmt.Fprintf(os.Stderr, "serve: %s\n", err.Error())
		os.Exit(1)
	}
}
