package gameadmin_test

import (
	"errors"
	"fmt"
	"github.com/demiurgos-hub/golem-deploy/internal/gameadmin"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMeshTelemetry(t *testing.T) {
	for _, bad := range []bool{false, true} {
		age := 12
		if bad {
			age = -1
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/stats":
				fmt.Fprintf(w, `{"entities":6,"workers":[{"id":0,"age_ms":%d},{"id":1,"entities":6,"transfers":123}]}`, age)
			case "/ready":
				w.WriteHeader(503)
				fmt.Fprint(w, `{"worker_count":2,"reason":"worker_stalled","stalled_workers":[{"id":1},{"id":34}]}`)
			case "/mesh":
				fmt.Fprint(w, `{"regions":[{"ID":0,"Site":{"X":1,"Y":2},"Polygon":[{"X":0},{"X":2},{"Y":3}]}]}`)
			}
		}))
		defer srv.Close()
		c := client(t, srv.Listener.Addr().(*net.TCPAddr).Port)
		st, err := c.Stats(t.Context())
		if err != nil || st.Entities != 6 || bad && len(st.Workers) > 0 || !bad && (len(st.Workers) != 2 || st.Workers[1].Transfers != 123) {
			t.Fatal(st, err)
		}
		h, err := c.Ready(t.Context())
		if err != nil || h.Ready || h.Mesh.Count != 2 || len(h.Mesh.Stalled) != 1 || h.Mesh.Stalled[0] != 1 {
			t.Fatal(h, err)
		}
		m, err := c.Mesh(t.Context())
		if err != nil || len(m.Regions) != 1 || m.Regions[0].Site.X != 1 {
			t.Fatal(m, err)
		}
	}
}

func TestMeshLimits(t *testing.T) {
	var stats, health, regions []string
	for i := range 512 {
		stats = append(stats, fmt.Sprintf(`{"id":%d,"tick":1234567890,"age_ms":1234.5,"entities":99999,"sessions":9999,"last_ms":1.123456,"budget_ms":16.666666,"transfers":1234567,"rejected":23456,"pending":3,"handoff_ms":12.33,"overruns":4,"stalled":true,"last_tick_completed":"2027-01-02T00:00:00.123456789Z"}`, i))
		health = append(health, fmt.Sprintf(`{"id":%d,"stalled":true,"tick":1234567890,"active_migration":1234567,"age_ms":123456.78,"last_tick_completed":"2027-01-02T00:00:00.123456789Z"}`, i))
		regions = append(regions, fmt.Sprintf(`{"ID":%d,"Site":{"X":1.123456789,"Y":2.345678901},"Polygon":[{"X":0.123456789,"Y":0},{"X":2.123456789,"Y":0},{"X":1,"Y":3.123456789}]}`, i))
	}
	for _, tc := range []struct {
		path, body string
		limit      int
	}{
		{"/stats", `{"workers":[` + strings.Join(stats, ",") + `]}`, 512 << 10},
		{"/ready", `{"worker_count":512,"stalled_workers":[` + strings.Join(health, ",") + `]}`, 128 << 10},
		{"/mesh", `{"regions":[` + strings.Join(regions, ",") + `]}`, 1 << 20},
		{"/info", "{}", 64 << 10},
	} {
		for extra := range 2 {
			t.Run(fmt.Sprintf("%s/%d", tc.path, extra), func(t *testing.T) {
				body := tc.body + strings.Repeat(" ", tc.limit-len(tc.body)+extra)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.(http.Flusher).Flush()
					fmt.Fprint(w, body)
				}))
				defer srv.Close()
				c := client(t, srv.Listener.Addr().(*net.TCPAddr).Port)
				var err error
				count := 512
				switch tc.path {
				case "/mesh":
					v, e := c.Mesh(t.Context())
					count, err = len(v.Regions), e
				case "/stats":
					v, e := c.Stats(t.Context())
					count, err = len(v.Workers), e
				case "/ready":
					v, e := c.Ready(t.Context())
					count, err = len(v.Mesh.Stalled), e
				default:
					_, err = c.Info(t.Context())
				}
				if extra == 0 && (err != nil || count != 512) || extra > 0 && !errors.Is(err, gameadmin.ErrBadResponse) {
					t.Fatal(count, err)
				}
			})
		}
	}
}
