// SAA vs WF parity: heartbeat timeout triggers retry; next attempt sees prior failure.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// hbAttempts records activity.Attempt at each on-worker entry (WFA and SAA runs are sequential).
var (
	hbMu     sync.Mutex
	hbWf     []int32
	hbSaa    []int32
	currentH string
)

func setMode(m string) {
	hbMu.Lock()
	defer hbMu.Unlock()
	currentH = m
	if m == "wf" {
		hbWf = nil
	} else {
		hbSaa = nil
	}
}

func logEntry(attempt int32) {
	hbMu.Lock()
	defer hbMu.Unlock()
	if currentH == "wf" {
		hbWf = append(hbWf, attempt)
	} else {
		hbSaa = append(hbSaa, attempt)
	}
}

func Heartbeater(ctx context.Context) (string, error) {
	inf := activity.GetInfo(ctx)
	logEntry(inf.Attempt)
	if inf.Attempt == 1 {
		time.Sleep(3 * time.Second)
		return "", errors.New("should not reach")
	}
	if inf.Attempt == 2 {
		time.Sleep(200 * time.Millisecond)
		activity.RecordHeartbeat(ctx, "hb")
		return "ok", nil
	}
	return "", errors.New("bad attempt")
}

func hbWF(ctx workflow.Context) (string, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		HeartbeatTimeout:    1 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    100 * time.Millisecond,
			MaximumAttempts:    3,
			BackoffCoefficient: 1,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var s string
	if err := workflow.ExecuteActivity(ctx, Heartbeater).Get(ctx, &s); err != nil {
		return "", err
	}
	return s, nil
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial:", err)
	}
	return c
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-heartbeat_timeout_retry-%s", u)
	wfID := "saa-parity-hbto-wf-" + u
	actID := "saa-hbto-" + u
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Heartbeater)
	w.RegisterWorkflow(hbWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	setMode("wf")
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, hbWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var wfOut string
	if err := we.Get(ctx, &wfOut); err != nil || wfOut != "ok" {
		fmt.Println("MISMATCH: wf", err, wfOut)
		os.Exit(1)
	}
	hbMu.Lock()
	wfc := append([]int32(nil), hbWf...)
	hbMu.Unlock()
	if len(wfc) < 2 || wfc[0] != 1 || wfc[1] != 2 {
		fmt.Println("MISMATCH: expected on-worker attempts [1,2] for wf, got", wfc)
		os.Exit(1)
	}

	setMode("saa")
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 10 * time.Second,
		HeartbeatTimeout:    1 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    100 * time.Millisecond,
			MaximumAttempts:    3,
			BackoffCoefficient: 1,
		},
	}, Heartbeater)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var saaOut string
	if err := h.Get(ctx, &saaOut); err != nil || saaOut != "ok" {
		fmt.Println("MISMATCH: saa Get", err, saaOut)
		os.Exit(1)
	}
	hbMu.Lock()
	saac := append([]int32(nil), hbSaa...)
	hbMu.Unlock()
	if len(saac) < 2 || saac[0] != 1 || saac[1] != 2 {
		fmt.Println("MISMATCH: expected on-worker attempts [1,2] for saa, got", saac)
		os.Exit(1)
	}
	d, err := h.Describe(ctx, client.DescribeActivityOptions{})
	if err != nil {
		log.Fatalln("Describe:", err)
	}
	if d.Attempt < 2 {
		fmt.Println("MISMATCH: SAA describe attempt <2", d.Attempt)
		os.Exit(1)
	}
	fmt.Println("PASS")
}
