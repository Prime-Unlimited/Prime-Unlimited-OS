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

const (
	channels     = 8
	windowFrames = 8192
	rate         = 44100
	toneHz       = 440
)

type detector struct {
	position int
	real     [channels]float64
	imag     [channels]float64
	squares  [channels]float64
	toneSum  [channels]float64
	windows  uint64
	frames   uint64
}

func (d *detector) add(block []byte) {
	for offset := 0; offset+32 <= len(block); offset += 32 {
		angle := 2 * math.Pi * toneHz * float64(d.position) / rate
		c, s := math.Cos(angle), math.Sin(angle)
		for channel := 0; channel < channels; channel++ {
			sample := int32(binary.LittleEndian.Uint32(block[offset+channel*4:]))
			value := float64(sample) / 2147483648.0
			d.squares[channel] += value * value
			d.real[channel] += value * c
			d.imag[channel] += value * s
		}
		d.position++
		d.frames++
		if d.position == windowFrames {
			for channel := 0; channel < channels; channel++ {
				d.toneSum[channel] += 2 * math.Hypot(d.real[channel], d.imag[channel]) / windowFrames
				d.real[channel], d.imag[channel] = 0, 0
			}
			d.position = 0
			d.windows++
		}
	}
}

func (d *detector) result(lost uint64) any {
	var rms, tone [channels]float64
	for i := 0; i < channels; i++ {
		if d.frames > 0 {
			rms[i] = math.Sqrt(d.squares[i] / float64(d.frames))
		}
		if d.windows > 0 {
			tone[i] = d.toneSum[i] / float64(d.windows)
		}
	}
	return struct {
		Frames  uint64            `json:"frames"`
		Lost    uint64            `json:"lost"`
		Windows uint64            `json:"windows"`
		RMS     [channels]float64 `json:"rms"`
		Tone440 [channels]float64 `json:"tone440"`
	}{d.frames, lost, d.windows, rms, tone}
}

func main() {
	path := flag.String("path", "", "root-owned output ring path")
	duration := flag.Duration("duration", 2*time.Second, "measurement interval")
	flag.Parse()
	if *path == "" || *duration < time.Second || *duration > 10*time.Second {
		log.Fatal("path and 1s..10s duration required")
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
	var d detector
	var lost uint64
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
		d.add(block)
		if len(block) == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(d.result(lost)); err != nil {
		log.Fatal(err)
	}
}
