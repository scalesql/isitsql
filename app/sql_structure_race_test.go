package app

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/scalesql/isitsql/internal/metricvaluering"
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

// The home page renders clones from CloneOne and reads the SQL/sec value
// while the poller writes the "sql" metric.  The clone must carry the value
// so the page never reads the poller's Metrics map.
func TestCloneOneSqlPerSecondWhilePolling(t *testing.T) {
	wr := &SqlServerWrapper{}
	wr.MapKey = "test"
	wr.Metrics = make(map[string]Metric)
	sl := &ServerList{Servers: map[string]*SqlServerWrapper{"test": wr}}

	enqueue := func(i int64) {
		wr.Lock()
		v := wr.Metrics["sql"]
		v.V2.Enqueue(&metricvaluering.MetricValue{ValuePerSecond: i})
		wr.Metrics["sql"] = v
		wr.Metrics[fmt.Sprintf("metric-%d", i%200)] = Metric{}
		wr.Unlock()
	}
	enqueue(42)

	stop := make(chan struct{})
	var poller, readers sync.WaitGroup

	// the poller
	poller.Add(1)
	go func() {
		defer poller.Done()
		var i int64 = 100
		for {
			select {
			case <-stop:
				return
			default:
			}
			enqueue(i)
			i++
		}
	}()

	// the readers
	for r := 0; r < 4; r++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for i := 0; i < 500; i++ {
				s, ok := sl.CloneOne("test")
				if !ok {
					t.Errorf("CloneOne: not found")
					return
				}
				_ = s.GetLastSqlPerSecondString()
				_ = SqlServerArray{s}.getTotal()
			}
		}()
	}

	readers.Wait()
	close(stop)
	poller.Wait()

	enqueue(7)
	s, ok := sl.CloneOne("test")
	assert.True(t, ok)
	assert.Equal(t, int64(7), s.GetLastSqlPerSecond())
	assert.Equal(t, int64(7), wr.CloneSqlServer().SqlPerSecond)
}

// SortKeys replaces SortedKeys while pages read it through GetSortedKeys.
func TestGetSortedKeysWhileSorting(t *testing.T) {
	sl := &ServerList{Servers: make(map[string]*SqlServerWrapper)}
	for i := 0; i < 20; i++ {
		wr := &SqlServerWrapper{}
		wr.MapKey = fmt.Sprintf("key-%02d", i)
		wr.FriendlyName = fmt.Sprintf("server-%02d", 19-i)
		sl.Servers[wr.MapKey] = wr
	}

	stop := make(chan struct{})
	var sorter, readers sync.WaitGroup

	sorter.Add(1)
	go func() {
		defer sorter.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			sl.SortKeys()
		}
	}()

	for r := 0; r < 4; r++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for i := 0; i < 500; i++ {
				for _, k := range sl.GetSortedKeys() {
					_ = k
				}
			}
		}()
	}

	readers.Wait()
	close(stop)
	sorter.Wait()

	sl.SortKeys()
	keys := sl.GetSortedKeys()
	assert.Len(t, keys, 20)
	assert.NotContains(t, keys, "")
}
