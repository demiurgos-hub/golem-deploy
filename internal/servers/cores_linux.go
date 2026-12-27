package servers

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Linux publishes the same sibling list for every hardware thread of a
// core. Group by that list rather than assuming a CPU numbering scheme.
func hostCores() ([][]int, error) {
	var allowed unix.CPUSet
	if err := unix.SchedGetaffinity(0, &allowed); err != nil {
		return nil, fmt.Errorf("read daemon CPU affinity: %w", err)
	}
	var cores [][]int
	index := map[string]int{}
	for cpu := 0; cpu < len(allowed)*strconv.IntSize; cpu++ {
		if !allowed.IsSet(cpu) {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/topology/thread_siblings_list", cpu))
		if err != nil {
			return nil, fmt.Errorf("read Linux CPU topology: %w", err)
		}
		key := strings.TrimSpace(string(b))
		if key == "" {
			return nil, fmt.Errorf("missing topology for CPU %d", cpu)
		}
		i, ok := index[key]
		if !ok {
			i = len(cores)
			index[key] = i
			cores = append(cores, nil)
		}
		cores[i] = append(cores[i], cpu)
	}
	return cores, nil
}
