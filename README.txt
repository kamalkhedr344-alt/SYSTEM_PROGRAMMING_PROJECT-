# Process Management and CPU Scheduling System

A System Programming project written in Go that demonstrates operating system concepts through process management, concurrent execution, CPU scheduling algorithms, and a local web server.

## Features

- Create and manage real child processes.
- Start, stop, and restart workers.
- Run processes concurrently using goroutines.
- Support up to 10 worker slots, with up to 10 processes or jobs per slot.
- Configure restart policies: Never, On Failure, and Always (maximum one automatic restart per process invocation).
- Simulate successful, failed, or random process exit results.
- Implement FCFS, SJF, and Priority scheduling.
- Calculate average waiting and turnaround times.
- Track job states and execution logs.
- Protect shared data using mutexes.
- Support graceful shutdown and automated testing.

## Project Structure

```text
.
├── main.go            # Process management and scheduling algorithms
├── web.go             # Entry point, HTTP server and worker management
├── scheduler_test.go  # Automated tests
├── web/               # Static frontend directory expected by the server
└── README.md          # Project documentation
```

## Scheduling Algorithms

| Algorithm | Description |
|---|---|
| FCFS | Executes jobs in their original arrival order. |
| SJF | Executes the job with the shortest burst time first. |
| Priority | Executes the job with the highest priority first (lower numerical value). |
| Parallel | Runs processes concurrently instead of using a sequential schedule. |

FCFS, SJF, and Priority are non-preemptive scheduling demonstrations. Equal burst times or priorities preserve original order. All jobs are assumed to arrive at time zero.

### Scheduling Metrics

- Waiting time = Start time − Arrival time
- Turnaround time = Completion time − Arrival time
- Average waiting time = Total waiting time / Number of jobs
- Average turnaround time = Total turnaround time / Number of jobs

The calculated schedule is theoretical and does not include process startup overhead or restart delays.

## System Programming Concepts

| Concept | Implementation |
|---|---|
| Process creation | `os/exec` and `cmd.Start()` |
| Process termination | Graceful shutdown and forced termination if necessary |
| Inter-process communication | OS pipes |
| Concurrency | Goroutines |
| Synchronization | `sync.Mutex` and `sync.WaitGroup` |
| Cancellation | `context.Context` |
| Communication between goroutines | Channels |
| Signal handling | `os/signal` |
| Process monitoring | `cmd.Wait()` and exit codes |
| Networking | Go HTTP server |

## Getting Started

### Requirements

- Go installed on your computer.
- A terminal or command prompt.
- A web browser for the frontend, if available.

### Run the Project

Open a terminal in the project directory and execute:

```bash
go run main.go web.go
```

The server listens at:

```text
http://127.0.0.1:8080
```

If the repository includes a Go module, you can also use `go run .`.

The server expects frontend files inside the `web/` directory. If these files are missing, the API remains available but the graphical interface will not be displayed.

Press `Ctrl+C` to shut down the server and cancel active workers.

## HTTP API

| Method | Endpoint | Description |
|---|---|---|
| POST | `/start?slot=1` | Start a worker slot. |
| POST | `/stop?slot=1` | Stop a worker slot. |
| POST | `/restart?slot=1` | Restart a worker slot. |
| GET | `/status?slot=1` | Retrieve worker status. |
| GET | `/logs` | Retrieve execution logs. |
| GET | `/schedule?slot=1` | Retrieve scheduling information in JSON. |

### Example: Start an SJF Schedule

```bash
curl -X POST 'http://127.0.0.1:8080/start?slot=1' -d 'policy=never&result=success&count=3&algorithm=sjf&burst1=5&priority1=2&burst2=2&priority2=3&burst3=3&priority3=1'
```

Retrieve the schedule:

```bash
curl 'http://127.0.0.1:8080/schedule?slot=1'
```

## Automated Testing

Run the tests using:

```bash
go test -v main.go web.go scheduler_test.go
```

Check for data races in the tested execution paths:

```bash
go test -race main.go web.go scheduler_test.go
```

The test file verifies:

- Correct scheduling order and timing calculations.
- Stable ordering for equal burst times and priorities.
- Cancellation of pending jobs.
- Burst-time input validation.

The tests are separate from normal application execution and do not cover every feature or HTTP endpoint.

## Technologies Used

- Go (Golang)
- Go standard library
- HTTP and JSON
- Operating system processes and pipes
- Go testing framework

## Project Objective

The objective of this project is to demonstrate how operating system concepts such as process creation, scheduling, synchronization, concurrency, and process termination can be implemented in a practical application using Go.

This is an educational scheduling demonstration, not a replacement for the operating system's actual CPU scheduler.
