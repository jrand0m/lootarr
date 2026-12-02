package fedtest

// OnRequest has fn see every peer request (caller, callee, path) before it
// is sent or cut; nil removes it.
func (h *Harness) OnRequest(fn func(from, to, path string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hook = fn
}

func (h *Harness) observe(from, to, path string) {
	h.mu.Lock()
	fn := h.hook
	h.mu.Unlock()
	if fn != nil {
		fn(from, to, path)
	}
}

// Down stops a node: it serves nothing, syncs nothing, and the library
// events it misses meanwhile are lost.
func (h *Harness) Down(id string) {
	h.t.Helper()
	h.Settle()
	h.nodes[id].Service.Stop()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.down == nil {
		h.down = map[string]bool{}
	}
	h.down[id] = true
}

// Up starts a stopped node again on its stored state, then settles.
func (h *Harness) Up(id string) {
	h.t.Helper()
	h.nodes[id].start()
	h.mu.Lock()
	delete(h.down, id)
	h.mu.Unlock()
	h.Settle()
}

// Restart stops a node and starts it again on its stored state, losing
// everything it held only in memory.
func (h *Harness) Restart(id string) {
	h.Down(id)
	h.Up(id)
}

func (h *Harness) isDown(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.down[id]
}
