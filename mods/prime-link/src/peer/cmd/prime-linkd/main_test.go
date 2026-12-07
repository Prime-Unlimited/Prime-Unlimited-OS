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
	if got := selectedSenderSocket("", "pre-mix-local"); got != "" {
		t.Fatal("master ring could be used without a stem socket")
	}
	if got := selectedSenderSocket("/run/prime-link-stem.sock", "post-mix-playback"); got != "" {
		t.Fatal("post-mix source enabled")
	}
	if got := selectedSenderSocket("/run/prime-link-stem.sock", "pre-mix-local"); got != "/run/prime-link-stem.sock" {
		t.Fatal("calibrated stem socket not selected")
	}
}
