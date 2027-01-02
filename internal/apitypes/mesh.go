package apitypes

// WorkerSample describes a single simulation loop. Counters are cumulative.
type WorkerSample struct {
	ID        int     `json:"id"`
	Tick      int64   `json:"tick"`
	AgeMs     float64 `json:"age_ms"`
	Stalled   bool    `json:"stalled"`
	Entities  int     `json:"entities"`
	Sessions  int     `json:"sessions"`
	LastMs    float64 `json:"last_ms"`
	BudgetMs  float64 `json:"budget_ms"`
	Overruns  int64   `json:"overruns"`
	Transfers int64   `json:"transfers"`
	Rejected  int64   `json:"rejected"`
	Pending   int     `json:"pending"`
	HandoffMs float64 `json:"handoff_ms"`
}

// MeshHealth is the lightweight readiness summary on the server list.
type MeshHealth struct {
	Count   int   `json:"count"`
	Stalled []int `json:"stalled,omitempty"`
}

// MeshPoint is a horizontal world coordinate.
type MeshPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// MeshRegion is one bounded Worker region.
type MeshRegion struct {
	ID         int         `json:"id"`
	Site       MeshPoint   `json:"site"`
	Polygon    []MeshPoint `json:"polygon"`
	Neighbours []int       `json:"neighbours,omitempty"`
}

// MeshLayout lists fixed regions in Worker order.
type MeshLayout struct {
	Regions []MeshRegion `json:"regions"`
}
