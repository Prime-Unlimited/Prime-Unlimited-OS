package main

import (
	usbcopy "prime-unlimited.usb-copy/worker"
	"testing"
)

func TestExistingLiveLibraryPathSkipsOnlyEngineSessions(t *testing.T) {
	if got, include, err := existingLiveLibraryPath("Music/Artist/Track.mp3"); err != nil || !include || got != "Engine Library/Music/Artist/Track.mp3" {
		t.Fatalf("normal library path rejected: %q %v %v", got, include, err)
	}
	if got, include, err := existingLiveLibraryPath("../Sessions/Recording.wav"); err != nil || include || got != "" {
		t.Fatalf("Engine session was not skipped safely: %q %v %v", got, include, err)
	}
	for _, path := range []string{"../Music/Track.mp3", "../../etc/passwd", "/etc/passwd", ".."} {
		if _, _, err := existingLiveLibraryPath(path); err == nil {
			t.Fatal("unsafe path accepted", path)
		}
	}
}

func TestLiveAdmissionNeverFallsBackToOfflineRestart(t *testing.T) {
	for _, tc := range []struct {
		enabled       bool
		mode          string
		copy, restart bool
		want          string
	}{
		{true, "live", true, false, "live"}, {true, "", false, true, "live"},
		{true, "offline", false, true, ""}, {true, "live", false, false, ""},
		{false, "live", true, true, ""}, {false, "", true, false, ""},
		{false, "", false, true, "offline"}, {false, "offline", false, true, "offline"},
		{true, "unknown", true, true, ""},
	} {
		got, e := mediaRequestedImportMode(tc.enabled, tc.mode, tc.copy, tc.restart)
		if tc.want == "" {
			if e == nil {
				t.Fatalf("unsafe mode accepted %+v: %s", tc, got)
			}
		} else if e != nil || got != tc.want {
			t.Fatalf("mode %+v: %s %v", tc, got, e)
		}
	}
}
func TestLivePreviewRejectsUnverifiedDeviceProfile(t *testing.T) {
	s := &server{mediaImportWrites: true, mediaImportLive: true, model: "JP24", firmware: "5.3.0", architecture: "aarch64", abi: "gnu"}
	p := mediaImportPreview{CommitAvailable: true}
	s.setMediaPreviewMode(&p)
	if p.Mode != "live" || !p.CommitAvailable {
		t.Fatal("verified profile rejected")
	}
	s.firmware = "unknown"
	p.CommitAvailable = true
	s.setMediaPreviewMode(&p)
	if p.Mode != "live" || p.CommitAvailable {
		t.Fatal("unverified profile silently used offline mode")
	}
}

func TestJC11S54LiveProfileIsExact(t *testing.T) {
	s := &server{mediaImportWrites: true, mediaImportLive: true, model: "JC11S", firmware: "5.4.0", architecture: "armv7l", abi: "gnueabihf"}
	if !s.mediaLiveAvailable() || mediaLiveEngineSHA(s.model, s.firmware, s.architecture, s.abi) != mediaLiveEngineSHAJC11S54 {
		t.Fatal("verified JC11S 5.4 profile rejected")
	}
	for _, mutate := range []func(){
		func() { s.firmware = "5.3.0" },
		func() { s.firmware = "5.4.0"; s.architecture = "aarch64" },
		func() { s.architecture = "armv7l"; s.abi = "gnu" },
	} {
		mutate()
		if s.mediaLiveAvailable() {
			t.Fatal("unverified JC11S profile accepted")
		}
	}
}

func TestJP2454LiveProfileIsExact(t *testing.T) {
	s := &server{mediaImportWrites: true, mediaImportLive: true, model: "JP24", firmware: "5.4.0", architecture: "aarch64", abi: "gnu"}
	if !s.mediaLiveAvailable() || mediaLiveEngineSHA(s.model, s.firmware, s.architecture, s.abi) != mediaLiveEngineSHAJP2454 {
		t.Fatal("verified JP24 5.4 profile rejected")
	}
	for _, mutate := range []func(){
		func() { s.firmware = "5.5.0" },
		func() { s.firmware = "5.4.0"; s.architecture = "armv7l" },
		func() { s.architecture = "aarch64"; s.abi = "gnueabihf" },
	} {
		mutate()
		if s.mediaLiveAvailable() {
			t.Fatal("unverified JP24 profile accepted")
		}
	}
}

func TestAdditionalAudioContainersRequireVerifiedLiveProfile(t *testing.T) {
	s := &server{mediaImportWrites: true, mediaImportLive: true, model: "JP24", firmware: "5.3.0", architecture: "aarch64", abi: "gnu"}
	for _, ext := range []string{"mp3", "WAV", "flac", "aiff"} {
		p := usbcopy.ImportPlan{Tracks: []usbcopy.PlannedTrack{{SourceRelative: "song." + ext}}}
		if s.mediaSupportedPlan(p) != (ext != "aiff") {
			t.Fatal("live format gate", ext)
		}
		s.mediaImportLive = false
		if s.mediaSupportedPlan(p) != (ext == "mp3") {
			t.Fatal("offline format gate expanded", ext)
		}
		s.mediaImportLive = true
		s.model = "JC11S"
		s.firmware = "5.3.0"
		s.architecture = "armv7l"
		s.abi = "gnueabihf"
		if s.mediaSupportedPlan(p) {
			t.Fatal("unverified profile accepted", ext)
		}
		s.model = "JP24"
		s.firmware = "5.3.0"
		s.architecture = "aarch64"
		s.abi = "gnu"
	}
}
