package servers

import (
	"context"
	"fmt"
	"time"

	"github.com/demiurgos-hub/golem-deploy/internal/apitypes"
	"github.com/demiurgos-hub/golem-deploy/internal/docker"
	"github.com/demiurgos-hub/golem-deploy/internal/gameadmin"
	"github.com/demiurgos-hub/golem-deploy/internal/store"
)

// Runtime reads what the running game reports through its admin endpoint
// (GET /ready, /stats and /info). It is ErrNoContainer or ErrNotRunning
// when there is no running container, and ErrAdminUnavailable when the
// endpoint does not answer within the contract. Every value is bounded and
// sanitised by gameadmin.
func (s *Service) Runtime(ctx context.Context, id int64, now time.Time) (apitypes.ServerRuntime, error) {
	c, err := s.runtimeClient(ctx, id)
	if err != nil {
		return apitypes.ServerRuntime{}, err
	}
	defer c.Close()
	r, err := c.Ready(ctx)
	if err != nil {
		return apitypes.ServerRuntime{}, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	st, err := c.Stats(ctx)
	if err != nil {
		return apitypes.ServerRuntime{}, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	info, err := c.Info(ctx)
	if err != nil {
		return apitypes.ServerRuntime{}, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	return apitypes.ServerRuntime{
		Workers: st.Workers, StalledWorkers: r.Mesh.Stalled, MeshStartedMs: st.MeshStartedMs, Ready: r.Ready,
		NotReadyReason: r.Reason,
		Sessions:       st.Sessions,
		Entities:       st.Entities,
		UptimeSeconds:  st.UptimeSeconds,
		Tick: apitypes.ServerTickStats{
			Tick: st.Tick, Rate: st.TickRate, BudgetMs: st.BudgetMs, LastMs: st.LastMs, MaxMs: st.MaxMs, Overruns: st.Overruns,
		},
		GameName:                   info.Name,
		EngineVersion:              info.EngineVersion,
		Transport:                  info.Transport,
		SchemaFingerprint:          info.SchemaFingerprint,
		CertificateHashesPublished: info.CertificateHashesPublished,
		SampledAt:                  now.UTC(),
	}, nil
}

// Docker may set Running for paused or restarting containers as well.
func adminRunning(c docker.Container) bool { return c.Running && c.State == "running" }

func (s *Service) runtimeClient(ctx context.Context, id int64) (*gameadmin.Client, error) {
	sv, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	ct, err := s.container(ctx, sv)
	if err != nil {
		return nil, err
	}
	if ct == nil {
		return nil, ErrNoContainer
	}
	if !adminRunning(*ct) {
		return nil, ErrNotRunning
	}
	return s.adminClient(sv, ct, gameadmin.NewSession)
}

// Runtime must reuse one connection. Profiles use a dedicated capture connection.
func (s *Service) adminClient(sv store.Server, ct *docker.Container, open func(int, string) (*gameadmin.Client, error)) (*gameadmin.Client, error) {
	port := ct.LoopbackPort(AdminContainerPort)
	if port == 0 {
		return nil, fmt.Errorf("%w: the container publishes no admin port", ErrAdminUnavailable)
	}
	token, err := s.openAdminToken(sv)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	c, err := open(port, token)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	return c, nil
}

// Mesh returns the current game process layout.
func (s *Service) Mesh(ctx context.Context, id int64) (apitypes.MeshLayout, error) {
	c, err := s.runtimeClient(ctx, id)
	if err != nil {
		return apitypes.MeshLayout{}, err
	}
	defer c.Close()
	m, err := c.Mesh(ctx)
	if err != nil {
		return apitypes.MeshLayout{}, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	return m, nil
}

// MeshHealth reads only readiness with bounded list polling concurrency.
func (s *Service) MeshHealth(ctx context.Context, id int64) (apitypes.MeshHealth, error) {
	select {
	case s.healthSlots <- struct{}{}:
		defer func() { <-s.healthSlots }()
	case <-ctx.Done():
		return apitypes.MeshHealth{}, ctx.Err()
	}
	c, err := s.runtimeClient(ctx, id)
	if err != nil {
		return apitypes.MeshHealth{}, err
	}
	defer c.Close()
	r, err := c.Ready(ctx)
	if err != nil {
		return apitypes.MeshHealth{}, fmt.Errorf("%w: %w", ErrAdminUnavailable, err)
	}
	return r.Mesh, nil
}
