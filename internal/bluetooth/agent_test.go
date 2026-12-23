package bluetooth

import (
	"sync"
	"testing"
)

func testAgent() *agent {
	return New(func(string, any) {}).agent
}

// Answering a prompt just as BlueZ cancels it must not send on a closed channel.
func TestRespondDuringCancel(t *testing.T) {
	a := testAgent()
	for range 2000 {
		a.mu.Lock()
		a.pending["p1"] = make(chan pairingAnswer, 1)
		a.mu.Unlock()
		var wg sync.WaitGroup
		wg.Go(func() { a.respond("p1", true, "") })
		wg.Go(a.cancelAll)
		wg.Wait()
	}
}

func TestRespond(t *testing.T) {
	a := testAgent()
	ch := make(chan pairingAnswer, 1)
	a.pending["p1"] = ch
	a.respond("unknown", true, "0")
	a.respond("p1", true, "1234")
	a.respond("p1", false, "") // A second answer is ignored.
	if got := <-ch; got != (pairingAnswer{accept: true, value: "1234"}) {
		t.Errorf("answer = %+v", got)
	}
}
