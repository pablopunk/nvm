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

// resolvedRoutes remembers the routes Warm and earlier calls resolved, per account client and tier, so a Prepare
// spares the call that follows it the route lookup, a full backend round trip.
type resolvedRoutes struct {
	mu      sync.Mutex
	entries map[routeKey]resolvedRoute
}

type routeKey struct {
	client *backend.Client
	tier   chat.Tier
}

type resolvedRoute struct {
	descriptor backend.ModelDescriptor
	at         time.Time
}

// route returns the route of tier for client: the one resolved within routeReuse when there is one, and reused says
// so, or a new one that resolves on its first stream.
func (r *resolvedRoutes) route(clients func() *backend.Client, tier chat.Tier, now time.Time) (route *chat.Route, reused bool) {
	client := clients()
	r.mu.Lock()
	entry, ok := r.entries[routeKey{client, tier}]
	r.mu.Unlock()
	if ok && client != nil && now.Sub(entry.at) < routeReuse {
		return chat.NewResolvedRoute(func() *backend.Client { return client }, tier, entry.descriptor), true
	}
	return chat.NewRoute(clients, tier), false
}

// remember keeps the descriptor route resolved to, for the calls of the next routeReuse.
func (r *resolvedRoutes) remember(clients func() *backend.Client, tier chat.Tier, route *chat.Route, now time.Time) {
	descriptor, ok := route.Resolved()
	client := clients()
	if !ok || client == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = map[routeKey]resolvedRoute{}
	}
	r.entries[routeKey{client, tier}] = resolvedRoute{descriptor: descriptor, at: now}
}

// forget drops the route of tier, so the call after a failed one looks the route up again.
func (r *resolvedRoutes) forget(clients func() *backend.Client, tier chat.Tier) {
	client := clients()
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, routeKey{client, tier})
}
