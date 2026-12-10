package bads

import (
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

type highCpu struct {
	base.TimedBad
	stopCh           chan int
	target           ranges.Range[int64] // millicores; picked from for each spell
}

type loadParams struct {
	sleep time.Duration
	run   time.Duration
	stop  bool
}

const BADPOD_CPU_REQUEST = "BADPOD_CPU_REQUEST"
const BADPOD_CPU_LIMIT = "BADPOD_CPU_LIMIT"

const TOTAL = 100 * time.Millisecond
const STEP = 1 * time.Millisecond

func init() {
	hc := highCpu{
		TimedBad: base.NewTimedBad("highCpu", "High CPU"),
	}
	addBad(&hc)

}

func (hc *highCpu) Go() {
	hc.TimedBad.Go(hc)
}

func (hc *highCpu) Verify() error {

	// The CPU load is steered by the container's measured CPU usage, so the
	// bad can't run without it.
	if _, err := getCpuUsage(); err != nil {
		return err
	}

	// Exactly one of "cpu" (Kubernetes notation), "percentCpuRequest" or
	// "percentCpuLimit". See resources.go.
	millicores, err := cpuTarget.resolve(hc.Config, getEnvInt)
	if err != nil {
		return err
	}

	hc.Target(millicores.Format(formatMillicores))
	hc.target = millicores
	return nil
}

func (hc *highCpu) BeBad() {
	hc.stopCh = make(chan int)
	go monitorCpu(int(hc.target.Pick()), hc)
}

func (hc *highCpu) BeGood() {
	hc.stopCh <- 1
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func dir(x int) int {
	if x < 0 {
		return -1
	}
	return 1
}

func monitorCpu(target int, hc *highCpu) {

	// check CPU every one second

	intervalTicker := time.NewTicker(1000 * time.Millisecond)

	// Calculate how many Goroutines we need
	// assuming that each Goroutine can handle
	// a max of 900m (millicpu)

	goRoutineCount := (target / 900) + 1

	// Calculate target CPU for each GoRoutine
	// and turn that into run & sleep durations

	perGoRoutineTarget := target / goRoutineCount
	run := TOTAL * time.Duration(perGoRoutineTarget) / 1000
	sleep := TOTAL - run

	hc.Note(events.LevelInfo, "starting CPU load", map[string]any{"target": formatMillicores(int64(target)),
		"goroutines": goRoutineCount, "run": run.String(), "sleep": sleep.String()})

	// Make a channel for each CPU generator
	// and start each one

	chs := make([]chan loadParams, goRoutineCount)

	for i := 0; i < len(chs); i++ {
		chs[i] = make(chan loadParams)
		go generateCpu(chs[i], sleep, run)
	}

	// Make sure the CPU generator's are stopped
	// when this method ends

	defer func() {
		for i := 0; i < len(chs); i++ {
			chs[i] <- loadParams{
				stop: true,
			}
		}
	}()

	tc := trackCpu{}
	tc.start()

	for {
		select {
		case <-hc.stopCh:
			{
				return
			}
		case <-intervalTicker.C:
			{
				avgCpu := tc.end()
				deltaCpu := target - avgCpu
				absDeltaCpu := abs(deltaCpu)

				if absDeltaCpu > target/100 {
					direction := dir(deltaCpu)
					if direction == 1 {
						run = min(run+STEP, TOTAL)
						sleep = max(sleep-STEP, 0)
					} else {
						run = max(run-STEP, 0)
						sleep = min(sleep+STEP, TOTAL)
					}

					hc.Note(events.LevelDebug, "adjusting CPU load", map[string]any{
						"averageCpu": formatMillicores(int64(avgCpu)), "deltaCpu": formatMillicores(int64(deltaCpu)),
						"run": run.String(), "sleep": sleep.String(),
					})

					for i := 0; i < len(chs); i++ {
						chs[i] <- loadParams{
							sleep: sleep,
							run:   run,
							stop:  false,
						}
					}

				} else {
					hc.Note(events.LevelDebug, "CPU load on target", map[string]any{
						"averageCpu": formatMillicores(int64(avgCpu)), "deltaCpu": formatMillicores(int64(deltaCpu)),
					})
				}

				tc.start()
			}
		}
	}
}

func generateCpu(params chan loadParams, sleep time.Duration, run time.Duration) {
	var x float64 = 1
	for {
		select {
		case p := <-params:
			if p.stop {
				return
			}
			sleep = p.sleep
			run = p.run
		default:
			startTime := time.Now()
			for time.Since(startTime) < run {
				for i := 0; i < 100000; i++ {
					x = x*x + 1
				}
			}
			time.Sleep(sleep)
		}
	}
}

// Since I abandoned averaging (note the 1 in the array below) this
// class can be simplified or removed.

type trackCpu struct {
	cpuHistory      [1]int
	cpuHistoryIndex int
	startCpu        int
	startTime       time.Time
	started         bool
}

func (tc *trackCpu) start() {
	if tc.started {
		panic("trackCpu start/end not called symetrically")
	}
	tc.started = true
	tc.startCpu, _ = getCpuUsage()
	tc.startTime = time.Now()
}

func (tc *trackCpu) end() int {
	if !tc.started {
		panic("trackCpu start/end not called symetrically")
	}
	tc.started = false
	endCpu, _ := getCpuUsage()
	deltaCpu := endCpu - tc.startCpu
	deltaTime := time.Since(tc.startTime).Nanoseconds()
	cpu := deltaCpu * 1000 / int(deltaTime)

	tc.cpuHistory[tc.cpuHistoryIndex] = cpu
	tc.cpuHistoryIndex++
	if tc.cpuHistoryIndex >= len(tc.cpuHistory) {
		tc.cpuHistoryIndex = 0
	}
	var avgCpu int = 0
	for i := 0; i < len(tc.cpuHistory); i++ {
		avgCpu += tc.cpuHistory[i]
	}
	avgCpu = avgCpu / len(tc.cpuHistory)
	return avgCpu
}
