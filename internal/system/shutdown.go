package system

import (
	"sync"
	"time"
)

// ShutdownCoordinator manages the 30-second cancellable auto-shutdown warning.
type ShutdownCoordinator struct {
	mu    sync.Mutex
	timer *time.Timer
}

func (s *ShutdownCoordinator) Arm(onWarn func(seconds int), onExecute func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		return
	}
	const delaySeconds = 30
	if onWarn != nil {
		onWarn(delaySeconds)
	}
	s.timer = time.AfterFunc(delaySeconds*time.Second, func() {
		s.mu.Lock()
		s.timer = nil
		s.mu.Unlock()
		if onExecute != nil {
			onExecute()
		}
	})
}

func (s *ShutdownCoordinator) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}
