package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"log"
	"math"
	"os"
	"time"

	"prime-unlimited/prime-link/peer/audio"
)

func main() {
	path := flag.String("path", "", "root-owned output ring path")
	duration := flag.Duration("duration", 2*time.Second, "measurement interval")
	flag.Parse()
	if *path == "" || *duration < 100*time.Millisecond || *duration > 10*time.Second {
		log.Fatal("path and 100ms..10s duration required")
	}
	file, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	ring, err := audio.MapOutputRing(file)
	if err != nil {
		log.Fatal(err)
	}
	defer ring.Close()
	var squares [8]float64
	var peaks [8]float64
	var frames, lost uint64
	var cursor uint64
	for {
		cursor, err = ring.CurrentSequence()
		if err != audio.ErrBusy {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if err != nil {
		log.Fatal(err)
	}
	deadline := time.Now().Add(*duration)
	for time.Now().Before(deadline) {
		block, next, dropped, readErr := ring.ReadSince(cursor, 1024)
		if readErr == audio.ErrBusy {
			time.Sleep(time.Millisecond)
			continue
		}
		if readErr != nil {
			log.Fatal(readErr)
		}
		cursor = next
		lost += dropped
		for offset := 0; offset < len(block); offset += 32 {
			frames++
			for channel := 0; channel < 8; channel++ {
				sample := int32(binary.LittleEndian.Uint32(block[offset+channel*4:]))
				level := float64(sample) / 2147483648.0
				squares[channel] += level * level
				if abs := math.Abs(level); abs > peaks[channel] {
					peaks[channel] = abs
				}
			}
		}
		if len(block) == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	var rms [8]float64
	if frames > 0 {
		for i := range rms {
			rms[i] = math.Sqrt(squares[i] / float64(frames))
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Frames uint64     `json:"frames"`
		Lost   uint64     `json:"lost"`
		RMS    [8]float64 `json:"rms"`
		Peak   [8]float64 `json:"peak"`
	}{frames, lost, rms, peaks}); err != nil {
		log.Fatal(err)
	}
}
