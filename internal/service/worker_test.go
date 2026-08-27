package service

import (
	"sync"
	"testing"
	"time"
)

func TestWorkerConcurrentStopWaitsForSameShutdown(t *testing.T) {
	svc := newTestService(t)
	worker := NewWorker(svc, time.Hour)
	worker.Start()

	const callers = 2
	start := make(chan struct{})
	returned := make(chan struct{}, callers)
	var ready sync.WaitGroup
	ready.Add(callers)

	for i := 0; i < callers; i++ {
		go func() {
			ready.Done()
			<-start
			worker.Stop()
			returned <- struct{}{}
		}()
	}

	ready.Wait()
	close(start)

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("neither concurrent Stop call returned after the worker was asked to stop")
	}

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("only 1 of 2 concurrent Stop calls returned after the worker finished")
	}

	select {
	case <-returned:
		t.Fatal("observed more Stop returns than calls")
	default:
	}
}
