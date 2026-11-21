// Package maintenance coordinates short, leased write pauses on one API node.
// A pause drains mutations before the backup tool snapshots DB and media.
package maintenance

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type State struct {
	Paused  bool      `json:"paused"`
	LeaseID uuid.UUID `json:"lease_id"`
	Until   time.Time `json:"until"`
	Active  int       `json:"active_mutations"`
	Reason  string    `json:"reason"`
}
type Gate struct {
	mu    sync.Mutex
	state State
}

var Default = &Gate{}

func (g *Gate) Enter() (func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state.Paused && time.Now().Before(g.state.Until) {
		return nil, false
	}
	g.state.Paused = false
	g.state.Active++
	var once sync.Once
	return func() { once.Do(func() { g.mu.Lock(); g.state.Active--; g.mu.Unlock() }) }, true
}
func (g *Gate) Pause(duration time.Duration, reason string) (State, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.state.Paused && time.Now().Before(g.state.Until) {
		return g.state, false
	}
	g.state.Paused = true
	g.state.Until = time.Now().UTC().Add(duration)
	g.state.LeaseID = uuid.New()
	g.state.Reason = reason
	return g.state, true
}
func (g *Gate) Resume(id uuid.UUID) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if id != g.state.LeaseID {
		return false
	}
	g.state.Paused = false
	return true
}
func (g *Gate) Snapshot() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !time.Now().Before(g.state.Until) {
		g.state.Paused = false
	}
	return g.state
}
