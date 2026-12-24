PROCESS SUPERVISOR & SCHEDULER
==============================

Requirements: Go 1.22.2 or newer and a web browser.
No third-party Go dependencies.

Run on Windows:
1. Extract this ZIP.
2. Open CMD or PowerShell inside the project folder.
3. Run: go run main.go web.go
4. Open http://127.0.0.1:8080

Or build an executable:
    go build -o supervisor.exe .
    .\supervisor.exe

Run tests:
    go test -v
An old supervisor.exe is deliberately not included because it would not contain the new algorithms.

HOW TO DEMONSTRATE
-------------------
The default worker has three example processes:
P1: burst 5 seconds, priority 2
P2: burst 2 seconds, priority 3
P3: burst 3 seconds, priority 1

Choose a scheduling algorithm and press Start.
FCFS:     P1 -> P2 -> P3
SJF:      P2 -> P3 -> P1
Priority: P3 -> P1 -> P2 (lower number means higher priority)

Each worker has its own ready queue and runs one child process at a time.
All jobs are submitted together in row order; ties preserve that order.
Each process is an actual OS child process that simulates its burst using a timer.
The algorithms control the application's launch order, not the OS CPU scheduler.
Different workers may run concurrently. Parallel mode preserves original behavior
(fixed five-second demo bursts; no scheduling).
The Gantt chart and metrics are ideal planned values for one launch per job
and zero arrival time; actual process overhead and automatic restarts are excluded.
Automatic restarts remain within the same job's turn (at most one per child).
Manual restart repeats the worker's queue with its original settings.
Stop cancels the running process via the pipe and skips remaining ready jobs.

GO FUNCTION GUIDE
-----------------
main.go:
fcfs(): FIFO queue copy
sjf(): stable ascending sort by burst
priorityScheduling(): stable ascending sort by priority
makeSchedule(): builds ordered schedule, planned Gantt intervals and metrics
runScheduled(): dispatches real child processes sequentially and updates job states
Original functions remain responsible for process creation, concurrency and shutdown.

web.go:
parseJobs(): validates burst and priority inputs
showSchedule(): returns synchronized JSON snapshot of a worker schedule
demoAction(): validates selected algorithm and starts a worker
runSlot(): selects parallel or scheduled execution

Checks: JavaScript syntax checked. Go unit tests supplied; the build/runtime
must be verified on a computer with the Go compiler installed.
