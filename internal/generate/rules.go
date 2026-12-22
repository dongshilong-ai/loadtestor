package generate

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"time"

	"example.com/loadtest/internal/model"
)

// RefFunc resolves a cross-message field reference for the given context. It
// returns the referenced value and whether a match was found.
type RefFunc func(ctx Context, refField, templateID, mode string, maxLookback int64) (any, bool)

type Context struct {
	Seed  int64
	Shard int
	Index int64
	Ref   RefFunc
	// AllowFallback uses the configured fallback when Ref finds no matching
	// prior message. Previews and validation set this; live generation leaves
	// it false so the message can be skipped instead.
	AllowFallback bool
}

// ErrNoReference reports that a live generation context has a reference
// resolver but no prior message matching the reference. Callers should skip
// that message and continue with the next index.
var ErrNoReference = errors.New("generate: no prior message available for reference")

type Catalog map[string]map[string]any

// ApplyRule evaluates a single variation rule for the given context. It is
// deterministic for a given (Seed, Shard, Index, Field) except for timestamp.
// Unknown rule types or missing parameters yield nil.
func ApplyRule(r model.Rule, ctx Context, catalog Catalog) any {
	rng := newRNG(ctx, r.Field)

	switch r.Type {
	case "seq":
		return applySeq(r, ctx)
	case "int_range":
		return applyIntRange(r, rng)
	case "decimal_range":
		return applyDecimalRange(r, rng)
	case "normal":
		return applyNormal(r, rng)
	case "choice":
		return applyChoice(r, rng)
	case "weighted":
		return applyWeighted(r, rng)
	case "lookup":
		return applyLookup(r, catalog)
	case "timestamp":
		return applyTimestamp(r)
	case "ref":
		return applyRef(r, ctx)
	default:
		return nil
	}
}

// applyRef resolves a reference to a previously generated message's field. When
// no resolver is available or it finds no match, a deterministic fallback (if
// configured) is produced so validation/preview can still render a value.
func applyRef(r model.Rule, ctx Context) any {
	refField := "ClOrdID"
	if s, ok := r.Params["ref_field"].(string); ok && s != "" {
		refField = s
	}
	templateID, _ := r.Params["template_id"].(string)
	mode := "previous"
	if s, ok := r.Params["mode"].(string); ok && s != "" {
		mode = s
	}
	maxLookback := int64(1000)
	if f, ok := toFloat(r.Params["max_lookback"]); ok && f > 0 {
		maxLookback = int64(f)
	}

	if ctx.Ref != nil {
		if v, ok := ctx.Ref(ctx, refField, templateID, mode, maxLookback); ok {
			return v
		}
		if !ctx.AllowFallback {
			return ErrNoReference
		}
	}

	// A fallback is configured by providing fallback_start. The prefix may be
	// empty (e.g. numeric binary identifiers), so it is not used as the marker.
	start, hasStart := toFloat(r.Params["fallback_start"])
	if !hasStart {
		return ErrNoReference
	}
	prefix, _ := r.Params["fallback_prefix"].(string)
	step, _ := toFloat(r.Params["fallback_step"])
	return prefix + strconv.FormatInt(int64(start+float64(ctx.Index)*step), 10)
}

func newRNG(ctx Context, field string) *rand.Rand {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d:%d:%d:%s", ctx.Seed, ctx.Shard, ctx.Index, field)
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

func applySeq(r model.Rule, ctx Context) any {
	prefix, ok := r.Params["prefix"].(string)
	if !ok {
		return nil
	}
	start, ok := toFloat(r.Params["start"])
	if !ok {
		return nil
	}
	step, ok := toFloat(r.Params["step"])
	if !ok {
		return nil
	}
	return prefix + strconv.FormatFloat(start+float64(ctx.Index)*step, 'f', -1, 64)
}

func applyIntRange(r model.Rule, rng *rand.Rand) any {
	loF, ok := toFloat(r.Params["min"])
	if !ok {
		return nil
	}
	hiF, ok := toFloat(r.Params["max"])
	if !ok {
		return nil
	}
	if !inInt64Range(loF) || !inInt64Range(hiF) {
		return nil
	}

	lo := int64(math.Round(loF))
	hi := int64(math.Round(hiF))
	if lo > hi {
		return nil
	}

	span := hi - lo
	if span < 0 || span >= math.MaxInt64 {
		return nil
	}
	return lo + rng.Int63n(span+1)
}

func inInt64Range(f float64) bool {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	return f >= float64(math.MinInt64) && f < float64(math.MaxInt64)
}

func applyDecimalRange(r model.Rule, rng *rand.Rand) any {
	loF, ok := toFloat(r.Params["min"])
	if !ok {
		return nil
	}
	hiF, ok := toFloat(r.Params["max"])
	if !ok {
		return nil
	}
	decimals := 2
	if d, ok := toFloat(r.Params["decimals"]); ok {
		decimals = int(math.Round(d))
	}
	if decimals < 0 {
		decimals = 0
	}
	if hiF < loF {
		return nil
	}
	scale := math.Pow(10, float64(decimals))
	v := math.Round((loF+rng.Float64()*(hiF-loF))*scale) / scale
	if v < loF {
		v = loF
	}
	if v > hiF {
		v = hiF
	}
	return v
}

func applyNormal(r model.Rule, rng *rand.Rand) any {
	mean, ok := toFloat(r.Params["mean"])
	if !ok {
		return nil
	}
	std, ok := toFloat(r.Params["std"])
	if !ok {
		return nil
	}
	return rng.NormFloat64()*std + mean
}

func applyChoice(r model.Rule, rng *rand.Rand) any {
	values, ok := r.Params["values"].([]any)
	if !ok || len(values) == 0 {
		return nil
	}
	return values[rng.Intn(len(values))]
}

func applyWeighted(r model.Rule, rng *rand.Rand) any {
	values, ok := r.Params["values"].(map[string]any)
	if !ok || len(values) == 0 {
		return nil
	}

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	total := 0.0
	for _, k := range keys {
		w, ok := toFloat(values[k])
		if !ok {
			return nil
		}
		total += w
	}
	if total <= 0 {
		return nil
	}

	pick := rng.Float64() * total
	cumulative := 0.0
	for _, k := range keys {
		w, _ := toFloat(values[k])
		cumulative += w
		if pick < cumulative {
			return k
		}
	}
	return keys[len(keys)-1]
}

func applyLookup(r model.Rule, catalog Catalog) any {
	instrument, ok := r.Params["instrument"].(string)
	if !ok {
		return nil
	}
	field, ok := r.Params["field"].(string)
	if !ok {
		return nil
	}
	if catalog == nil {
		return nil
	}
	fields, ok := catalog[instrument]
	if !ok {
		return nil
	}
	return fields[field]
}

func applyTimestamp(r model.Rule) any {
	format := time.RFC3339Nano
	if f, ok := r.Params["format"].(string); ok && f != "" {
		format = f
	}
	return time.Now().UTC().Format(format)
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
