package bads

import (
	base "main/bads/base"
	"time"

	"github.com/inhies/go-bytesize"
	"github.com/rs/zerolog/log"
)

type highCpu struct {
	base.NormalBad
	request int
	limit   int
	stopCh  chan int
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
		NormalBad: base.NewNormalBad("highCpu", "High CPU"),
	}
	addBad(&hc)

}

func (hc *highCpu) Go() {

	req, err := getEnvInt(BADPOD_CPU_REQUEST)

	if err != nil {
		req = 0
		hc.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_REQUEST, err)
	}

	hc.LogInfo("CPU request value is %s", bytesize.New(float64(req)))
	hc.request = req

	lim, err := getEnvInt(BADPOD_CPU_LIMIT)

	if err != nil {
		lim = 0
		hc.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_LIMIT, err)
	}

	hc.LogInfo("CPU limit value is %s", bytesize.New(float64(lim)))
	hc.limit = lim

	hc.NormalBad.Go(hc)
}

func (hc *highCpu) Verify() {
}

func (hc *highCpu) BeBad() {
	target := getConfigInt(hc.Config, "cpu", 500)
	hc.stopCh = make(chan int)
	go monitorCpu(target, hc.stopCh)
}

func (hc *highCpu) BeGood() {
	hc.stopCh <- 1
}

func getCpuUsage() (int, error) {
	return getFileInt(`/sys/fs/cgroup/cpuacct/cpuacct.usage`)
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

func monitorCpu(target int, stop chan int) {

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

	log.Debug().Msgf("Inital values - Gorountine Count: %d, Run: %v, Sleep: %v", goRoutineCount, run, sleep)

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
		case <-stop:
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
						run = run + STEP
						sleep = sleep - STEP
					} else {
						run = run - STEP
						sleep = sleep + STEP
					}

					log.Debug().Msgf("Average CPU %dm, Delta CPU: %dm, Run: %v, Sleep: %v", avgCpu, deltaCpu, run, sleep)

					for i := 0; i < len(chs); i++ {
						chs[i] <- loadParams{
							sleep: sleep,
							run:   run,
							stop:  false,
						}
					}

				} else {
					log.Debug().Msgf("Average CPU %dm, Delta CPU: %dm", avgCpu, deltaCpu)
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
