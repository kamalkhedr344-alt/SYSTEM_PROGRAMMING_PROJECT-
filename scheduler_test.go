package main

import (
    "context"
    "math"
    "net/http/httptest"
    "net/url"
    "reflect"
    "strings"
    "testing"
)

func TestSchedulingAlgorithms(t *testing.T) {
    jobs := []Job{{1, 5, 2}, {2, 2, 3}, {3, 3, 1}}
    cases := []struct {
        algorithm string
        order []int
        waiting float64
        turnaround float64
    }{
        {"fcfs", []int{1,2,3}, 4, 22.0/3},
        {"sjf", []int{2,3,1}, 7.0/3, 17.0/3},
        {"priority", []int{3,1,2}, 11.0/3, 7},
    }
    for _, c := range cases {
        t.Run(c.algorithm, func(t *testing.T) {
            plan := makeSchedule(c.algorithm, jobs)
            var order []int
            for i, j := range plan.Jobs {
                order = append(order, j.ID)
                if j.End-j.Start != j.Burst || (i > 0 && plan.Jobs[i-1].End != j.Start) {
                    t.Fatal("Invalid Gantt timeline")
                }
            }
            if !reflect.DeepEqual(order, c.order) {
                t.Fatalf("order %v, expected %v", order, c.order)
            }
            if math.Abs(plan.AverageWaiting-c.waiting) > 0.0001 ||
                math.Abs(plan.AverageTurnaround-c.turnaround) > 0.0001 {
                t.Fatalf("incorrect metrics: %+v", plan)
            }
        })
    }
    if jobs[0].ID != 1 || jobs[1].ID != 2 || jobs[2].ID != 3 {
        t.Fatal("Scheduling changed the original queue")
    }
}

func TestEqualValuesPreserveArrivalOrder(t *testing.T) {
    jobs := []Job{{3, 2, 1}, {1, 2, 1}, {2, 2, 1}}
    if !reflect.DeepEqual(sjf(jobs), jobs) || !reflect.DeepEqual(priorityScheduling(jobs), jobs) {
        t.Fatal("Ties must preserve arrival order")
    }
}

func TestCancelledQueue(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())
    cancel()
    runScheduled(ctx, 1, "never", "0", "fcfs", []Job{{1,1,1},{2,1,1}}, func(string,...any){})
    scheduleMu.Lock()
    defer scheduleMu.Unlock()
    for _, job := range schedules[0].Jobs {
        if job.State != "Cancelled" {
            t.Fatalf("Expected cancelled job, got %s", job.State)
        }
    }
}

func TestJobValidation(t *testing.T) {
    for _, value := range []string{"0","31","bad","2"} {
        form := url.Values{"burst1": {value}, "priority1": {"1"}}
        req := httptest.NewRequest("POST", "/start", strings.NewReader(form.Encode()))
        req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
        _, err := parseJobs(req, 1)
        if (value == "2") != (err == nil) {
            t.Fatalf("Unexpected validation for %s: %v", value, err)
        }
    }
}
