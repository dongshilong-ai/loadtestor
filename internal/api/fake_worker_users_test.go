package api

import (
	"context"
	"sort"
	"time"

	"example.com/loadtest/internal/store"
)

func (f *fakeStore) CreateUser(_ context.Context, u store.WorkerUser) error {
	if u.Status == "" {
		u.Status = "AVAILABLE"
	}
	f.users[u.ID] = u
	return nil
}

func (f *fakeStore) CreateUsers(_ context.Context, users []store.WorkerUser) error {
	for _, u := range users {
		if u.Status == "" {
			u.Status = "AVAILABLE"
		}
		f.users[u.ID] = u
	}
	return nil
}

func (f *fakeStore) ListUsers(context.Context) ([]store.WorkerUser, error) {
	out := make([]store.WorkerUser, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeStore) GetUser(_ context.Context, id string) (store.WorkerUser, error) {
	u, ok := f.users[id]
	if !ok {
		return store.WorkerUser{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) UpdateUser(_ context.Context, u store.WorkerUser) error {
	existing, ok := f.users[u.ID]
	if !ok {
		return store.ErrNotFound
	}
	if u.Password == "" {
		u.Password = existing.Password
	}
	u.Status = existing.Status
	u.InUseBy = existing.InUseBy
	u.LeaseExpiresAt = existing.LeaseExpiresAt
	f.users[u.ID] = u
	return nil
}

func (f *fakeStore) DeleteUser(_ context.Context, id string) error {
	if _, ok := f.users[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.users, id)
	return nil
}

func (f *fakeStore) ClaimUser(_ context.Context, runID, protocol, workerID string, lease time.Duration) (store.WorkerUser, bool, error) {
	want, ok := store.NormalizeUserProtocol(protocol)
	if !ok {
		return store.WorkerUser{}, false, store.ErrNotFound
	}
	var selected map[string]bool
	if runID != "" && len(f.runUsers[runID]) > 0 {
		selected = make(map[string]bool, len(f.runUsers[runID]))
		for _, id := range f.runUsers[runID] {
			selected[id] = true
		}
	}
	ids := make([]string, 0, len(f.users))
	for id := range f.users {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if selected != nil && !selected[id] {
			continue
		}
		u := f.users[id]
		if u.Protocol != want || !u.Enabled {
			continue
		}
		if u.Status != "AVAILABLE" {
			continue
		}
		now := time.Now().UTC()
		expires := now.Add(lease)
		u.Status = "IN_USE"
		u.InUseBy = workerID
		u.LeaseExpiresAt = &expires
		f.users[id] = u
		return u, true, nil
	}
	return store.WorkerUser{}, false, nil
}

func (f *fakeStore) ReleaseUser(_ context.Context, id, workerID string) error {
	u, ok := f.users[id]
	if !ok || u.InUseBy != workerID {
		return store.ErrNotFound
	}
	u.Status = "AVAILABLE"
	u.InUseBy = ""
	u.LeaseExpiresAt = nil
	f.users[id] = u
	return nil
}

func (f *fakeStore) ReleaseSlice(_ context.Context, runID string, sliceID int64, workerID string) error {
	f.sliceMu.Lock()
	defer f.sliceMu.Unlock()
	list := f.slices[runID]
	for i := range list {
		if list[i].ID != sliceID {
			continue
		}
		if list[i].ClaimedBy != workerID {
			return store.ErrNotFound
		}
		list[i].Status = "PENDING"
		list[i].ClaimedBy = ""
		list[i].ClaimedAt = nil
		f.slices[runID] = list
		return nil
	}
	return store.ErrNotFound
}
