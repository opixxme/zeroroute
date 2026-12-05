// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"io"
	"math"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
)

// Bulk edit for custom models (port(serenhope) PATCH /api/model-editor/bulk).
//
// PATCH /api/models/custom/bulk — { keys, patch, renames }.
//
// Editing twenty models one at a time is how a multiplier ends up
// half-applied, so the same field is written to every selected model in one
// call. Shared fields (ownedBy, context window, multipliers, target) go in
// `patch`; the id is per-model, so `renames` carries old kv key -> new bare
// id and is applied model by model — two models can never share an id.
//
// Identity: serenhope names models by their callable name, which is globally
// unique there. A ZRouterX custom id is not — the same id can live on several
// providers — so `keys` carries the kv key ("alias|id|type"), the one
// unambiguous identity. `names` is accepted as an alias for `keys` for
// callers shaped like the reference route.
//
// Conflict, decided here (see the route): the reference disagrees with
// itself. Its 2026-10-28 entry says a bulk action re-points neither the name
// nor the target, while the current route accepts `targetModel` in
// BULK_FIELDS and applies it (route.js:295,301) — the "not a re-pointing"
// comment on line 266 only says untouched fields travel back unchanged, i.e.
// a bulk edit does not implicitly re-point. This port follows the current
// route: an explicitly supplied targetModel is stored, validated and
// cycle-checked; an omitted one leaves the stored value alone.
//
// What "re-point" means here is narrower than in serenhope, and that is a
// deliberate divergence, not an oversight: serenhope's studio model is a
// virtual model whose target decides which upstream answers, while a ZRouterX
// custom model's id IS the model id sent upstream (resolveModel returns it
// verbatim) — there is no indirection layer for a stored target to drive, and
// enforcing one on the chat path would cost a full kv-scope scan per request
// with no cache behind it. targetModel is therefore recorded metadata
// (visible via GET /api/models/custom and the edit dialog), validated and
// cycle-checked like the reference, until a cached target lookup lands in
// resolveModel.
//
// Rename reconciliation: a rename moves the row's address ("alias/old" ->
// "alias/new"), so combo members, per-key model allowlists, model aliases
// pointing at the row and the provider's disabled list follow it in one
// transaction (db.RenameCustomModelReferences). A rename that collides with
// another custom model on the same provider, or with a combo name, refuses
// the whole call before any write — like the reference, which refuses the
// call rather than renaming half the selection. Models that disappeared
// between the tick and the Apply are reported in `missing` and dropped,
// never a failure of the whole call.
const maxBulkEditModels = 200

var bulkModelPatchFields = map[string]bool{
	"inputMultiplier":  true,
	"outputMultiplier": true,
	"contextWindow":    true,
	"ownedBy":          true,
	"targetModel":      true,
}

// customModelBulkPatch is the shared-fields half of a bulk edit. Pointers so
// an omitted field leaves the stored value alone; an explicit 0 clears a
// multiplier, which is what the create form does with an empty field too.
type customModelBulkPatch struct {
	InputMultiplier  *float64 `json:"inputMultiplier"`
	OutputMultiplier *float64 `json:"outputMultiplier"`
	ContextWindow    *int     `json:"contextWindow"`
	OwnedBy          *string  `json:"ownedBy"`
	TargetModel      *string  `json:"targetModel"`
}

// customModelBulkRequest is the PATCH /api/models/custom/bulk body.
type customModelBulkRequest struct {
	Keys    []string          `json:"keys"`
	Names   []string          `json:"names"`
	Patch   map[string]any    `json:"patch"`
	Renames map[string]string `json:"renames"`
}

// HandleBulkEditCustomModels handles PATCH /api/models/custom/bulk.
func (h *DashboardHandler) HandleBulkEditCustomModels(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req customModelBulkRequest
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	keys := dedupeBulkKeys(append(req.Keys, req.Names...))
	if len(keys) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "No models selected")
		return
	}
	if len(keys) > maxBulkEditModels {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "Select at most 200 models at once")
		return
	}

	patch, patchMap, err := normalizeBulkModelPatch(req.Patch)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	renames, err := normalizeBulkModelRenames(req.Renames, keys)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(patchMap) == 0 && len(renames) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "No changes given")
		return
	}

	// One read of the scope: every decision below (existence, rename
	// collisions, target chains) is answered from it, never one query per
	// model in a loop.
	scope, err := h.Repo.GetKVScope("customModels")
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// A rename may only land on an id nobody else on the same provider holds:
	// the kv key IS the model's address, so a collision would silently steal
	// another model. The bare id is also checked against combo names, like
	// the reference — a combo answers to its bare name, and a renamed model
	// sharing that spelling is one confused operator away from the wrong
	// target. Both checks run before any write, so a refused call writes
	// nothing.
	if len(renames) > 0 {
		if msg := checkBulkRenameCollisions(renames, scope); msg != "" {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, msg)
			return
		}
		if combos, err := h.Repo.GetCombos(); err == nil {
			if msg := checkBulkRenameComboCollisions(renames, combos); msg != "" {
				handlerutil.WriteJSONError(w, http.StatusBadRequest, msg)
				return
			}
		}
	}

	// A re-point must not loop: the target may name a combo whose members
	// lead back to the model itself, or another custom model whose own target
	// does. The chain is walked from the scope snapshot plus one combos read,
	// never per model.
	if patch.TargetModel != nil {
		target := strings.TrimSpace(*patch.TargetModel)
		combos, err := h.Repo.GetCombos()
		if err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, key := range keys {
			alias, oldID, _ := splitCustomModelKey(key)
			newID := oldID
			if next, ok := renames[key]; ok {
				newID = next
			}
			if target == alias+"/"+oldID || target == alias+"/"+newID {
				handlerutil.WriteJSONError(w, http.StatusBadRequest,
					"Routing "+key+" to "+target+" would loop: a model cannot point at itself")
				return
			}
			if chain := targetCyclePath(target, alias+"/"+newID, studioTargets(scope), combosByName(combos)); chain != nil {
				handlerutil.WriteJSONError(w, http.StatusBadRequest,
					"Routing "+key+" to "+target+" would loop: "+strings.Join(chain, " -> "))
				return
			}
		}
	}

	updated := make([]string, 0, len(keys))
	missing := make([]string, 0)
	writes := make([]db.KVEntry, 0, len(keys))
	deletes := make([]string, 0, len(renames))
	renamed := make(map[string]string, len(renames))

	for _, key := range keys {
		raw, ok := scope[key]
		if !ok {
			missing = append(missing, key)
			continue
		}
		alias, oldID, modelType := splitCustomModelKey(key)
		if alias == "" || oldID == "" {
			missing = append(missing, key)
			continue
		}
		if modelType == "" {
			modelType = "llm"
		}
		// The stored row is decoded as a map, not a struct, so fields the
		// bulk edit does not know about (caps flags, hand-added metadata)
		// travel back exactly as they were read — a bulk edit is not a
		// re-pointing of the untouched fields.
		var stored map[string]any
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			missing = append(missing, key)
			continue
		}
		applyBulkModelPatch(stored, patch)
		nextKey := key
		if nextID, ok := renames[key]; ok {
			// The display name follows the rename only when it was the old
			// id: a hand-picked label stays what the operator picked.
			if name, _ := stored["name"].(string); name == oldID || name == "" {
				stored["name"] = nextID
			}
			stored["id"] = nextID
			nextKey = customModelKey(alias, nextID, modelType)
			renamed[key] = nextKey
			deletes = append(deletes, key)
		}
		encoded, err := json.Marshal(stored)
		if err != nil {
			missing = append(missing, key)
			continue
		}
		writes = append(writes, db.KVEntry{Key: nextKey, Value: string(encoded)})
		updated = append(updated, nextKey)
	}

	// One transaction for the writes, one for the vacated old keys: "N
	// updated" must not leave half the rows behind.
	if err := h.Repo.SetKVMany(r.Context(), "customModels", writes); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.Repo.DeleteKVMany(r.Context(), "customModels", deletes); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := map[string]any{
		"updated": updated,
		"missing": missing,
		"applied": patchMap,
		"renamed": renamed,
	}
	if len(renamed) > 0 {
		// Keys listing an old address follow it rather than pointing at a
		// model that no longer exists. Best-effort like the smart-combo
		// reconcile below: the write already landed, and a reconcile
		// failure must not report the edit itself as failed — but it is
		// reported, not swallowed.
		combosUpdated, keysUpdated, err := h.Repo.RenameCustomModelReferences(r.Context(), renamed)
		if err != nil {
			resp["reconcileError"] = err.Error()
		} else {
			resp["reconciled"] = map[string]int{"combos": combosUpdated, "keys": keysUpdated}
		}
	}
	// A renamed or re-pointed model may join or leave a rule-driven combo.
	h.reconcileSmartCombosBestEffort(r.Context(), "models bulk edited")

	handlerutil.WriteJSON(w, http.StatusOK, resp)
}

// dedupeBulkKeys trims, drops empties and dedupes, keeping request order.
func dedupeBulkKeys(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// normalizeBulkModelPatch whitelists the patch fields and validates them.
// An empty patch is valid only when the call carries renames; the caller
// decides that, because a rename is a change too.
func normalizeBulkModelPatch(raw map[string]any) (*customModelBulkPatch, map[string]any, error) {
	clean := map[string]any{}
	if len(raw) == 0 {
		return &customModelBulkPatch{}, clean, nil
	}
	for key := range raw {
		if !bulkModelPatchFields[key] {
			return nil, nil, errBulkField(key)
		}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, nil, errBulkPatch("patch cannot be encoded")
	}
	var patch customModelBulkPatch
	if err := json.Unmarshal(encoded, &patch); err != nil {
		return nil, nil, errBulkPatch("patch fields have the wrong type")
	}
	for _, v := range []*float64{patch.InputMultiplier, patch.OutputMultiplier} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0) {
			return nil, nil, errBulkPatch("multipliers must be numbers of 0 or more")
		}
	}
	if patch.ContextWindow != nil && *patch.ContextWindow < 0 {
		return nil, nil, errBulkPatch("contextWindow must be a number of 0 or more")
	}
	if patch.OwnedBy != nil {
		owned := strings.TrimSpace(*patch.OwnedBy)
		if len(owned) > 200 {
			return nil, nil, errBulkPatch("ownedBy is too long")
		}
		patch.OwnedBy = &owned
		clean["ownedBy"] = owned
	}
	if patch.TargetModel != nil {
		target := strings.TrimSpace(*patch.TargetModel)
		if target == "" {
			return nil, nil, errBulkPatch("Target model cannot be empty")
		}
		if len(target) > 200 {
			return nil, nil, errBulkPatch("targetModel is too long")
		}
		patch.TargetModel = &target
		clean["targetModel"] = target
	}
	if patch.InputMultiplier != nil {
		clean["inputMultiplier"] = *patch.InputMultiplier
	}
	if patch.OutputMultiplier != nil {
		clean["outputMultiplier"] = *patch.OutputMultiplier
	}
	if patch.ContextWindow != nil {
		clean["contextWindow"] = *patch.ContextWindow
	}
	return &patch, clean, nil
}

// normalizeBulkModelRenames validates the rename map: each source must be one
// of the selected keys, each target a valid model id, and no two renames may
// land on the same id on the same provider. A no-op (same id) is dropped.
func normalizeBulkModelRenames(raw map[string]string, keys []string) (map[string]string, error) {
	out := map[string]string{}
	if len(raw) == 0 {
		return out, nil
	}
	selected := make(map[string]bool, len(keys))
	for _, k := range keys {
		selected[k] = true
	}
	seen := make(map[string]bool, len(raw))
	for from, to := range raw {
		from = strings.TrimSpace(from)
		to = strings.TrimSpace(to)
		if from == "" || to == "" {
			continue
		}
		if !selected[from] {
			return nil, errBulkPatch("Rename \"" + from + "\" is not among the selected models")
		}
		alias, oldID, _ := splitCustomModelKey(from)
		if to == oldID {
			continue
		}
		if reason := invalidModelIDReason(to); reason != "" {
			return nil, errBulkPatch("\"" + to + "\" is not a valid model name: " + reason)
		}
		dupKey := alias + "\x00" + strings.ToLower(to)
		if seen[dupKey] {
			return nil, errBulkPatch("Two models cannot both be named \"" + to + "\"")
		}
		seen[dupKey] = true
		out[from] = to
	}
	return out, nil
}

// checkBulkRenameCollisions refuses a rename whose new id is already held by
// another custom model on the same provider. The check reads the scope
// snapshot the handler already holds, so it costs no extra query.
func checkBulkRenameCollisions(renames map[string]string, scope map[string]string) string {
	taken := make(map[string]bool, len(scope))
	for key := range scope {
		alias, id, _ := splitCustomModelKey(key)
		if alias == "" || id == "" {
			continue
		}
		taken[alias+"\x00"+strings.ToLower(id)] = true
	}
	for from := range renames {
		alias, oldID, _ := splitCustomModelKey(from)
		delete(taken, alias+"\x00"+strings.ToLower(oldID))
	}
	for from, to := range renames {
		alias, _, _ := splitCustomModelKey(from)
		if taken[alias+"\x00"+strings.ToLower(to)] {
			return "\"" + to + "\" is already used by another model"
		}
		taken[alias+"\x00"+strings.ToLower(to)] = true
	}
	return ""
}

// checkBulkRenameComboCollisions refuses a rename whose new id is a combo
// name (case-insensitive, like the reference): the combo answers to its bare
// name, so the renamed model would share its spelling.
func checkBulkRenameComboCollisions(renames map[string]string, combos []*models.Combo) string {
	names := make(map[string]bool, len(combos))
	for _, c := range combos {
		if c != nil {
			names[strings.ToLower(c.Name)] = true
		}
	}
	for _, to := range renames {
		if names[strings.ToLower(to)] {
			return "\"" + to + "\" is already used by a combo"
		}
	}
	return ""
}

// applyBulkModelPatch writes the shared fields onto one stored row. A field
// the patch omits is left exactly as stored; a multiplier of 0 clears it.
func applyBulkModelPatch(stored map[string]any, patch *customModelBulkPatch) {
	if patch.InputMultiplier != nil {
		stored["inputMultiplier"] = *patch.InputMultiplier
	}
	if patch.OutputMultiplier != nil {
		stored["outputMultiplier"] = *patch.OutputMultiplier
	}
	if patch.ContextWindow != nil {
		stored["contextWindow"] = *patch.ContextWindow
	}
	if patch.OwnedBy != nil {
		stored["ownedBy"] = *patch.OwnedBy
	}
	if patch.TargetModel != nil {
		stored["targetModel"] = *patch.TargetModel
	}
}

// studioTargets indexes the stored target of every custom model by its
// prefixed address, for the cycle walk. Rows that do not decode, or carry no
// target, are absent — an absent target is a leaf, not a loop.
func studioTargets(scope map[string]string) map[string]string {
	out := make(map[string]string, len(scope))
	for key, raw := range scope {
		alias, id, _ := splitCustomModelKey(key)
		if alias == "" || id == "" {
			continue
		}
		var cm db.CustomModel
		if err := json.Unmarshal([]byte(raw), &cm); err != nil {
			continue
		}
		if target := strings.TrimSpace(cm.TargetModel); target != "" {
			out[alias+"/"+id] = target
		}
	}
	return out
}

// combosByName indexes combo members by lower-cased combo name, for the cycle
// walk. A combo whose member list does not decode is absent.
func combosByName(combos []*models.Combo) map[string][]string {
	out := make(map[string][]string, len(combos))
	for _, c := range combos {
		if c == nil {
			continue
		}
		var members []string
		if err := json.Unmarshal([]byte(c.Models), &members); err != nil {
			continue
		}
		out[strings.ToLower(c.Name)] = members
	}
	return out
}

// targetCyclePath walks a re-point target through custom-model targets and
// combo members, returning the loop it closes or nil. The path check bounds
// the walk: a target already on the path is a cycle, and anything else is a
// leaf (an upstream model, an unknown combo, a bare id that is neither).
func targetCyclePath(cur, ownAddr string, targets map[string]string, combos map[string][]string, path ...string) []string {
	for _, p := range path {
		if p == cur {
			return append(append([]string{}, path...), cur)
		}
	}
	path = append(path, cur)
	if cur == ownAddr {
		return path
	}
	if strings.Contains(cur, "/") {
		if next, ok := targets[cur]; ok && strings.TrimSpace(next) != "" {
			return targetCyclePath(next, ownAddr, targets, combos, path...)
		}
		return nil
	}
	members, ok := combos[strings.ToLower(cur)]
	if !ok {
		return nil
	}
	for _, m := range members {
		if sub := targetCyclePath(m, ownAddr, targets, combos, path...); sub != nil {
			return sub
		}
	}
	return nil
}

// errBulkField reports a patch field the bulk endpoint refuses.
func errBulkField(field string) error {
	return errBulkPatch("Field \"" + field + "\" cannot be changed in bulk")
}

type errBulkPatch string

func (e errBulkPatch) Error() string { return string(e) }
