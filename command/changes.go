package command

// WatchChanges subscribes to successful registry publications. The buffered
// channel receives an initial signal and coalesces subsequent changes. Read
// Definitions after receiving a signal to obtain the latest complete snapshot.
// The returned cancellation function is idempotent and closes the channel.
func (k *Kernel) WatchChanges() (<-chan struct{}, func()) {
	k.mu.Lock()
	defer k.mu.Unlock()

	changes := make(chan struct{}, 1)
	k.watchers[changes] = struct{}{}
	changes <- struct{}{}

	return changes, func() {
		k.mu.Lock()
		defer k.mu.Unlock()

		if _, exists := k.watchers[changes]; exists {
			delete(k.watchers, changes)
			close(changes)
		}
	}
}

// notifyChanges runs under the registry lock and never blocks subscribers.
func (k *Kernel) notifyChanges() {
	for changes := range k.watchers {
		select {
		case changes <- struct{}{}:
		default:
		}
	}
}
