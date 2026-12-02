package nativequality

import "context"

// ObservePool resolves the configured runtime pool without ranking candidates
// or starting a probe. A running review already holds its own frozen pool.
func (s *Service) ObservePool(ctx context.Context) ([]string, string) {
	pool, _, state := s.ObservePoolWithSelectors(ctx)
	return pool, state
}

// ObservePoolWithSelectors also returns the native prefixes matched by Xray.
// Candidate writers use them to detect newly admitted pool members.
func (s *Service) ObservePoolWithSelectors(ctx context.Context) ([]string, []string, string) {
	s.mu.Lock()
	if s.cancel != nil || s.autoApplying {
		pool := append([]string(nil), s.status.ActivePool...)
		s.mu.Unlock()
		return pool, nil, "frozen"
	}
	s.mu.Unlock()
	if s.Editor == nil || s.Nodes == nil {
		return nil, nil, "unavailable"
	}
	workspace, err := s.Editor.Workspace(ctx)
	if err != nil || workspace.Pending != nil || !workspace.TargetsComplete {
		return nil, nil, "unavailable"
	}
	routing := workspace.Documents["05_routing.json"].Text
	pool, orphans, index, err := resolveActivePool(routing, s.Nodes(ctx), workspace.Targets, true)
	if err != nil || ctx.Err() != nil {
		return nil, nil, "unavailable"
	}
	if len(orphans) != 0 {
		return pool, nil, "degraded"
	}
	return pool, balancerSelector(routing, index), "resolved"
}
