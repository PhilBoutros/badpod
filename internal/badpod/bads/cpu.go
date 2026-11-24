package bads

import (
	"errors"
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"strings"
	"time"
)

type highCpu struct {
	base.NormalBad
	request          int
	limit            int
	stopCh           chan int
	targetMillicores int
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
	hc.NormalBad.Go(hc)
}

func (hc *highCpu) Verify() bool {

	req, err := getEnvInt(BADPOD_CPU_REQUEST)

	if err != nil {
		req = -1
		hc.LogWarn("failed to read environment variable %s with error %s", BADPOD_CPU_REQUEST, err)
	}

	hc.LogInfo("CPU request value is %d", req)

	lim, err := getEnvInt(BADPOD_CPU_LIMIT)

	if err != nil {
		lim = -1
		hc.LogWarn("failed to read environment variable %s with error %s", BADPOD_CPU_LIMIT, err)
	}

	hc.LogInfo("CPU limit value is %d", lim)

	target := getConfigNumber(hc.Config, "cpu", -1)
	if target == -1 {
		hc.LogWarn("the 'cpu' parameter must be set, bad disabled")
		return false
	}

	targetUnits := getConfigString(hc.Config, "cpuUnits", "c")

	millicores, err := getMillicores(target, targetUnits, req, lim)

	if err != nil {
		hc.LogWarn("%s", err)
		return false
	}

	hc.targetMillicores = millicores
	hc.request = req
	hc.limit = lim
	return true
}

func (hc *highCpu) BeBad() {
	hc.stopCh = make(chan int)
	go monitorCpu(hc.targetMillicores, hc)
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

	hc.LogDebug("Inital values - Gorountine Count: %d, Run: %v, Sleep: %v", goRoutineCount, run, sleep)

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

					hc.LogDebug("Average CPU %dm, Delta CPU: %dm, Run: %v, Sleep: %v", avgCpu, deltaCpu, run, sleep)

					for i := 0; i < len(chs); i++ {
						chs[i] <- loadParams{
							sleep: sleep,
							run:   run,
							stop:  false,
						}
					}

				} else {
					hc.LogDebug("Average CPU %dm, Delta CPU: %dm", avgCpu, deltaCpu)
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

type cpuUnits string

const (
	CpuUnits        cpuUnits = "C"
	MillicoresUnits cpuUnits = "M"
	CpuRequestUnits cpuUnits = "%R"
	CpuLimitUnits   cpuUnits = "%L"
)

func getMillicores(target float64, targetUnits string, request int, limit int) (int, error) {

	var millicores int
	switch cpuUnits(strings.ToUpper(targetUnits)) {
	case CpuUnits:
		millicores = int(target * 1000)
	case MillicoresUnits:
		millicores = int(target)
	case CpuRequestUnits:
		if request == -1 {
			return 0, errors.New("invalid value of 'cpuUnits' parameter, the 'CPU Request' value is not available, bad disabled")
		}
		millicores = request * int(target) / 100
	case CpuLimitUnits:
		if limit == -1 {
			return 0, errors.New("invalid value of 'cpuUnits' parameter, the 'CPU Limit' value is not available, bad disabled")
		}
		millicores = limit * int(target) / 100
	default:
		return 0, errors.New("invalid value of 'cpuUnits' parameter, bad disabled")
	}

	if millicores < 1 || millicores > 10000 {
		return 0, errors.New("CPU value must be between 1 and 10000 millicores, bad disabled")
	}

	return millicores, nil
}
