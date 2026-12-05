package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	jc11s := flag.String("jc11s", "", "JC11S broker binary")
	jp24 := flag.String("jp24", "", "JP24 broker binary")
	jc11sUpdater := flag.String("jc11s-updater", "", "JC11S updater binary")
	jp24Updater := flag.String("jp24-updater", "", "JP24 updater binary")
	out := flag.String("out", "", "output directory")
	keyPath := flag.String("key", "", "OS private key file")
	trustPath := flag.String("trust", "", "OS public trust file")
	version := flag.String("version", "", "semantic OS release version")
	notes := flag.String("notes", "", "release notes")
	flag.Parse()
	if *jc11s == "" || *jp24 == "" || *jc11sUpdater == "" || *jp24Updater == "" || *out == "" || *keyPath == "" || *trustPath == "" ||
		!semver3(*version) || *notes == "" || len(*notes) > 16<<10 {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(2)
	}
	jcBin, err := os.ReadFile(*jc11s)
	jpBin, err2 := os.ReadFile(*jp24)
	jcUpdater, err3 := os.ReadFile(*jc11sUpdater)
	jpUpdater, err4 := os.ReadFile(*jp24Updater)
	trust, err5 := os.ReadFile(*trustPath)
	keyText, err6 := os.ReadFile(*keyPath)
	if err != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(1)
	}
	private, err := parsePrivate(string(keyText))
	if err != nil {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(1)
	}
	manifest, jcZip, jpZip, err := buildManifest(*version, *notes, jcBin, jpBin, jcUpdater, jpUpdater)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(1)
	}
	signature, err := signManifest(manifest, private, trust)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err.Error())
		os.Exit(1)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(1)
	}
	if err := writeFile(filepath.Join(*out, "manifest.json"), manifest, 0o644); err != nil ||
		writeFile(filepath.Join(*out, "manifest.sig.json"), signature, 0o644) != nil ||
		writeFile(filepath.Join(*out, "jc11s.zip"), jcZip, 0o644) != nil ||
		writeFile(filepath.Join(*out, "jp24.zip"), jpZip, 0o644) != nil {
		fmt.Fprintf(os.Stderr, "sign failed\n")
		os.Exit(1)
	}
	fmt.Fprintf(os.Stdout, "signed\n")
}

func writeFile(path string, data []byte, mode os.FileMode) error {
	return os.WriteFile(path, data, mode)
}
