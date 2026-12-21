package api

import (
	"context"
	"time"

	"example.com/loadtest/internal/store"
)

// Store is the persistence surface required by the REST API. *store.DB
// satisfies this interface.
type Store interface {
	ListTemplates(ctx context.Context) ([]store.TemplateRecord, error)
	GetTemplate(ctx context.Context, id string) (store.TemplateRecord, error)
	CreateTemplate(ctx context.Context, t store.TemplateRecord) error
	UpdateTemplate(ctx context.Context, t store.TemplateRecord) error
	DeleteTemplate(ctx context.Context, id string) error

	CreateRule(ctx context.Context, r store.RuleRecord) error
	ListRules(ctx context.Context, templateID string) ([]store.RuleRecord, error)
	UpdateRule(ctx context.Context, r store.RuleRecord) error
	DeleteRule(ctx context.Context, id string) error

	CreateMix(ctx context.Context, m store.MixRecord) error
	GetMix(ctx context.Context, id string) (store.MixRecord, error)
	ListMixes(ctx context.Context) ([]store.MixRecord, error)
	UpdateMix(ctx context.Context, m store.MixRecord) error
	DeleteMix(ctx context.Context, id string) error

	ListInstruments(ctx context.Context) ([]string, error)
	GetInstrumentCatalog(ctx context.Context) (map[string]map[string]any, error)

	CreateRun(ctx context.Context, r store.RunRecord) error
	GetRun(ctx context.Context, id string) (store.RunRecord, error)
	ListRuns(ctx context.Context) ([]store.RunRecord, error)
	UpdateRunState(ctx context.Context, id, state string) error
	AddRunUsers(ctx context.Context, runID string, userIDs []string) error
	InsertShards(ctx context.Context, shards []store.ShardRecord) error
	ListShards(ctx context.Context, runID string) ([]store.ShardRecord, error)

	CreateSlices(ctx context.Context, slices []store.SliceRecord) error
	ClaimSlice(ctx context.Context, runID, workerID string) (store.SliceRecord, bool, error)
	CompleteSlice(ctx context.Context, runID string, sliceID int64, status string) error
	ReleaseSlice(ctx context.Context, runID string, sliceID int64, workerID string) error
	SliceStatus(ctx context.Context, runID string) (store.SliceStatus, error)

	CreateUser(ctx context.Context, u store.WorkerUser) error
	CreateUsers(ctx context.Context, users []store.WorkerUser) error
	ListUsers(ctx context.Context) ([]store.WorkerUser, error)
	GetUser(ctx context.Context, id string) (store.WorkerUser, error)
	UpdateUser(ctx context.Context, u store.WorkerUser) error
	DeleteUser(ctx context.Context, id string) error
	ClaimUser(ctx context.Context, runID, protocol, workerID string, lease time.Duration) (store.WorkerUser, bool, error)
	ReleaseUser(ctx context.Context, id, workerID string) error

	UpsertRunStats(ctx context.Context, s store.RunStats) error
	GetRunStats(ctx context.Context, runID string) (store.RunStats, error)
	UpsertProtocolStats(ctx context.Context, s store.ProtocolStats) error
	ListProtocolStats(ctx context.Context, runID string) ([]store.ProtocolStats, error)

	AddEvent(ctx context.Context, e store.EventRecord) error
	ListEvents(ctx context.Context, runID string, limit int) ([]store.EventRecord, error)
}

var _ Store = (*store.DB)(nil)
