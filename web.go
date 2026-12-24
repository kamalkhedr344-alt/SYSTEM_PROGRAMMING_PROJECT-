package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"time"
)

type demoSlot struct {
	cancel  context.CancelFunc
	done    chan struct{}
	restart bool
}

var (
	demoMu       sync.Mutex
	slots        [10]demoSlot
	shuttingDown bool
	runNumber    int

	logMu    sync.Mutex
	demoLogs []string
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "--demo-worker" {
		burst, err := strconv.Atoi(os.Args[3])
		if err != nil || burst < 1 || burst > 30 {
			os.Exit(2)
		}
		signal.Ignore(os.Interrupt)
		demoWorker(os.Args[2], burst)
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/start", demoAction)
	mux.HandleFunc("/stop", demoAction)
	mux.HandleFunc("/restart", demoAction)
	mux.HandleFunc("/status", showStatus)
	mux.HandleFunc("/logs", showLogs)
	mux.HandleFunc("/schedule", showSchedule)
	mux.Handle("/", http.FileServer(http.Dir("web")))

	server := &http.Server{
		Addr:    "127.0.0.1:8080",
		Handler: mux,
	}

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	log.Println("Open http://127.0.0.1:8080")

	select {
	case err := <-serverErr:
		log.Printf("Web server stopped: %v", err)
		return
	case <-interrupt:
		log.Println("Supervisor shutdown requested")
	}

	demoMu.Lock()
	shuttingDown = true
	var active []chan struct{}
	for i := range slots {
		slot := &slots[i]
		if slot.cancel != nil {
			slot.restart = false
			active = append(active, slot.done)
			slot.cancel()
		}
	}
	demoMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	shutdownErr := server.Shutdown(ctx)
	if shutdownErr != nil {
		log.Printf("Web server shutdown: %v", shutdownErr)
	}

	for _, done := range active {
		select {
		case <-done:
		case <-ctx.Done():
			log.Println("Timed out waiting for the demo workers")
			return
		}
	}

	if shutdownErr == nil {
		log.Println("Supervisor shut down cleanly")
	}
}

func slotNumber(w http.ResponseWriter, r *http.Request) (int, bool) {
	number, err := strconv.Atoi(r.URL.Query().Get("slot"))
	if err != nil || number < 1 || number > len(slots) {
		message := fmt.Sprintf("Choose a worker from 1 to %d.", len(slots))
		http.Error(w, message, http.StatusBadRequest)
		return 0, false
	}
	return number, true
}

func demoAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Use POST for worker actions.", http.StatusMethodNotAllowed)
		return
	}

	number, ok := slotNumber(w, r)
	if !ok {
		return
	}

	var policy, exitCode string
	var count int
	var algorithm string
	var jobs []Job
	if r.URL.Path == "/start" {
		policy = r.FormValue("policy")
		switch policy {
		case "never", "on-failure", "always":
		default:
			http.Error(w, "Choose a valid restart policy.", http.StatusBadRequest)
			return
		}

		switch r.FormValue("result") {
		case "success":
			exitCode = "0"
		case "failure":
			exitCode = "1"
		case "random":
			exitCode = "random"
		default:
			http.Error(w, "Choose a valid demo result.", http.StatusBadRequest)
			return
		}

		var err error
		count, err = strconv.Atoi(r.FormValue("count"))
		if err != nil || count < 1 || count > 10 {
			http.Error(w, "Choose 1 to 10 processes per worker.", http.StatusBadRequest)
			return
		}
		algorithm = r.FormValue("algorithm")
		if algorithm == "" {
			algorithm = "parallel"
		}
		switch algorithm {
		case "parallel":
		case "fcfs", "sjf", "priority":
			jobs, err = parseJobs(r, count)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		default:
			http.Error(w, "Choose a valid scheduling algorithm.", http.StatusBadRequest)
			return
		}
	}

	demoMu.Lock()
	defer demoMu.Unlock()

	if shuttingDown {
		http.Error(w, "The supervisor is shutting down.", http.StatusServiceUnavailable)
		return
	}

	slot := &slots[number-1]

	switch r.URL.Path {
	case "/start":
		if slot.cancel != nil {
			http.Error(w, "This worker is already running.", http.StatusConflict)
			return
		}

		allIdle := true
		for i := range slots {
			if slots[i].cancel != nil {
				allIdle = false
				break
			}
		}

		if allIdle {
			runNumber++
			demoLogf("────────── Run %d ──────────", runNumber)
		}

		ctx, cancel := context.WithCancel(context.Background())
		slot.cancel = cancel
		slot.done = make(chan struct{})
		go runSlot(number, slot, ctx, cancel, policy, exitCode, count, algorithm, jobs)

	case "/stop", "/restart":
		if slot.cancel == nil {
			http.Error(w, "This worker is idle.", http.StatusConflict)
			return
		}

		slot.restart = r.URL.Path == "/restart"
		slot.cancel()
	}

	w.WriteHeader(http.StatusAccepted)
}

func runSlot(
	number int,
	slot *demoSlot,
	ctx context.Context,
	cancel context.CancelFunc,
	policy string,
	exitCode string,
	count int,
	algorithm string,
	jobs []Job,
) {
	logf := func(format string, args ...any) {
		message := fmt.Sprintf(format, args...)
		demoLogf("Worker %d | %s", number, message)
	}

	for {
		if algorithm == "parallel" {
			scheduleMu.Lock()
			schedules[number-1] = Schedule{Algorithm: "parallel"}
			scheduleMu.Unlock()
			runDemo(ctx, policy, exitCode, count, logf)
		} else {
			runScheduled(ctx, number, policy, exitCode, algorithm, jobs, logf)
		}

		demoMu.Lock()
		cancel()

		if shuttingDown || !slot.restart {
			close(slot.done)
			*slot = demoSlot{}
			demoMu.Unlock()
			return
		}

		slot.restart = false
		ctx, cancel = context.WithCancel(context.Background())
		slot.cancel = cancel
		demoMu.Unlock()

		logf("Starting a fresh run after manual restart")
	}
}

func showStatus(w http.ResponseWriter, r *http.Request) {
	number, ok := slotNumber(w, r)
	if !ok {
		return
	}

	demoMu.Lock()
	running := slots[number-1].cancel != nil
	demoMu.Unlock()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	if running {
		fmt.Fprint(w, "Demo running")
		return
	}
	fmt.Fprint(w, "Idle")
}

func demoLogf(format string, args ...any) {
	message := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))

	logMu.Lock()
	demoLogs = append(demoLogs, message)
	logMu.Unlock()

	log.Println(message)
}

func showLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	logMu.Lock()
	lines := append([]string(nil), demoLogs...)
	logMu.Unlock()

	fmt.Fprint(w, strings.Join(lines, "\n"))
}


func parseJobs(r *http.Request, count int) ([]Job, error) {
	jobs := make([]Job, 0, count)
	for i := 1; i <= count; i++ {
		burst, err := strconv.Atoi(r.FormValue(fmt.Sprintf("burst%d", i)))
		if err != nil || burst < 1 || burst > 30 {
			return nil, fmt.Errorf("Process %d: burst must be 1–30 seconds.", i)
		}
		priority, err := strconv.Atoi(r.FormValue(fmt.Sprintf("priority%d", i)))
		if err != nil || priority < 1 || priority > 10 {
			return nil, fmt.Errorf("Process %d: priority must be 1–10.", i)
		}
		jobs = append(jobs, Job{ID: i, Burst: burst, Priority: priority})
	}
	return jobs, nil
}

func showSchedule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Use GET.", http.StatusMethodNotAllowed)
		return
	}
	number, ok := slotNumber(w, r)
	if !ok {
		return
	}

	scheduleMu.Lock()
	plan := schedules[number-1]
	plan.Jobs = append([]ScheduledJob(nil), plan.Jobs...)
	scheduleMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(plan)
}
