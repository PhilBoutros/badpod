package bads

/*
#include <stdlib.h>
*/
import "C"

import (
	base "main/bads/base"

	"github.com/inhies/go-bytesize"
	"golang.org/x/sys/unix"
)

type highMemory struct {
	base.NormalBad
	request       int
	limit         int
	data          []byte
	dataAllocated bool
}

const BADPOD_MEMORY_REQUEST = "BADPOD_MEMORY_REQUEST"
const BADPOD_MEMORY_LIMIT = "BADPOD_MEMORY_LIMIT"

func init() {
	hm := highMemory{
		NormalBad: base.NewNormalBad("highMemory", "High Memory"),
	}
	addBad(&hm)

}

func (hm *highMemory) Go() {

	req, err := getEnvInt(BADPOD_MEMORY_REQUEST)

	if err != nil {
		req = 0
		hm.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_REQUEST, err)
	}

	hm.LogInfo("memory request value is %s", bytesize.New(float64(req)))
	hm.request = req

	lim, err := getEnvInt(BADPOD_MEMORY_LIMIT)

	if err != nil {
		lim = 0
		hm.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_LIMIT, err)
	}

	hm.LogInfo("memory limit value is %s", bytesize.New(float64(lim)))
	hm.limit = lim

	hm.NormalBad.Go(hm)
}

func (hm *highMemory) Verify() {
}

func (hm *highMemory) BeBad() {

	hm.dataAllocated = false

	units := getConfigString(hm.Config, "units", "%R")
	value := getConfigInt(hm.Config, "value", 0)

	if value <= 0 {
		hm.LogWarn("config.value must be greater than 0")
		return
	}

	var target int

	switch units {
	case "MB":
		target = value * 1000 * 1024
	case "%R":
		target = hm.request * 100 / value
	case "%L":
		target = hm.limit * 100 / value
	default:
		hm.LogWarn("config.units must one of 'MB', '%R', '%L'")
		return
	}

	current, err := getCurrentMemory()

	if err != nil {
		hm.LogWarn("unable to retrieve the current memory usage, %s", err)
		return
	}

	delta := target - current

	if delta <= 0 {
		hm.LogWarn("memory usage already above the target of %d", target)
		return
	}

	deltaBs := bytesize.New(float64(delta))
	targetBs := bytesize.New(float64(target))

	hm.LogInfo("allocating additional %s to achieve a target of %s", deltaBs, targetBs)

	data, err := unix.Mmap(-1, 0, delta, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)

	if err != nil {
		hm.LogWarn("error allocating using mmap - %s", err)
		return
	}

	for i := 0; i < delta; i++ {
		data[i] = 123
	}

	hm.data = data
	hm.dataAllocated = true
}

func (hm *highMemory) BeGood() {
	hm.LogInfo("freeing additional bytes")
	if hm.dataAllocated {
		unix.Munmap(hm.data)
		hm.dataAllocated = false
	}
}

func getCurrentMemory() (int, error) {
	return getFileInt(`/sys/fs/cgroup/memory/memory.usage_in_bytes`)
}

func getCurrentCpu() (int, error) {
	return getFileInt(`/sys/fs/cgroup/cpu/cpuacct.usage`)
}
