package main

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func demoWorker(exitCode string, burst int) {
	stopRequested := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(stopRequested)
	}()

	timer := time.NewTimer(time.Duration(burst) * time.Second)
	defer timer.Stop()

	select {
	case <-stopRequested:
		// Simulate finishing pending work before exiting.
		time.Sleep(500 * time.Millisecond)
	case <-timer.C:
		if exitCode == "1" {
			os.Exit(1)
		}
	}
}

func runDemo(ctx context.Context, policy, exitCode string, count int, logf func(string, ...any)) {
	var wg sync.WaitGroup

	for i := 1; i <= count; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			runProcess(ctx, policy, exitCode, 5, func(format string, args ...any) {
				logf("Process %d | "+format, append([]any{n}, args...)...)
			})
		}(i)
	}

	wg.Wait()
}

func runProcess(ctx context.Context, policy, exitCode string, burst int, logf func(string, ...any)) {
	const maxRestarts = 1

	executable, err := os.Executable()
	if err != nil {
		logf("Could not locate the demo executable: %v", err)
		return
	}

	for restarts := 0; ; restarts++ {
		if ctx.Err() != nil {
			return
		}

		input, stopSignal, err := os.Pipe()
		if err != nil {
			logf("Could not create the shutdown pipe: %v", err)
			return
		}

		// "random" picks a fresh success/failure for every launch, including restarts.
		result := exitCode
		if exitCode == "random" {
			result = strconv.Itoa(rand.Intn(2))
		}

		cmd := exec.Command(executable, "--demo-worker", result, strconv.Itoa(burst))
		cmd.Stdin = input

		if err := cmd.Start(); err != nil {
			input.Close()
			stopSignal.Close()
			logf("Could not start the process: %v", err)
			return
		}

		input.Close()
		if exitCode == "random" {
			logf("Started process with PID %d (random demo result: %s)", cmd.Process.Pid, map[string]string{"0": "success", "1": "failure"}[result])
		} else {
			logf("Started process with PID %d", cmd.Process.Pid)
		}

		exited := make(chan error, 1)
		go func() {
			exited <- cmd.Wait()
		}()

		select {
		case err = <-exited:
			stopSignal.Close()
		case <-ctx.Done():
			logf("Graceful shutdown requested for PID %d", cmd.Process.Pid)
			stopSignal.Close()
			waitForShutdown(cmd, exited, logf)
			return
		}

		if err == nil {
			logf("Process exited successfully with code 0")
		} else if exitErr, ok := err.(*exec.ExitError); ok {
			logf("Process failed with exit code %d", exitErr.ExitCode())
		} else {
			logf("Could not wait for the process: %v", err)
			return
		}

		switch {
		case ctx.Err() != nil:
			return
		case policy == "never":
			logf("Automatic restart is disabled")
			return
		case policy == "on-failure" && err == nil:
			logf("Successful exit, no automatic restart")
			return
		case restarts >= maxRestarts:
			logf("Restart limit reached")
			return
		}

		logf("Restarting process automatically...")
	}
}

func waitForShutdown(cmd *exec.Cmd, exited <-chan error, logf func(string, ...any)) {
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()

	select {
	case err := <-exited:
		if err != nil {
			logf("Process exited during shutdown with an error: %v", err)
		} else {
			logf("Process stopped cleanly")
		}
	case <-timer.C:
		logf("Shutdown timed out; terminating PID %d", cmd.Process.Pid)
		if err := cmd.Process.Kill(); err != nil {
			logf("Could not terminate the process: %v", err)
		}
		<-exited
	}
}

// Job describes a child process in the ready queue.
type Job struct {
	ID int `json:"id"`
	Burst int `json:"burst"`
	Priority int `json:"priority"`
}

// FCFS preserves submission order (all jobs arrive together).
func fcfs(jobs []Job) []Job {
	return append([]Job(nil), jobs...)
}

// SJF selects the shortest requested burst first, preserving arrival order for ties.
func sjf(jobs []Job) []Job {
	queue := fcfs(jobs)
	sort.SliceStable(queue, func(i, j int) bool {
		return queue[i].Burst < queue[j].Burst
	})
	return queue
}

// Priority scheduling uses smaller numbers for higher priority; ties are FIFO.
func priorityScheduling(jobs []Job) []Job {
	queue := fcfs(jobs)
	sort.SliceStable(queue, func(i, j int) bool {
		return queue[i].Priority < queue[j].Priority
	})
	return queue
}

type ScheduledJob struct {
	Job
	State string `json:"state"`
	Start int `json:"start"`
	End int `json:"end"`
}

type Schedule struct {
	Algorithm string `json:"algorithm"`
	Jobs []ScheduledJob `json:"jobs"`
	AverageWaiting float64 `json:"averageWaiting"`
	AverageTurnaround float64 `json:"averageTurnaround"`
}

var scheduleMu sync.Mutex
var schedules [10]Schedule

// All jobs are ready at time zero. The timeline is theoretical (one launch per job).
func makeSchedule(algorithm string, jobs []Job) Schedule {
	var queue []Job
	switch algorithm {
	case "fcfs":
		queue = fcfs(jobs)
	case "sjf":
		queue = sjf(jobs)
	case "priority":
		queue = priorityScheduling(jobs)
	}
	plan := Schedule{Algorithm: algorithm}
	elapsed := 0
	for _, job := range queue {
		plan.Jobs = append(plan.Jobs, ScheduledJob{Job: job, State: "Ready", Start: elapsed, End: elapsed + job.Burst})
		plan.AverageWaiting += float64(elapsed)
		elapsed += job.Burst
		plan.AverageTurnaround += float64(elapsed)
	}
	if len(queue) > 0 {
		plan.AverageWaiting /= float64(len(queue))
		plan.AverageTurnaround /= float64(len(queue))
	}
	return plan
}

// Publish a fresh independent queue for this worker. Run only one supervised
// child at a time; automatic restarts stay in that job's turn.
func runScheduled(ctx context.Context, number int, policy, exitCode, algorithm string, jobs []Job, logf func(string, ...any)) {
	plan := makeSchedule(algorithm, jobs)
	scheduleMu.Lock()
	published := plan
	published.Jobs = append([]ScheduledJob(nil), plan.Jobs...)
	schedules[number-1] = published
	scheduleMu.Unlock()

	var order []string
	for _, job := range plan.Jobs {
		order = append(order, fmt.Sprintf("P%d", job.ID))
	}
	logf("Schedule %s | Queue: %s", strings.ToUpper(algorithm), strings.Join(order, " → "))
	for i, job := range plan.Jobs {
		scheduleMu.Lock()
		if ctx.Err() != nil {
			for k := i; k < len(plan.Jobs); k++ {
				schedules[number-1].Jobs[k].State = "Cancelled"
			}
			scheduleMu.Unlock()
			logf("Schedule cancelled; remaining ready jobs will not start")
			return
		}
		schedules[number-1].Jobs[i].State = "Running"
		scheduleMu.Unlock()
		logf("Schedule dispatch P%d | Burst %ds | Priority %d", job.ID, job.Burst, job.Priority)
		runProcess(ctx, policy, exitCode, job.Burst, func(format string, args ...any) {
			logf("Process %d | "+format, append([]any{job.ID}, args...)...)
		})
		scheduleMu.Lock()
		if ctx.Err() != nil {
			schedules[number-1].Jobs[i].State = "Cancelled"
		} else {
			schedules[number-1].Jobs[i].State = "Finished"
		}
		scheduleMu.Unlock()
	}
	if ctx.Err() != nil {
		logf("Schedule cancelled")
	} else {
		logf("Schedule finished")
	}
}
