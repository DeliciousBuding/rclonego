package core

import (
	"errors"
	"strings"
)

func (a *App) SaveMounts(configs []MountConfig) error {
	a.mountMu.Lock()
	defer a.mountMu.Unlock()
	ids, targets := map[string]bool{}, map[string]bool{}
	for i := range configs {
		configs[i].Drive = NormalizeMountTarget(configs[i].Drive)
		configs[i].Remote = EnsureColonRemote(strings.TrimSpace(configs[i].Remote))
		if err := ValidateMountConfig(configs[i]); err != nil {
			return err
		}
		if ids[configs[i].ID] || targets[configs[i].Drive] {
			return errors.New("mount ids and targets must be unique")
		}
		ids[configs[i].ID], targets[configs[i].Drive] = true, true
	}
	return a.store.Update(func(state *State) error {
		for _, old := range state.Mounts {
			pid := state.OwnedMounts[old.ID]
			if pid <= 0 {
				continue
			}
			active, stale := ownedMountStatus(pid, state.MountIdentities[old.ID])
			if stale {
				delete(state.OwnedMounts, old.ID)
				delete(state.MountIdentities, old.ID)
				continue
			}
			if active {
				matches := false
				for _, cfg := range configs {
					if cfg == old {
						matches = true
						break
					}
				}
				if !matches {
					return errors.New("stop the owned mount before editing or removing its configuration")
				}
			}
		}
		state.Mounts = append([]MountConfig(nil), configs...)
		for id := range state.OwnedMounts {
			if !ids[id] {
				delete(state.OwnedMounts, id)
				delete(state.MountIdentities, id)
			}
		}
		return nil
	})
}

func annotateMountOwnership(mounts []MountView, state State) {
	for i := range mounts {
		if mounts[i].External || mounts[i].ID == "" {
			continue
		}
		if pid := state.OwnedMounts[mounts[i].ID]; pid > 0 {
			recorded := state.MountIdentities[mounts[i].ID]
			mounts[i].Owned = recorded != "" && recorded == processIdentity(pid)
		}
	}
}

func ownedMountStatus(pid int, recordedIdentity string) (active bool, stale bool) {
	if pid <= 0 || !processExists(pid) {
		return false, true
	}
	if recordedIdentity == "" {
		return true, false
	}
	current := processIdentity(pid)
	if current == "" {
		// Unknown identity fails closed: treat as still active, not stale.
		return true, false
	}
	if current != recordedIdentity {
		return false, true
	}
	return true, false
}

// HasActiveOwnedMount reports whether any recorded mount owned by this instance
// is still running or cannot be confirmed stopped.
func (a *App) HasActiveOwnedMount() bool {
	state := a.Snapshot()
	for id, pid := range state.OwnedMounts {
		if pid <= 0 {
			continue
		}
		if active, _ := ownedMountStatus(pid, state.MountIdentities[id]); active {
			return true
		}
	}
	return false
}
