package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/events"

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

	hm.Target(formatBytes(bytes))
	hm.targetBytes = int(bytes)

	return nil
}

func (hm *highMemory) BeBad() {

	hm.dataAllocated = false

	current, err := getCurrentMemory()

	if err != nil {
		hm.Note(events.LevelWarn, "couldn't read memory usage", map[string]any{"error": err.Error()})
		return
	}

	delta := hm.targetBytes - current

	if delta <= 0 {
		hm.Note(events.LevelWarn, "memory usage already above target", map[string]any{
			"memory": formatBytes(int64(current)), "target": formatBytes(int64(hm.targetBytes)),
		})
		return
	}

	hm.Note(events.LevelInfo, "allocating memory", map[string]any{
		"allocate": formatBytes(int64(delta)), "target": formatBytes(int64(hm.targetBytes)),
	})

	data, err := unix.Mmap(-1, 0, delta, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)

	if err != nil {
		hm.Note(events.LevelWarn, "couldn't allocate memory", map[string]any{"error": err.Error()})
		return
	}

	for i := 0; i < delta; i++ {
		data[i] = 123
	}

	hm.data = data
	hm.dataAllocated = true
}

func (hm *highMemory) BeGood() {
	hm.Note(events.LevelInfo, "freeing memory", nil)
	if hm.dataAllocated {
		unix.Munmap(hm.data)
		hm.dataAllocated = false
	}
}
