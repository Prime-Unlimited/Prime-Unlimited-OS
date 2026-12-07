package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	peer "prime-unlimited/prime-link/peer"
)

func cleanAudioSource(socket, source string) bool {
	return socket != "" && source == "pre-mix-local"
}

func selectedSenderSocket(stemSocket, source string) string {
	if cleanAudioSource(stemSocket, source) {
		return stemSocket
	}
	return ""
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--managed" {
		log.Fatal("Prime Link requires the managed Modloader service")
	}
	var credentials struct {
		BrokerToken       string `json:"brokerToken"`
		AudioSocket       string `json:"audioSocket"`
		AudioSource       string `json:"audioSource"`
		RemoteAudioSocket string `json:"remoteAudioSocket"`
		StemAudioSocket   string `json:"stemAudioSocket"`
	}
	decoder := json.NewDecoder(io.LimitReader(os.Stdin, 32769))
	if err := decoder.Decode(&credentials); err != nil {
		log.Fatal("invalid service credentials")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		log.Fatal("trailing service credentials")
	}
	bridge, err := peer.NewLocalBridge(credentials.BrokerToken)
	if err != nil {
		log.Fatal("invalid scoped bridge token")
	}
	controller, err := peer.NewController(bridge)
	if err != nil {
		log.Fatal(err)
	}
	if socket := selectedSenderSocket(credentials.StemAudioSocket, credentials.AudioSource); socket != "" {
		controller.EnableStemAudioBroker(socket, credentials.BrokerToken)
	} else if credentials.AudioSocket != "" || credentials.StemAudioSocket != "" {
		log.Print("audio sender disabled: local source is not isolated from remote Deck 4")
	}
	if credentials.RemoteAudioSocket != "" {
		controller.EnableRemoteAudioBroker(credentials.RemoteAudioSocket, credentials.BrokerToken)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/decks", bridge)
	mux.Handle("/v1/status", bridge)
	mux.Handle("/v1/", controller)
	listener, err := net.Listen("tcp4", "127.0.0.1:8788")
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      3 * time.Second,
		IdleTimeout:       15 * time.Second,
		MaxHeaderBytes:    4096,
	}
	log.Print("Prime Link local deck bridge listening on loopback")
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
