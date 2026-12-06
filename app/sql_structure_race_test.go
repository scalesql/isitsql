package app

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The poller writes to the Metrics map in place while pages marshal the
// server.  marshalLocked must be safe against that.  Marshalling a clone
// from CloneSqlServer here instead is a "concurrent map" fatal error.
func TestMarshalLockedWhilePolling(t *testing.T) {
	wr := &SqlServerWrapper{}
	wr.MapKey = "test"
	wr.ServerName = "TEST"
	wr.Metrics = make(map[string]Metric)
	for i := 0; i < 50; i++ {
		wr.Metrics[fmt.Sprintf("metric-%d", i)] = Metric{}
	}

	stop := make(chan struct{})
	var poller, readers sync.WaitGroup

	// the poller
	poller.Add(1)
	go func() {
		defer poller.Done()
		i := 0
		for {
			select {
			case <-stop:
				return
			default:
			}
			wr.Lock()
			wr.Metrics[fmt.Sprintf("metric-%d", i%200)] = Metric{Accumulating: i%2 == 0}
			wr.LastPollTime = time.Now()
			wr.Unlock()
			i++
		}
	}()

	// the readers
	for r := 0; r < 4; r++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for i := 0; i < 500; i++ {
				indent := ""
				if i%2 == 0 {
					indent = "    "
				}
				bb, err := wr.marshalLocked(indent)
				if err != nil || len(bb) == 0 {
					t.Errorf("marshalLocked: %v", err)
					return
				}
			}
		}()
	}

	time.Sleep(10 * time.Millisecond)
	bb, err := wr.marshalLocked("")
	assert.NoError(t, err)
	var back map[string]any
	assert.NoError(t, json.Unmarshal(bb, &back))
	assert.Equal(t, "TEST", back["server_name"])

	// wait for the readers and then stop the poller
	readers.Wait()
	close(stop)
	poller.Wait()
}
