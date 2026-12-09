package streaming

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func fastSilence(t *testing.T) {
	t.Helper()
	oldS, oldP := airplay2Silence, silencePoll
	airplay2Silence, silencePoll = 60*time.Millisecond, 5*time.Millisecond
	airplay2Silent.Store(false)
	airplaySenderPaused.Store(false)
	t.Cleanup(func() {
		airplay2Silence, silencePoll = oldS, oldP
		airplay2Silent.Store(false)
		airplaySenderPaused.Store(false)
	})
}

func runWatch(t *testing.T, wait time.Duration, during func()) (stopped bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var s atomic.Bool
	done := make(chan struct{})
	go func() { watchSilence(ctx, func() { s.Store(true) }); close(done) }()
	time.Sleep(20 * time.Millisecond) // the watch has taken its count
	during()
	time.Sleep(wait)
	cancel()
	<-done
	return s.Load()
}

func TestWatchSilenceFallsBackWhenNoAudioComes(t *testing.T) {
	fastSilence(t)
	if !runWatch(t, 250*time.Millisecond, func() { airplayStarts.start() }) {
		t.Fatal("a sender that plays with no audio was not given up on")
	}
	if !airplay2Silent.Load() {
		t.Fatal("airplay2Silent not set")
	}
	if airplay2Missing() == "" {
		t.Fatal("AirPlay 2 should be kept off after a silent session")
	}
}

func TestWatchSilenceLeavesAPlayingSender(t *testing.T) {
	fastSilence(t)
	stopped := runWatch(t, 250*time.Millisecond, func() {
		airplayStarts.start()
		time.Sleep(5 * time.Millisecond)
		received(100)
	})
	if stopped || airplay2Silent.Load() {
		t.Fatal("a sender whose audio arrives was given up on")
	}
}

func TestWatchSilenceLeavesAPausedSender(t *testing.T) {
	fastSilence(t)
	stopped := runWatch(t, 250*time.Millisecond, func() {
		airplayStarts.start()
		airplaySenderPaused.Store(true)
	})
	if stopped {
		t.Fatal("a paused sender was given up on")
	}
}

func TestWatchSilenceIgnoresNoPlay(t *testing.T) {
	fastSilence(t)
	if runWatch(t, 250*time.Millisecond, func() {}) {
		t.Fatal("nothing played, nothing to give up on")
	}
}
