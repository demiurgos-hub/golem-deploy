package servers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/demiurgos-hub/golem-deploy/internal/jobs"
	"github.com/demiurgos-hub/golem-deploy/internal/store"
)

// ErrCoreCapacity means the requested assignments would exhaust the host.
var ErrCoreCapacity = errors.New("insufficient physical cores")

// CorePlan holds reservations for a single daemon. Its zero value leaves
// Docker CPU placement and the engine environment unchanged.
type CorePlan struct {
	shared  string
	servers map[int64]corePlacement
}

type corePlacement struct {
	allowed  string // Docker CPU list including background capacity
	workers  string // logical CPU IDs in Worker order
	reserved []int  // including siblings, for checking older containers
}

func (p CorePlan) forServer(id int64) corePlacement {
	if c, ok := p.servers[id]; ok {
		return c
	}
	return corePlacement{allowed: p.shared}
}

// PlanWorkerCores assigns whole cores from the daemon's Linux CPU affinity.
// Reservations are stable across concurrent starts and Docker restarts.
// Call with an empty string to disable placement on any platform.
func PlanWorkerCores(spec string) (CorePlan, error) {
	return planWorkerCores(spec, hostCores)
}

func planWorkerCores(spec string, discover func() ([][]int, error)) (CorePlan, error) {
	if strings.TrimSpace(spec) == "" {
		return CorePlan{}, nil
	}
	counts := make(map[int64]int)
	var ids []int64
	total := 0
	for pair := range strings.SplitSeq(spec, ",") {
		rawID, rawCount, _ := strings.Cut(strings.TrimSpace(pair), ":")
		id, idErr := strconv.ParseInt(rawID, 10, 64)
		count, err := strconv.Atoi(rawCount)
		if idErr != nil || id <= 0 || err != nil || count <= 0 || count > 1024 || counts[id] != 0 {
			return CorePlan{}, errors.New("expected unique positive server IDs and Worker counts from 1 to 1024, e.g. 3:2,7:1")
		}
		counts[id] = count
		total += count
		ids = append(ids, id)
	}
	cores, err := discover()
	if err != nil {
		return CorePlan{}, err
	}
	if total >= len(cores) {
		return CorePlan{}, fmt.Errorf("%w: requested %d dedicated cores with %d available, leave at least one core for background work", ErrCoreCapacity, total, len(cores))
	}
	cores = slices.Clone(cores)
	slices.Sort(ids)
	plan := CorePlan{servers: make(map[int64]corePlacement)}
	next := 0
	for _, id := range ids {
		var workers, reserved []int
		for range counts[id] {
			// Distribute selections over ordered physical cores. Permit only one
			// hardware thread of a reserved core in the owning container.
			index := next * len(cores) / total
			group := cores[index]
			workers = append(workers, group[0])
			reserved = append(reserved, group...)
			cores[index] = nil
			next++
		}
		plan.servers[id] = corePlacement{workers: cpuList(workers), reserved: reserved}
	}
	shared := slices.Concat(cores...)
	slices.Sort(shared)
	plan.shared = cpuList(shared)
	for id, p := range plan.servers {
		p.allowed = plan.shared + "," + p.workers
		plan.servers[id] = p
	}
	return plan, nil
}

func cpuList(cpus []int) string {
	ids := make([]string, len(cpus))
	for i, cpu := range cpus {
		ids[i] = strconv.Itoa(cpu)
	}
	return strings.Join(ids, ",")
}

// Docker reports an empty cpuset for unrestricted containers. Treat an
// unrecognized mask conservatively when checking a previous deployment.
func overlapsCPUSet(mask string, reserved []int) bool {
	for item := range strings.SplitSeq(mask, ",") {
		a, b, ranged := strings.Cut(item, "-")
		lo, err := strconv.Atoi(a)
		if err != nil || lo < 0 {
			return true
		}
		hi := lo
		if ranged {
			hi, err = strconv.Atoi(b)
			if err != nil || hi < lo {
				return true
			}
		}
		for _, id := range reserved {
			if lo <= id && id <= hi {
				return true
			}
		}
	}
	return false
}

// A running container from an older plan may still have unrestricted
// access. Refuse the new reservation before touching the current game.
// Concurrent new launches use the same immutable, disjoint plan.
func (s *Service) checkWorkerCores(ctx context.Context, sv store.Server) error {
	reserved := s.cfg.WorkerCores.servers[sv.ID].reserved
	if len(reserved) == 0 {
		return nil
	}
	rows, err := s.store.ListServers(ctx)
	if err != nil {
		return jobs.Fail("could not read server CPU assignments", err)
	}
	cts, err := s.docker.ManagedContainers(ctx)
	if err != nil {
		return s.failDocker(ctx, sv, "check other game CPU assignments", err)
	}
	for other, ct := range s.containers(rows, cts) {
		if other == sv.ID || (!ct.Running && ct.State != "paused" && ct.State != "restarting") {
			continue
		}
		if overlapsCPUSet(ct.CPUSet, reserved) {
			return jobs.Fail(fmt.Sprintf("server %d still has access to a reserved Worker core. Stop it or restart it with the current CPU plan first", other), nil)
		}
	}
	return nil
}
