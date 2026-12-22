package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/lme"
	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
	"example.com/loadtest/internal/worker"
)

type planRunRequest struct {
	TargetRate     float64 `json:"target_rate"`
	DurationSec    int     `json:"duration_sec"`
	WorkerCount    int     `json:"worker_count"`
	Seed           int64   `json:"seed"`
	MixID          string  `json:"mix_id"`
	TargetMessages int64   `json:"target_messages"`
	Protocol       string  `json:"protocol"`
}

type planShard struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	Seed       int64   `json:"seed"`
}

// protocolTraffic is the estimated traffic volume for a single canonical
// protocol (FIX or BIN).
type protocolTraffic struct {
	Protocol        string  `json:"protocol"`
	Messages        int64   `json:"messages"`
	AvgMessageBytes float64 `json:"avg_message_bytes"`
	EstPayloadBytes int64   `json:"est_payload_bytes"`
	EstPcapBytes    int64   `json:"est_pcap_bytes"`
}

func zeroProtocolTraffic() map[string]protocolTraffic {
	return map[string]protocolTraffic{
		"FIX": {Protocol: "FIX"},
		"BIN": {Protocol: "BIN"},
	}
}

type planRunResponse struct {
	Total       int64       `json:"total"`
	WorkerCount int         `json:"worker_count"`
	Shards      []planShard `json:"shards"`

	// Traffic estimates; populated when mix_id is provided. The scalar fields
	// are the totals across all included protocols so existing callers keep
	// working; by_protocol breaks them down per protocol.
	AvgMessageBytes float64                    `json:"avg_message_bytes"`
	EstPayloadBytes int64                      `json:"est_payload_bytes"`
	EstPcapBytes    int64                      `json:"est_pcap_bytes"`
	ByProtocol      map[string]protocolTraffic `json:"by_protocol"`
}

type createRunRequest struct {
	Name             string   `json:"name"`
	PlanID           string   `json:"plan_id"`
	MixID            string   `json:"mix_id"`
	Username         string   `json:"username"`
	TargetMessages   int64    `json:"target_messages"`
	TargetRate       float64  `json:"target_rate"`
	DurationSec      int      `json:"duration_sec"`
	RatePerWorker    float64  `json:"rate_per_worker"`
	WorkerCount      int      `json:"worker_count"`
	FixWorkers       int      `json:"fix_workers"`
	BinWorkers       int      `json:"bin_workers"`
	FixRatePerWorker float64  `json:"fix_rate_per_worker"`
	BinRatePerWorker float64  `json:"bin_rate_per_worker"`
	FixUserIDs       []string `json:"fix_user_ids"`
	BinUserIDs       []string `json:"bin_user_ids"`
	Endpoints        []string `json:"endpoints"`
	Seed             int64    `json:"seed"`
	Protocol         string   `json:"protocol"`
}

// runProtocolPlan is the resolved worker/rate configuration for one included
// protocol in a createRun request.
type runProtocolPlan struct {
	protocol      string
	count         int64
	workers       int
	ratePerWorker float64
	rate          float64
	protoIdx      int
}

// runView augments a stored run with the plan name for API responses.
type runView struct {
	store.RunRecord
	PlanName string `json:"plan_name"`
}

type statusShard struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	State      string  `json:"state"`
	Protocol   string  `json:"protocol"`
}

type runStatsRequest struct {
	Protocol string `json:"protocol"`
	store.RunStats
}

// normalizeProtocol maps a client supplied protocol label to the canonical
// FIX or BIN key used by run_protocol_stats.
func normalizeProtocol(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "FIX":
		return "FIX", true
	case "LME", "BIN":
		return "BIN", true
	default:
		return "", false
	}
}

type runStatusResponse struct {
	ID             string        `json:"id"`
	State          string        `json:"state"`
	PlanName       string        `json:"plan_name"`
	TargetMessages int64         `json:"target_messages"`
	TotalMessages  int64         `json:"total_messages"`
	Shards         []statusShard `json:"shards"`
}

type protocolFilter struct {
	all      bool
	protocol string
}

// parseProtocolFilter interprets the optional run protocol filter. Empty,
// "mixed" and "all" include every protocol present in the mix; "fix" and
// "bin"/"lme" narrow the run to a single protocol.
func parseProtocolFilter(raw string) (protocolFilter, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "mixed", "all":
		return protocolFilter{all: true}, true
	case "fix":
		return protocolFilter{protocol: "fix"}, true
	case "lme", "bin":
		return protocolFilter{protocol: "bin"}, true
	default:
		return protocolFilter{}, false
	}
}

type protocolAllocation struct {
	protocol string
	weight   float64
	count    int64
	shards   int
	protoIdx int
}

// planProtocolWeights sums mix item weights per canonical protocol, loading
// each template to resolve its protocol. Missing templates surface as
// store.ErrNotFound; unsupported template protocols surface as validation
// errors.
func (h *handlers) planProtocolWeights(ctx context.Context, mixID string) (map[string]float64, error) {
	mixRec, err := h.store.GetMix(ctx, mixID)
	if err != nil {
		return nil, err
	}
	weights := map[string]float64{}
	for _, it := range mixRec.Items {
		tpl, err := h.store.GetTemplate(ctx, it.TemplateID)
		if err != nil {
			return nil, err
		}
		protocol, ok := store.NormalizeUserProtocol(tpl.Protocol)
		if !ok {
			return nil, fmt.Errorf("template %s has unsupported protocol %q", tpl.ID, tpl.Protocol)
		}
		if it.Weight > 0 {
			weights[protocol] += it.Weight
		}
	}
	return weights, nil
}

// allocateProtocols splits total messages across the included protocols. The
// last protocol receives the remainder so the allocations always sum to total.
func allocateProtocols(weights map[string]float64, filter protocolFilter, total int64, workers int) ([]protocolAllocation, error) {
	if !filter.all {
		w, ok := weights[filter.protocol]
		if !ok || w <= 0 {
			return nil, fmt.Errorf("protocol %s is not present in the mix", filter.protocol)
		}
		weights = map[string]float64{filter.protocol: w}
	}
	order := make([]string, 0, len(weights))
	var sumWeight float64
	for p, w := range weights {
		if w > 0 {
			order = append(order, p)
			sumWeight += w
		}
	}
	if len(order) == 0 || sumWeight <= 0 {
		return nil, errors.New("mix has no protocol messages")
	}
	sort.Strings(order)

	allocs := make([]protocolAllocation, 0, len(order))
	var assigned int64
	for i, p := range order {
		weight := weights[p] / sumWeight
		var count int64
		if i == len(order)-1 {
			count = total - assigned
		} else {
			count = int64(math.Round(float64(total) * weight))
		}
		if count <= 0 {
			continue
		}
		shards := int(math.Round(float64(workers) * weight))
		if shards < 1 {
			shards = 1
		}
		allocs = append(allocs, protocolAllocation{
			protocol: p,
			weight:   weight,
			count:    count,
			shards:   shards,
			protoIdx: i,
		})
		assigned += count
	}
	if len(allocs) == 0 {
		return nil, errors.New("run has zero total messages")
	}
	return allocs, nil
}

func validateCreateRun(req createRunRequest) string {
	if req.Name == "" {
		return "name is required"
	}
	if req.TargetRate <= 0 {
		return "target_rate must be positive"
	}
	if req.DurationSec <= 0 {
		return "duration_sec must be positive"
	}
	if req.WorkerCount <= 0 {
		return "worker_count must be positive"
	}
	if len(req.Endpoints) == 0 {
		return "endpoints are required"
	}
	if req.MixID != "" && !isValidUUID(req.MixID) {
		return "mix_id must be a valid UUID"
	}
	return ""
}

func recordToModel(r store.RunRecord) model.Run {
	return model.Run{
		ID:          r.ID,
		Name:        r.Name,
		MixID:       r.MixID,
		TargetRate:  r.TargetRate,
		DurationSec: r.DurationSec,
		WorkerCount: r.WorkerCount,
		Endpoints:   r.Endpoints,
		Seed:        r.Seed,
		State:       model.RunState(r.State),
	}
}

func (h *handlers) planRun(w http.ResponseWriter, r *http.Request) {
	var req planRunRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.WorkerCount <= 0 {
		writeError(w, http.StatusBadRequest, "worker_count must be positive")
		return
	}
	filter, ok := parseProtocolFilter(req.Protocol)
	if !ok {
		writeError(w, http.StatusBadRequest, "protocol must be fix, bin, mixed, or all")
		return
	}

	var total int64
	var rate float64
	if req.TargetMessages > 0 {
		total = req.TargetMessages
		rate = req.TargetRate
		if rate <= 0 {
			if req.DurationSec > 0 {
				rate = float64(total) / float64(req.DurationSec)
			} else {
				rate = float64(total)
			}
		}
	} else {
		if req.TargetRate <= 0 || req.DurationSec <= 0 {
			writeError(w, http.StatusBadRequest, "target_rate and duration_sec must be positive")
			return
		}
		total = int64(req.TargetRate * float64(req.DurationSec))
		rate = req.TargetRate
	}
	if total <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "run has zero total messages")
		return
	}

	shards := worker.PlanShards(total, req.WorkerCount, rate, req.Seed)
	resp := planRunResponse{
		Total:       total,
		WorkerCount: len(shards),
		Shards:      make([]planShard, len(shards)),
		ByProtocol:  zeroProtocolTraffic(),
	}
	for i, s := range shards {
		resp.Shards[i] = planShard{
			ID:         s.ID,
			StartIndex: s.StartIndex,
			Count:      s.Count,
			Rate:       s.Rate,
			Seed:       s.Seed,
		}
	}

	if req.MixID != "" {
		if !isValidUUID(req.MixID) {
			writeError(w, http.StatusBadRequest, "mix_id must be a valid UUID")
			return
		}
		estimates, avg, payloadBytes, pcapBytes, err := h.estimateTraffic(r.Context(), req.MixID, req.Seed, total, filter)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "mix not found")
				return
			}
			writeError(w, http.StatusUnprocessableEntity, "cannot estimate traffic volume: "+err.Error())
			return
		}
		resp.ByProtocol = estimates
		resp.AvgMessageBytes = avg
		resp.EstPayloadBytes = payloadBytes
		resp.EstPcapBytes = pcapBytes
	}

	writeJSON(w, http.StatusOK, resp)
}

// estimateTraffic renders a sample of messages for each included protocol and
// estimates the total wire volume for a run of `total` messages. Message size is
// protocol aware: FIX bodies are counted in bytes; LME templates are hex
// strings, so the on-wire size is half the string length. pcapBytes adds an
// approximate per-frame overhead (Ethernet + IP/TCP + pcap record) on top of the
// payload.
func (h *handlers) estimateTraffic(ctx context.Context, mixID string, seed, total int64, filter protocolFilter) (map[string]protocolTraffic, float64, int64, int64, error) {
	mixRec, err := h.store.GetMix(ctx, mixID)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	mix := model.Mix{ID: mixRec.ID, Name: mixRec.Name, Items: mixRec.Items}
	if len(mix.Items) == 0 {
		return nil, 0, 0, 0, errors.New("mix has no items")
	}

	templates := map[string]model.Template{}
	rulesBy := map[string]map[string]model.Rule{}
	weights := map[string]float64{}
	for _, it := range mix.Items {
		if _, ok := templates[it.TemplateID]; !ok {
			tr, e := h.store.GetTemplate(ctx, it.TemplateID)
			if e != nil {
				return nil, 0, 0, 0, e
			}
			templates[tr.ID] = model.Template{ID: tr.ID, Name: tr.Name, Protocol: tr.Protocol, Body: tr.Body}
			rrs, e := h.store.ListRules(ctx, it.TemplateID)
			if e != nil {
				return nil, 0, 0, 0, e
			}
			rm := map[string]model.Rule{}
			for _, rr := range rrs {
				rm[rr.Field] = model.Rule{ID: rr.ID, TemplateID: rr.TemplateID, Field: rr.Field, Type: rr.Type, Params: rr.Params}
			}
			rulesBy[it.TemplateID] = rm
		}
		protocol, ok := store.NormalizeUserProtocol(templates[it.TemplateID].Protocol)
		if !ok {
			return nil, 0, 0, 0, fmt.Errorf("template %s has unsupported protocol %q", it.TemplateID, templates[it.TemplateID].Protocol)
		}
		if it.Weight > 0 {
			weights[protocol] += it.Weight
		}
	}

	allocs, err := allocateProtocols(weights, filter, total, 1)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	cat, _ := h.store.GetInstrumentCatalog(ctx)

	estimates := zeroProtocolTraffic()
	const samples = 100
	const frameOverhead = 84 // Ethernet (14) + IP/TCP (40) + pcap record (~16), approximate
	var totalPayload, totalPcap, totalMessages int64
	for _, a := range allocs {
		if a.count <= 0 {
			continue
		}
		filtered := model.Mix{ID: mix.ID, Name: mix.Name}
		for _, it := range mix.Items {
			p, ok := store.NormalizeUserProtocol(templates[it.TemplateID].Protocol)
			if ok && p == a.protocol {
				filtered.Items = append(filtered.Items, it)
			}
		}
		if len(filtered.Items) == 0 {
			continue
		}
		resolver := generate.NewMixResolver(filtered, templates, rulesBy, generate.Catalog(cat), seed, 0, 0)
		var sum float64
		counted := 0
		for i := 0; i < samples; i++ {
			c := generate.Context{Seed: seed, Shard: 0, Index: int64(i), Ref: resolver}
			tid, e := generate.SelectTemplate(filtered, c)
			if e != nil {
				return nil, 0, 0, 0, e
			}
			tmpl, ok := templates[tid]
			if !ok {
				continue
			}
			msg, e := generate.Render(tmpl, rulesBy[tid], c, generate.Catalog(cat))
			if e != nil {
				if errors.Is(e, generate.ErrNoReference) {
					continue
				}
				return nil, 0, 0, 0, e
			}
			size := len(msg)
			if tmpl.Protocol == "lme" {
				if strings.HasPrefix(strings.TrimSpace(msg), "{") {
					frame, e := lme.EncodeJSON([]byte(msg), lme.Header{SeqNum: 1, CompID: "LOADTEST", SendingTime: time.Unix(0, 0)})
					if e != nil {
						return nil, 0, 0, 0, fmt.Errorf("encode binary sample: %w", e)
					}
					size = len(frame)
				} else {
					size /= 2
				}
			}
			sum += float64(size)
			counted++
		}
		avg := 0.0
		if counted > 0 {
			avg = sum / float64(counted)
		}
		// Samples without a referencable prior message are skipped at run time;
		// scale the traffic estimate by the fraction that actually renders.
		sentCount := int64(math.Round(float64(a.count) * float64(counted) / float64(samples)))
		payload := int64(avg * float64(sentCount))
		pcap := int64((avg + frameOverhead) * float64(sentCount))
		key := strings.ToUpper(a.protocol)
		estimates[key] = protocolTraffic{
			Protocol:        key,
			Messages:        a.count,
			AvgMessageBytes: avg,
			EstPayloadBytes: payload,
			EstPcapBytes:    pcap,
		}
		totalPayload += payload
		totalPcap += pcap
		totalMessages += a.count
	}

	// With a single included protocol the scalar fields mirror that protocol
	// exactly; otherwise they are the message-weighted totals across protocols.
	if len(allocs) == 1 {
		pe := estimates[strings.ToUpper(allocs[0].protocol)]
		return estimates, pe.AvgMessageBytes, pe.EstPayloadBytes, pe.EstPcapBytes, nil
	}
	var avg float64
	if totalMessages > 0 {
		avg = float64(totalPayload) / float64(totalMessages)
	}
	return estimates, avg, totalPayload, totalPcap, nil
}

func (h *handlers) planNames(ctx context.Context) (map[string]string, error) {
	mixes, err := h.store.ListMixes(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(mixes))
	for _, m := range mixes {
		names[m.ID] = m.Name
	}
	return names, nil
}

func (h *handlers) planNameFor(ctx context.Context, mixID string) (string, error) {
	if mixID == "" {
		return "", nil
	}
	mix, err := h.store.GetMix(ctx, mixID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		}
		return "", err
	}
	return mix.Name, nil
}

func (h *handlers) runViews(ctx context.Context, runs []store.RunRecord) ([]runView, error) {
	names, err := h.planNames(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]runView, len(runs))
	for i, r := range runs {
		views[i] = runView{RunRecord: r, PlanName: names[r.MixID]}
	}
	return views, nil
}

// loadRunUsers resolves selected credential IDs, requiring each to exist, be
// enabled, and match the requested canonical protocol. It returns a client
// message and HTTP status when validation fails (status 0 means success).
func (h *handlers) loadRunUsers(ctx context.Context, ids []string, want string) ([]store.WorkerUser, string, int) {
	users := make([]store.WorkerUser, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		u, err := h.store.GetUser(ctx, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, "worker user " + id + " not found", http.StatusBadRequest
			}
			return nil, "cannot load worker user " + id, http.StatusInternalServerError
		}
		if !u.Enabled {
			return nil, "worker user " + id + " is disabled", http.StatusBadRequest
		}
		if u.Protocol != want {
			return nil, "worker user " + id + " is not a " + want + " user", http.StatusBadRequest
		}
		users = append(users, u)
	}
	return users, "", 0
}

func uniqueEndpoints(users []store.WorkerUser) []string {
	seen := make(map[string]bool, len(users))
	endpoints := make([]string, 0, len(users))
	for _, u := range users {
		if seen[u.Endpoint] {
			continue
		}
		seen[u.Endpoint] = true
		endpoints = append(endpoints, u.Endpoint)
	}
	return endpoints
}

func (h *handlers) createRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	planID := req.PlanID
	if planID == "" {
		planID = req.MixID
	}
	req.MixID = planID
	username := req.Username
	if username == "" {
		username = "loadtest"
	}

	filter, ok := parseProtocolFilter(req.Protocol)
	if !ok {
		writeError(w, http.StatusBadRequest, "protocol must be fix, bin, mixed, or all")
		return
	}

	ctx := r.Context()
	explicit := req.FixWorkers > 0 || req.BinWorkers > 0 ||
		req.FixRatePerWorker > 0 || req.BinRatePerWorker > 0
	hasSelectedUsers := len(req.FixUserIDs) > 0 || len(req.BinUserIDs) > 0

	var total int64
	if req.TargetMessages > 0 {
		if planID == "" {
			writeError(w, http.StatusBadRequest, "plan_id is required for target_messages runs")
			return
		}
		if !isValidUUID(planID) {
			writeError(w, http.StatusBadRequest, "plan_id must be a valid UUID")
			return
		}
		total = req.TargetMessages
	} else {
		if req.TargetRate <= 0 || req.DurationSec <= 0 {
			writeError(w, http.StatusBadRequest, "target_rate and duration_sec must be positive")
			return
		}
		if req.MixID != "" && !isValidUUID(req.MixID) {
			writeError(w, http.StatusBadRequest, "mix_id must be a valid UUID")
			return
		}
		total = int64(req.TargetRate * float64(req.DurationSec))
		if total <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "run has zero total messages")
			return
		}
	}
	if !explicit && req.WorkerCount <= 0 {
		writeError(w, http.StatusBadRequest, "worker_count must be positive")
		return
	}
	if !hasSelectedUsers && len(req.Endpoints) == 0 {
		writeError(w, http.StatusBadRequest, "endpoints are required")
		return
	}

	baseRate := req.RatePerWorker
	if !explicit && baseRate <= 0 {
		if req.TargetMessages == 0 && req.WorkerCount > 0 {
			baseRate = req.TargetRate / float64(req.WorkerCount)
		}
		if baseRate <= 0 {
			baseRate = defaultRatePerWorker
		}
	}

	var weights map[string]float64
	if planID != "" {
		var err error
		weights, err = h.planProtocolWeights(ctx, planID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "plan or template not found")
				return
			}
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	} else {
		weights = map[string]float64{"fix": 1}
		if !filter.all {
			weights = map[string]float64{filter.protocol: 1}
		}
	}
	allocs, err := allocateProtocols(weights, filter, total, req.WorkerCount)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	runProtocol := allocs[0].protocol
	if len(allocs) > 1 {
		runProtocol = "mixed"
	}

	var fixWorkers, binWorkers int
	var fixRate, binRate float64
	var targetRate float64
	var duration int
	plans := make([]runProtocolPlan, 0, len(allocs))
	for _, a := range allocs {
		workers := 0
		rateP := 0.0
		if explicit {
			switch a.protocol {
			case "fix":
				workers, rateP = req.FixWorkers, req.FixRatePerWorker
			case "bin":
				workers, rateP = req.BinWorkers, req.BinRatePerWorker
			}
		} else {
			workers = int(math.Round(float64(req.WorkerCount) * a.weight))
			if workers < 1 {
				workers = 1
			}
			rateP = baseRate
		}
		if workers <= 0 || rateP <= 0 {
			writeError(w, http.StatusUnprocessableEntity,
				fmt.Sprintf("%s workers and rate_per_worker must be positive", strings.ToUpper(a.protocol)))
			return
		}
		rateProto := float64(workers) * rateP
		switch a.protocol {
		case "fix":
			fixWorkers, fixRate = workers, rateP
		case "bin":
			binWorkers, binRate = workers, rateP
		}
		targetRate += rateProto
		d := int(math.Ceil(float64(a.count) / rateProto))
		if d < 1 {
			d = 1
		}
		if d > duration {
			duration = d
		}
		plans = append(plans, runProtocolPlan{
			protocol:      a.protocol,
			count:         a.count,
			workers:       workers,
			ratePerWorker: rateP,
			rate:          rateProto,
			protoIdx:      a.protoIdx,
		})
	}

	endpoints := req.Endpoints
	var selectedIDs []string
	if hasSelectedUsers {
		fixUsers, msg, status := h.loadRunUsers(ctx, req.FixUserIDs, "fix")
		if status != 0 {
			writeError(w, status, msg)
			return
		}
		binUsers, msg, status := h.loadRunUsers(ctx, req.BinUserIDs, "bin")
		if status != 0 {
			writeError(w, status, msg)
			return
		}
		for _, p := range plans {
			have := 0
			switch p.protocol {
			case "fix":
				have = len(fixUsers)
			case "bin":
				have = len(binUsers)
			}
			if have < p.workers {
				writeError(w, http.StatusUnprocessableEntity,
					fmt.Sprintf("%s requires at least %d selected users, got %d",
						strings.ToUpper(p.protocol), p.workers, have))
				return
			}
		}
		selected := append(append([]store.WorkerUser{}, fixUsers...), binUsers...)
		endpoints = uniqueEndpoints(selected)
		if len(endpoints) == 0 {
			writeError(w, http.StatusBadRequest, "selected users have no endpoints")
			return
		}
		for _, u := range selected {
			selectedIDs = append(selectedIDs, u.ID)
		}
	}

	id, err := newUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	rec := store.RunRecord{
		ID:               id,
		Name:             req.Name,
		MixID:            planID,
		Username:         username,
		TargetRate:       targetRate,
		TargetMessages:   total,
		DurationSec:      duration,
		WorkerCount:      fixWorkers + binWorkers,
		FixWorkers:       fixWorkers,
		BinWorkers:       binWorkers,
		FixRatePerWorker: fixRate,
		BinRatePerWorker: binRate,
		Endpoints:        endpoints,
		Seed:             req.Seed,
		State:            string(model.StatePending),
		Protocol:         runProtocol,
	}
	if !explicit {
		rec.RatePerWorker = baseRate
	}
	if err := h.store.CreateRun(ctx, rec); err != nil {
		h.storeError(w, err)
		return
	}
	if len(selectedIDs) > 0 {
		if err := h.store.AddRunUsers(ctx, rec.ID, selectedIDs); err != nil {
			h.storeError(w, err)
			return
		}
	}

	var shardRecs []store.ShardRecord
	var sliceRecs []store.SliceRecord
	nextShardID := 0
	sliceIdx := 0
	for _, p := range plans {
		shards := worker.PlanShards(p.count, p.workers, p.rate, rec.Seed+int64(p.protoIdx))
		for _, s := range shards {
			endpoint := ""
			if len(rec.Endpoints) > 0 {
				endpoint = rec.Endpoints[sliceIdx%len(rec.Endpoints)]
			}
			shardRecs = append(shardRecs, store.ShardRecord{
				RunID:      rec.ID,
				ShardID:    nextShardID,
				StartIndex: s.StartIndex,
				Count:      s.Count,
				Rate:       s.Rate,
				State:      string(model.StatePending),
				Protocol:   p.protocol,
			})
			nextShardID++
			sliceRecs = append(sliceRecs, store.SliceRecord{
				RunID:        rec.ID,
				PlanID:       rec.MixID,
				Username:     rec.Username,
				Protocol:     p.protocol,
				Endpoint:     endpoint,
				MessageStart: s.StartIndex,
				MessageCount: s.Count,
				Rate:         s.Rate,
				Seed:         rec.Seed,
				Status:       string(model.StatePending),
			})
			sliceIdx++
		}
	}
	if err := h.store.InsertShards(ctx, shardRecs); err != nil {
		h.storeError(w, err)
		return
	}
	if err := h.store.CreateSlices(ctx, sliceRecs); err != nil {
		h.storeError(w, err)
		return
	}

	resp := map[string]any{"run": rec}
	if h.runs != nil {
		job, err := h.runs.Start(ctx, recordToModel(rec))
		if err != nil {
			_ = h.store.UpdateRunState(ctx, rec.ID, string(model.StateFailed))
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		if err := h.store.UpdateRunState(ctx, rec.ID, string(model.StateRunning)); err != nil {
			h.storeError(w, err)
			return
		}
		if fresh, err := h.store.GetRun(ctx, rec.ID); err == nil {
			rec = fresh
		}
		resp["run"] = rec
		resp["job"] = job
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *handlers) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.store.ListRuns(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	if runs == nil {
		runs = []store.RunRecord{}
	}
	views, err := h.runViews(r.Context(), runs)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views)
}

func (h *handlers) getRun(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	shards, err := h.store.ListShards(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if shards == nil {
		shards = []store.ShardRecord{}
	}
	planName, err := h.planNameFor(ctx, rec.MixID)
	if err != nil {
		h.storeError(w, err)
		return
	}
	statsByProtocol := map[string]*store.ProtocolStats{"FIX": nil, "BIN": nil}
	protocolStats, err := h.store.ListProtocolStats(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	for i := range protocolStats {
		s := protocolStats[i]
		if _, ok := statsByProtocol[s.Protocol]; ok {
			statsByProtocol[s.Protocol] = &s
		}
	}
	view := runView{RunRecord: rec, PlanName: planName}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":               view,
		"shards":            shards,
		"stats":             statsByProtocol["FIX"],
		"stats_by_protocol": statsByProtocol,
	})
}

func (h *handlers) getRunStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	shards, err := h.store.ListShards(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	planName, err := h.planNameFor(ctx, rec.MixID)
	if err != nil {
		h.storeError(w, err)
		return
	}
	resp := runStatusResponse{
		ID:             rec.ID,
		State:          rec.State,
		PlanName:       planName,
		TargetMessages: rec.TargetMessages,
		TotalMessages:  0,
		Shards:         make([]statusShard, len(shards)),
	}
	for i, s := range shards {
		resp.TotalMessages += s.Count
		resp.Shards[i] = statusShard{
			ID:         s.ShardID,
			StartIndex: s.StartIndex,
			Count:      s.Count,
			Rate:       s.Rate,
			State:      s.State,
			Protocol:   s.Protocol,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handlers) createRunStats(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	var req runStatsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	protocol, ok := normalizeProtocol(req.Protocol)
	if !ok {
		writeError(w, http.StatusBadRequest, "protocol must be FIX or BIN")
		return
	}
	stats := store.ProtocolStats{
		RunID:    id,
		Protocol: protocol,
		Messages: req.Messages,
		MeanMS:   req.MeanMS,
		MinMS:    req.MinMS,
		MaxMS:    req.MaxMS,
		P50MS:    req.P50MS,
		P80MS:    req.P80MS,
		P90MS:    req.P90MS,
		P99MS:    req.P99MS,
	}
	if err := h.store.UpsertProtocolStats(ctx, stats); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": stats})
}

// stoppableRunState reports whether a run may transition to STOPPED. Terminal
// states must not be regressed by a late stop request.
func stoppableRunState(state string) bool {
	switch model.RunState(state) {
	case model.StatePending, model.StateRunning, model.StateParsing:
		return true
	default:
		return false
	}
}

func (h *handlers) stopRun(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if !stoppableRunState(rec.State) {
		writeError(w, http.StatusConflict, "run cannot be stopped in state "+rec.State)
		return
	}
	if h.runs != nil {
		if err := h.runs.Stop(ctx, recordToModel(rec)); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	if err := h.store.UpdateRunState(ctx, rec.ID, string(model.StateStopped)); err != nil {
		h.storeError(w, err)
		return
	}
	rec.State = string(model.StateStopped)
	writeJSON(w, http.StatusOK, map[string]any{"run": rec})
}
