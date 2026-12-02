package main

import "testing"

func TestAudioSenderRequiresIsolatedSource(t *testing.T) {
	for _, source := range []string{"", "post-mix-playback", "unknown"} {
		if cleanAudioSource("/run/prime-link.sock", source) {
			t.Fatalf("unsafe source %q enabled", source)
		}
	}
	if cleanAudioSource("", "pre-mix-local") {
		t.Fatal("source without broker socket enabled")
	}
	if !cleanAudioSource("/run/prime-link.sock", "pre-mix-local") {
		t.Fatal("isolated source rejected")
	}
}
