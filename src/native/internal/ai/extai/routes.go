package extai

import (
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// routeReuse is how long a resolved route serves later calls of the same account and tier without a new lookup. It
// covers a dictation, whose Prepare runs when the recording starts and whose call runs when it stops. The backend
// still routes every call itself, so a route changed meanwhile is refused there, not misused.
const routeReuse = 10 * time.Minute

// resolvedRoutes remembers the routes Warm and earlier calls resolved, per signed-in account and tier, so a Prepare
// spares the call that follows it the route lookup, a full backend round trip.
type resolvedRoutes struct {
	mu      sync.Mutex
	entries map[routeKey]resolvedRoute
}

// routeKey names whose route it is: the backend client and the account signed in to it, and the tier. A call
// captures its key once, before it looks the route up, so an account or backend that changes during the lookup
// never receives the route resolved for the one before.
type routeKey struct {
	client  *backend.Client
	account string
	tier    chat.Tier
}

type resolvedRoute struct {
	descriptor backend.ModelDescriptor
	at         time.Time
}

// keyOf captures the key of a call on tier now. ok is false when the route must not be remembered: signed out, or
// no account identity to tell accounts apart.
func (s *Service) keyOf(tier chat.Tier) (key routeKey, ok bool) {
	client := s.client()
	if client == nil || s.deps.Account == nil {
		return routeKey{}, false
	}
	account := s.deps.Account()
	if account == "" {
		return routeKey{}, false
	}
	return routeKey{client: client, account: account, tier: tier}, true
}

// route returns the route of key: the one resolved within routeReuse when there is one, and reused says so, or a new
// one over key's client that resolves on its first stream.
func (r *resolvedRoutes) route(key routeKey, now time.Time) (route *chat.Route, reused bool) {
	client := func() *backend.Client { return key.client }
	r.mu.Lock()
	entry, ok := r.entries[key]
	r.mu.Unlock()
	if ok && now.Sub(entry.at) < routeReuse {
		return chat.NewResolvedRoute(client, key.tier, entry.descriptor), true
	}
	return chat.NewRoute(client, key.tier), false
}

// remember keeps the descriptor route resolved to under key, for the calls of the next routeReuse. current is the key
// once the lookup is over: when the account or backend changed during it, the lookup may have run as the new one, and
// nothing is kept.
func (r *resolvedRoutes) remember(key, current routeKey, route *chat.Route, now time.Time) {
	descriptor, ok := route.Resolved()
	if !ok || key != current {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = map[routeKey]resolvedRoute{}
	}
	r.entries[key] = resolvedRoute{descriptor: descriptor, at: now}
}

// forget drops the route of key, so the call after a failed one looks the route up again.
func (r *resolvedRoutes) forget(key routeKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, key)
}
