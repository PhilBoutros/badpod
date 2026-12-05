package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"

	"github.com/inhies/go-bytesize"
	"golang.org/x/sys/unix"
)

type highMemory struct {
	base.TimedBad
	targetBytes   int
	data          []byte
	dataAllocated bool
}

const BADPOD_MEMORY_REQUEST = "BADPOD_MEMORY_REQUEST"
const BADPOD_MEMORY_LIMIT = "BADPOD_MEMORY_LIMIT"

func init() {
	hm := highMemory{
		TimedBad: base.NewTimedBad("highMemory", "High Memory"),
	}
	addBad(&hm)

}

func (hm *highMemory) Go() {

	hm.TimedBad.Go(hm)
}

func (hm *highMemory) Verify() error {

	// The bad allocates the difference between its target and the
	// container's current memory usage, so it can't run without it.
	if _, err := getCurrentMemory(); err != nil {
		return err
	}

	// Exactly one of "memory" (Kubernetes notation), "percentMemoryRequest"
	// or "percentMemoryLimit". See resources.go.
	bytes, err := memoryTarget.resolve(hm.Config, getEnvInt)
	if err != nil {
		return err
	}

	hm.LogInfo("memory target is %s", formatBytes(bytes))
	hm.targetBytes = int(bytes)

	return nil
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
