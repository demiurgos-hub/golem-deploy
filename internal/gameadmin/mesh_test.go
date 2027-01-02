package gameadmin_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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
