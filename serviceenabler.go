package keel

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/foomo/keel/log"
)

// ServiceEnabler is a [Service] that starts and stops a wrapped service at
// runtime depending on the result of an enabled function. The enabled function
// is polled once per second; when it flips to true a fresh service is created
// with the [ServiceFn] and started, when it flips to false the service is
// closed. The service must satisfy [IsCloser], otherwise it keeps running when it
// is disabled. Failing to start or close a service dynamically is fatal.
type ServiceEnabler struct {
	l         *zap.Logger
	name      string
	serviceFn ServiceFn
	enabledFn func() bool
	// syncLock guards the fields below. It is held while a service is created, so
	// that Close either stops the service or prevents its creation.
	syncLock    sync.RWMutex
	syncService Service
	syncEnabled bool
	syncClosed  bool
}

// NewServiceEnabler returns a [ServiceEnabler] named name that creates its
// service with serviceFn and reads its state from enabledFn. enabledFn is
// called once immediately to determine the initial state.
func NewServiceEnabler(l *zap.Logger, name string, serviceFn ServiceFn, enabledFn func() bool) *ServiceEnabler {
	return &ServiceEnabler{
		l:           log.WithServiceName(l, name),
		name:        name,
		serviceFn:   serviceFn,
		syncEnabled: enabledFn(),
		enabledFn:   enabledFn,
	}
}

// Name returns the name of the service enabler.
func (w *ServiceEnabler) Name() string {
	return w.name
}

// Start starts watching the enabled function and starts the wrapped service if
// it is enabled. While the wrapped service is enabled, Start blocks for as long
// as the wrapped service's Start does and returns its error.
func (w *ServiceEnabler) Start(ctx context.Context) error {
	w.watch(ctx)

	if w.enabled() {
		if err := w.enable(ctx); err != nil {
			return err
		}
	} else {
		w.l.Info("skipping disabled dynamic service")
	}

	return nil
}

// Close stops watching the enabled function and closes the wrapped service if
// it is enabled. The wrapped service is closed with ctx. After Close no service is
// started anymore.
func (w *ServiceEnabler) Close(ctx context.Context) error {
	l := log.WithServiceName(w.l, w.Name())
	w.setClosed(true)

	if w.enabled() {
		if err := w.disable(ctx); err != nil {
			return err
		}
	} else {
		l.Info("skipping disabled dynamic service")
	}

	return nil
}

func (w *ServiceEnabler) closed() bool {
	w.syncLock.RLock()
	defer w.syncLock.RUnlock()

	return w.syncClosed
}

func (w *ServiceEnabler) setClosed(v bool) {
	w.syncLock.Lock()
	defer w.syncLock.Unlock()

	w.syncClosed = v
}

func (w *ServiceEnabler) enabled() bool {
	w.syncLock.RLock()
	defer w.syncLock.RUnlock()

	return w.syncEnabled
}

func (w *ServiceEnabler) enable(ctx context.Context) error {
	service := w.create()
	if service == nil {
		return nil
	}

	w.l.Info("starting dynamic service")

	return service.Start(ctx)
}

// create creates and returns the wrapped service, or nil if the enabler is closed.
func (w *ServiceEnabler) create() Service {
	w.syncLock.Lock()
	defer w.syncLock.Unlock()

	if w.syncClosed {
		return nil
	}

	w.syncEnabled = true
	w.syncService = w.serviceFn()

	return w.syncService
}

func (w *ServiceEnabler) disable(ctx context.Context) error {
	w.l.Info("stopping dynamic service")

	return closeOne(ctx, w.remove())
}

// remove returns the wrapped service, or nil if there is none. The service is
// returned only once, so it is not closed twice.
func (w *ServiceEnabler) remove() Service {
	w.syncLock.Lock()
	defer w.syncLock.Unlock()

	service := w.syncService
	w.syncEnabled = false
	w.syncService = nil

	return service
}

// watch polls enabledFn once per second until the enabler is closed and enables
// or disables the wrapped service whenever its result changes.
func (w *ServiceEnabler) watch(ctx context.Context) {
	go func() { //nolint:gosec
		for {
			time.Sleep(time.Second)

			if w.closed() {
				break
			}

			if value := w.enabledFn(); value != w.enabled() {
				if value {
					go func() {
						if err := w.enable(ctx); err != nil {
							log.WithError(w.l, err).Fatal("failed to dynamically start service")
						}
					}()
				} else {
					if err := w.disable(context.TODO()); err != nil { //nolint:contextcheck
						log.WithError(w.l, err).Fatal("failed to dynamically close service")
					}
				}
			}
		}
	}()
}
