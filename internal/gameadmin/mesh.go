package gameadmin

import (
	"context"
	"encoding/json"
	"github.com/demiurgos-hub/golem-deploy/internal/apitypes"
	"math"
	"net/http"
)

const maxWorkers = 512

func parseHealth(count, stalled json.RawMessage) apitypes.MeshHealth {
	var h apitypes.MeshHealth
	if json.Unmarshal(count, &h.Count) != nil || h.Count < 0 || h.Count > maxWorkers {
		h.Count = 0
	}
	var rows []struct {
		ID *int `json:"id"`
	}
	if json.Unmarshal(stalled, &rows) != nil || len(rows) > maxWorkers {
		return h
	}
	seen := map[int]bool{}
	for _, r := range rows {
		if r.ID == nil || *r.ID < 0 || *r.ID >= maxWorkers || h.Count > 0 && *r.ID >= h.Count || seen[*r.ID] {
			continue
		}
		seen[*r.ID] = true
		h.Stalled = append(h.Stalled, *r.ID)
	}
	return h
}

// Invalid optional mesh data must not hide an otherwise usable runtime.
func parseWorkers(raw json.RawMessage, started int64) []apitypes.WorkerSample {
	var rows []apitypes.WorkerSample
	if json.Unmarshal(raw, &rows) != nil || len(rows) > maxWorkers || len(rows) < 2 && started == 0 {
		return nil
	}
	for i, w := range rows {
		if w.ID != i || w.Entities < 0 || w.Entities > maxInt || w.Sessions < 0 || w.Sessions > maxInt || w.Pending < 0 || w.Pending > maxInt {
			return nil
		}
		for _, v := range []int64{w.Tick, w.Transfers, w.Rejected, w.Overruns} {
			if v < 0 || v > 1<<53-1 {
				return nil
			}
		}
		for _, v := range []float64{w.AgeMs, w.LastMs, w.BudgetMs, w.HandoffMs} {
			if v < 0 || v > 1e12 {
				return nil
			}
		}
	}
	return rows
}

// Mesh reads the optional static layout under the normal admin limits.
func (c *Client) Mesh(ctx context.Context) (apitypes.MeshLayout, error) {
	var layout apitypes.MeshLayout
	if _, err := c.get(ctx, "/mesh", &layout, http.StatusOK); err != nil {
		return apitypes.MeshLayout{}, err
	}
	valid := func(p apitypes.MeshPoint) bool { return math.Abs(p.X) <= 1e12 && math.Abs(p.Y) <= 1e12 }
	n := len(layout.Regions)
	if n == 0 || n > maxWorkers {
		return apitypes.MeshLayout{}, ErrBadResponse
	}
	for i, r := range layout.Regions {
		if i != r.ID || len(r.Polygon) < 3 || len(r.Polygon) > n+4 || !valid(r.Site) || len(r.Neighbours) >= n {
			return apitypes.MeshLayout{}, ErrBadResponse
		}
		for _, p := range r.Polygon {
			if !valid(p) {
				return apitypes.MeshLayout{}, ErrBadResponse
			}
		}
		for _, peer := range r.Neighbours {
			if peer < 0 || peer >= n || peer == i {
				return apitypes.MeshLayout{}, ErrBadResponse
			}
		}
	}
	return layout, nil
}
