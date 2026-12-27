package servers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/demiurgos-hub/golem-deploy/internal/apitypes"
)

func testTopology() ([][]int, error) {
	return [][]int{{0, 8}, {1, 9}, {2, 10}, {3, 11}, {4, 12}, {5, 13}}, nil
}

func TestCorePlan(t *testing.T) {
	plan, err := planWorkerCores("7:1,3:2", testTopology)
	if err != nil {
		t.Fatal(err)
	}
	ordered, err := planWorkerCores("3:2, 7:1", testTopology)
	if err != nil || !reflect.DeepEqual(plan, ordered) {
		t.Fatalf("order-dependent: %+v %v", ordered, err)
	}
	if p := plan.forServer(3); p.allowed != "1,3,5,9,11,13,0,2" || p.workers != "0,2" || !slices.Equal(p.reserved, []int{0, 8, 2, 10}) {
		t.Errorf("%+v", p)
	}
	if p := plan.forServer(7); p.allowed != "1,3,5,9,11,13,4" || p.workers != "4" {
		t.Errorf("%+v", p)
	}
	if p := plan.forServer(8); p.allowed != "1,3,5,9,11,13" || p.workers != "" {
		t.Errorf("%+v", p)
	}
	if zero, err := planWorkerCores("", nil); err != nil || zero.forServer(3).allowed != "" {
		t.Fatal("default changed")
	}
	for _, bad := range []string{"0:1", "1:0", "1:-2", "1:1,1:2", "1:6", "1:4,2:3", "1", "1:", "1:4,", "a:1", "1:3:4"} {
		if _, err := planWorkerCores(bad, testTopology); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	failed := errors.New("no sysfs")
	if _, err := planWorkerCores("1:1", func() ([][]int, error) { return nil, failed }); !errors.Is(err, failed) {
		t.Fatal(err)
	}
}

func TestCoreOverlap(t *testing.T) {
	for mask, want := range map[string]bool{"": true, "1-7,9": false, "1-8": true, "0,3": true, "9-6": true, "unknown": true} {
		if overlapsCPUSet(mask, []int{0, 8}) != want {
			t.Errorf("mask %q", mask)
		}
	}
}

func TestCorePlacementLaunch(t *testing.T) {
	ctx := context.Background()
	fx := newFixture(t, Config{CPUs: 4})
	b := fx.build(t, 1, commitA)
	create := func(name string) int64 {
		sv, err := fx.svc.Create(ctx, apitypes.CreateServerRequest{Name: name, BuildID: b.ID})
		if err != nil {
			t.Fatal(err)
		}
		if err = fx.svc.Start(ctx, sv.ID, io.Discard); err != nil {
			t.Fatal(err)
		}
		return sv.ID
	}
	other := create("other")
	arena := create("arena")
	original, _ := fx.st.GetServer(ctx, arena)
	plan, err := planWorkerCores(fmt.Sprintf("%d:2", arena), testTopology)
	if err != nil {
		t.Fatal(err)
	}
	fx.svc.cfg.WorkerCores = plan
	for _, id := range []int64{arena, other} {
		if view, err := fx.svc.Get(ctx, id); err != nil || !view.RestartRequired {
			t.Fatalf("missing restart for %d: %v", id, err)
		}
	}
	// The old game still has every CPU. Reject before stopping this game.
	if err := fx.svc.Restart(ctx, arena, io.Discard); err == nil || !strings.Contains(err.Error(), "reserved Worker core") {
		t.Fatalf("overlap: %v", err)
	}
	if current, _ := fx.st.GetServer(ctx, arena); current.ContainerID != original.ContainerID {
		t.Fatal("replaced existing container")
	}
	for _, id := range []int64{other, arena} {
		if err := fx.svc.Restart(ctx, id, io.Discard); err != nil {
			t.Fatal(err)
		}
		row, _ := fx.st.GetServer(ctx, id)
		ct, _ := fx.f.Container(row.ContainerID)
		want := plan.forServer(id)
		if ct.CPUSet != want.allowed || ct.Env[EnvWorkerCPUs] != want.workers {
			t.Fatalf("wrong placement for %d", id)
		}
		if _, present := ct.Env[EnvWorkerCPUs]; present != (id == arena) {
			t.Fatalf("unexpected env for %d", id)
		}
		if view, err := fx.svc.Get(ctx, id); err != nil || view.RestartRequired || len(view.EnvKeys) != 0 {
			t.Errorf("unexpected view for %d: %v", id, err)
		}
	}
	if err := fx.svc.Restart(ctx, arena, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := fx.svc.Recover(ctx, arena, io.Discard); err != nil {
		t.Fatal(err)
	}
}
