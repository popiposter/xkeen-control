package nativequality

import "context"

// ObservePool resolves the configured runtime pool without ranking candidates
// or starting a probe. A running review already holds its own frozen pool.
func (s *Service) ObservePool(ctx context.Context) ([]string, string) {
	s.mu.Lock()
	if s.cancel != nil || s.autoApplying {
		pool := append([]string(nil), s.status.ActivePool...)
		s.mu.Unlock()
		return pool, "frozen"
	}
	s.mu.Unlock()
	if s.Editor == nil || s.Nodes == nil {
		return nil, "unavailable"
	}
	workspace, err := s.Editor.Workspace(ctx)
	if err != nil || workspace.Pending != nil || !workspace.TargetsComplete {
		return nil, "unavailable"
	}
	pool, orphans, _, err := resolveActivePool(workspace.Documents["05_routing.json"].Text, s.Nodes(ctx), workspace.Targets, true)
	if err != nil || ctx.Err() != nil {
		return nil, "unavailable"
	}
	if len(orphans) != 0 {
		return pool, "degraded"
	}
	return pool, "resolved"
}
