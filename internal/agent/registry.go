package agent

import "sync"

// Registry manages all registered coding agent providers in display order.
type Registry struct {
	mu    sync.RWMutex
	order []ProviderID
	byID  map[ProviderID]Provider
}

// NewRegistry builds a Registry from the provided ordered list of providers.
func NewRegistry(providers ...Provider) *Registry {
	r := &Registry{
		byID: make(map[ProviderID]Provider, len(providers)),
	}
	for _, p := range providers {
		if p == nil {
			continue
		}
		id := p.ID()
		if _, exists := r.byID[id]; !exists {
			r.order = append(r.order, id)
		}
		r.byID[id] = p
	}
	return r
}

// All returns all providers in registration order.
func (r *Registry) All() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, 0, len(r.order))
	for _, id := range r.order {
		if p, ok := r.byID[id]; ok {
			out = append(out, p)
		}
	}
	return out
}

// Get looks up a provider by ID.
func (r *Registry) Get(id ProviderID) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byID[id]
	return p, ok
}

// Resolve returns the provider matching id, falling back to Claude or the first registered provider.
func (r *Registry) Resolve(id ProviderID) Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if p, ok := r.byID[id]; ok {
		return p
	}
	if p, ok := r.byID[ProviderClaude]; ok {
		return p
	}
	if len(r.order) > 0 {
		return r.byID[r.order[0]]
	}
	return nil
}
