package bads

/*
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"strings"

	"github.com/inhies/go-bytesize"
	"golang.org/x/sys/unix"
)

type highMemory struct {
	base.NormalBad
	request       int
	limit         int
	targetBytes   int
	data          []byte
	dataAllocated bool
}

const BADPOD_MEMORY_REQUEST = "BADPOD_MEMORY_REQUEST"
const BADPOD_MEMORY_LIMIT = "BADPOD_MEMORY_LIMIT"

type memoryUnits string

const (
	MegabyteUnits   memoryUnits = "MB"
	MemRequestUnits memoryUnits = "%R"
	MemLimitUnits   memoryUnits = "%L"
)

func init() {
	hm := highMemory{
		NormalBad: base.NewNormalBad("highMemory", "High Memory"),
	}
	addBad(&hm)

}

func (hm *highMemory) Go() {

	hm.NormalBad.Go(hm)
}

func (hm *highMemory) Verify() bool {

	req, err := getEnvInt(BADPOD_MEMORY_REQUEST)

	if err != nil {
		req = -1
		hm.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_REQUEST, err)
	}

	hm.LogInfo("memory request value is %s", bytesize.New(float64(req)))

	lim, err := getEnvInt(BADPOD_MEMORY_LIMIT)

	if err != nil {
		lim = -1
		hm.LogWarn("failed to read environment variable %s with error %s", BADPOD_MEMORY_LIMIT, err)
	}

	hm.LogInfo("memory limit value is %s", bytesize.New(float64(lim)))

	

	target := getConfigNumber(hm.Config, "memory", -1)
	if target == -1 {
		hm.LogWarn("the 'memory' parameter must be set, bad disabled")
		return false
	}

	targetUnits := getConfigString(hm.Config, "memoryUnits", "MB")

	bytes, err := getBytes(target, targetUnits, req, lim)

	if err != nil {
		hm.LogWarn("%s", err)
		return false
	}

	hm.targetBytes = bytes
	hm.request = req
	hm.limit = lim

	return true
}

func (hm *highMemory) BeBad() {

	hm.dataAllocated = false

	current, err := getCurrentMemory()

	if err != nil {
		hm.LogWarn("unable to retrieve the current memory usage, %s", err)
		return
	}

	delta := hm.targetBytes - current

	if delta <= 0 {
		hm.LogWarn("memory usage already above the target of %d", hm.targetBytes)
		return
	}

	deltaBs := bytesize.New(float64(delta))
	targetBs := bytesize.New(float64(hm.targetBytes))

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

func getBytes(target float64, targetUnits string, request int, limit int) (int, error) {

	var bytes int
	switch memoryUnits(strings.ToUpper(targetUnits)) {
	case MegabyteUnits:
		bytes = int(target * 1000 * 1024)
	case MemRequestUnits:
		if request == -1 {
			return 0, errors.New("invalid value of 'memoryUnits' parameter, the 'Memory Request' value is not available, bad disabled")
		}
		bytes = request * int(target) / 100
	case MemLimitUnits:
		if limit == -1 {
			return 0, errors.New("invalid value of 'memoryUnits' parameter, the 'Memory Limit' value is not available, bad disabled")
		}
		bytes = limit * int(target) / 100
	default:
		return 0, errors.New("invalid value of 'memoryUnits' parameter, bad disabled")
	}

	if bytes < 0 || bytes > 10*1000*1000*1024 {
		return 0, errors.New("memory value must be between 0 and 10GB, bad disabled")
	}

	return bytes, nil
}
