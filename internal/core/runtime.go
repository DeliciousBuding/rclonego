package core

import (
	"context"
	"os"
	"sync"
	"time"
)

type RuntimeSnapshot struct {
	Health           ServiceHealth          `json:"health"`
	UpdatedAt        time.Time              `json:"updated_at"`
	External         []ExternalTransferView `json:"external"`
	Resources        ResourceSnapshot       `json:"resources"`
	Version          string                 `json:"version"`
	Remotes          []RemoteInfo           `json:"remotes"`
	Mounts           []MountView            `json:"mounts"`
	CatalogError     string                 `json:"catalog_error,omitempty"`
	QueueBlockReason string                 `json:"queue_block_reason,omitempty"`
}

type Runtime struct {
	store         *Store
	rclone        RcloneClient
	mu            sync.RWMutex
	snapshot      RuntimeSnapshot
	cancel        context.CancelFunc
	done          chan struct{}
	resourceAt    time.Time
	resources     ResourceSnapshot
	cpuReadings   map[int]cpuReading
	catalogAt     time.Time
	wake          chan struct{}
	beforeRefresh func(context.Context)
}

func newRuntime(store *Store, rclone RcloneClient) *Runtime {
	return &Runtime{store: store, rclone: rclone, cpuReadings: map[int]cpuReading{}, wake: make(chan struct{}, 1)}
}

func (r *Runtime) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			r.refresh(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-r.wake:
				r.catalogAt = time.Time{}
			}
		}
	}()
}

func (r *Runtime) Refresh() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Runtime) Close() {
	if r.cancel != nil {
		r.cancel()
		<-r.done
	}
}

func (r *Runtime) refresh(ctx context.Context) {
	if r.beforeRefresh != nil {
		r.beforeRefresh(ctx)
	}
	r.mu.RLock()
	client := r.rclone
	r.mu.RUnlock()
	next := RuntimeSnapshot{UpdatedAt: time.Now()}
	state := r.store.Snapshot()
	externalClient := client
	externalClient.RCToken = ""
	for _, external := range state.ExternalTransfers {
		view := ExternalTransferView{ExternalTransfer: external, UpdatedAt: next.UpdatedAt}
		stats, err := externalClient.Stats(ctx, external.RCPort)
		if err == nil {
			view.Available = true
			view.Stats = stats
			view.Tree = TransferTree(stats.Transferring)
		}
		next.External = append(next.External, view)
		if external.BlockQueue && (view.Available || (external.OwnerPID > 0 && processExists(external.OwnerPID))) {
			next.QueueBlockReason = external.Name + "运行中，新队列等待接续"
		}
	}
	if state.Handoff != nil && state.Handoff.Status != "complete" && state.Handoff.Status != "returned" {
		next.QueueBlockReason = "Imported tasks are waiting for the previous client to finish its active step"
	}
	for _, job := range state.Jobs {
		if job.Status == "interrupted" && interruptedProcessActive(job) {
			next.QueueBlockReason = "等待上次任务的进程结束"
		}
	}
	if time.Since(r.resourceAt) > 15*time.Second {
		r.resources, r.cpuReadings = sampleResources(ctx, os.Getpid(), r.cpuReadings)
		r.resourceAt = time.Now()
	}
	next.Resources = r.resources
	old := r.Snapshot()
	next.Version, next.Remotes, next.CatalogError = old.Version, old.Remotes, old.CatalogError
	if time.Since(r.catalogAt) > time.Minute {
		if client.Path == "" {
			next.Version, next.CatalogError = "", "rclone engine is not installed; open Settings to install or select it"
			next.Remotes = nil
		} else {
			catalogCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			next.Version, _ = client.Version(catalogCtx)
			remotes, err := client.Remotes(catalogCtx)
			cancel()
			next.Remotes = remotes
			if err != nil {
				next.CatalogError = err.Error()
			} else {
				next.CatalogError = ""
			}
		}
		r.catalogAt = time.Now()
	}
	next.Mounts, _ = inspectMounts(ctx, state.Mounts)
	annotateMountOwnership(next.Mounts, state)
	r.mu.Lock()
	r.snapshot = next
	r.mu.Unlock()
}

func (r *Runtime) setEngine(client RcloneClient) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rclone = client
}

func (r *Runtime) Snapshot() RuntimeSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := r.snapshot
	result.External = append([]ExternalTransferView(nil), result.External...)
	result.Remotes = append([]RemoteInfo(nil), result.Remotes...)
	result.Mounts = append([]MountView(nil), result.Mounts...)
	result.Resources.Processes = append([]ProcessResource(nil), result.Resources.Processes...)
	return result
}

func (r *Runtime) Busy() bool {
	busy := false
	var external []ExternalTransfer
	r.store.Read(func(state State) {
		for _, job := range state.Jobs {
			if job.Status == "interrupted" && interruptedProcessActive(job) {
				busy = true
				return
			}
		}
		if len(state.ExternalTransfers) > 0 {
			external = append([]ExternalTransfer(nil), state.ExternalTransfers...)
		}
	})
	if busy {
		return true
	}
	if len(external) == 0 {
		return false
	}
	views := r.Snapshot().External
	for _, ext := range external {
		if ext.OwnerPID > 0 && processExists(ext.OwnerPID) {
			return true
		}
		for _, view := range views {
			if view.ID == ext.ID && view.Available {
				return true
			}
		}
	}
	return false
}
