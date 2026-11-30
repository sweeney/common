package mqtt

import (
	"sync"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// doneToken is a paho.Token that has already completed successfully.
type doneToken struct{}

func (doneToken) Wait() bool                     { return true }
func (doneToken) WaitTimeout(time.Duration) bool { return true }
func (doneToken) Done() <-chan struct{}          { c := make(chan struct{}); close(c); return c }
func (doneToken) Error() error                   { return nil }

// orderClient records publishes in the order they are made. A publish of
// the payload in block waits for release, standing in for a slow broker ack.
type orderClient struct {
	paho.Client // unused methods; calling one panics
	block       string
	started     chan struct{}
	release     chan struct{}
	mu          sync.Mutex
	got         []string
}

func (c *orderClient) Publish(_ string, _ byte, _ bool, payload interface{}) paho.Token {
	s := string(payload.([]byte))
	c.mu.Lock()
	c.got = append(c.got, s)
	c.mu.Unlock()
	if s == c.block {
		close(c.started)
		<-c.release
	}
	return doneToken{}
}

// A message published while the buffer is being replayed after a connect
// must go out after the buffered ones, not overtake them.
func TestLivePublishDuringReplayWaitsForTheBuffer(t *testing.T) {
	c := &orderClient{block: "buffered-1", started: make(chan struct{}), release: make(chan struct{})}
	p := &RealPublisher{client: c, topic: "t/events", systemTopic: "t/system", buf: newRingBuffer(100)}

	for _, s := range []string{"buffered-1", "buffered-2"} {
		if err := p.publishEventPayload([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}

	replayed := make(chan struct{})
	go func() { p.onConnect(nil); close(replayed) }()
	<-c.started // the replay is waiting on the first buffered message's ack

	if err := p.publishEventPayload([]byte("live")); err != nil {
		t.Fatal(err)
	}
	close(c.release)
	<-replayed

	c.mu.Lock()
	defer c.mu.Unlock()
	want := []string{"buffered-1", "buffered-2", "live"}
	if len(c.got) != len(want) {
		t.Fatalf("published %q, want %q", c.got, want)
	}
	for i := range want {
		if c.got[i] != want[i] {
			t.Fatalf("published %q, want %q", c.got, want)
		}
	}
}

// A connection lost during the replay stops it: what was published meanwhile
// stays buffered for the next connect, and the publisher isn't left replaying.
func TestReplayStopsWhenTheConnectionIsLost(t *testing.T) {
	c := &orderClient{block: "buffered-1", started: make(chan struct{}), release: make(chan struct{})}
	p := &RealPublisher{client: c, topic: "t/events", systemTopic: "t/system", buf: newRingBuffer(100)}
	if err := p.publishEventPayload([]byte("buffered-1")); err != nil {
		t.Fatal(err)
	}

	replayed := make(chan struct{})
	go func() { p.onConnect(nil); close(replayed) }()
	<-c.started

	p.onConnectionLost(nil, nil)
	if err := p.publishEventPayload([]byte("while-down")); err != nil {
		t.Fatal(err)
	}
	close(c.release)
	<-replayed

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.replaying {
		t.Error("still replaying after the connection was lost")
	}
	if left := p.buf.drainAll(); len(left) != 1 || string(left[0].payload) != "while-down" {
		t.Errorf("buffer holds %v, want only while-down", left)
	}
}
