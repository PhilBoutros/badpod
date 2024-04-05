package bads

/*
#include <stdlib.h>
*/
import "C"

import (
	base "main/bads/base"
	"os"
	"strconv"
	"strings"

	"github.com/inhies/go-bytesize"
	"golang.org/x/sys/unix"
)

type highMemory struct {
	base.NormalBad
	request int
	limit   int
	//mem     [][]byte
	//prt  unsafe.Pointer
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

	current, err := getCurrentMemory()

	if err != nil {
		hm.LogWarn("unable to retrieve the current memory usage, %s", err)
		return
	}

	target := hm.limit / 2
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
	data, err := os.ReadFile("/sys/fs/cgroup/memory/memory.usage_in_bytes")
	if err != nil {
		return 0, err
	}
	str := strings.TrimSpace(string(data))
	num, err := strconv.Atoi(str)
	if err != nil {
		return 0, err
	}
	return num, nil
}
