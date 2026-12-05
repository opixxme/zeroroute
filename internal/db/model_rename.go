// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"strings"
	"time"
)

// RenameCustomModelReferences follows a custom-model rename through every
// place that names the model by its address.
//
// A rename changes the kv key (alias|id|type) and the id clients send as
// "<alias>/<id>", so every stored reference to the old address must move with
// it or it dangles: combo members ("alias/old"), per-key model allowlists,
// model aliases pointing at the row, and the provider's disabled-model list
// (bare ids under the provider's alias).
//
// The whole sweep runs in one transaction: a rename that moved the model but
// left a combo pointing at the old address would fail that combo's next
// request with "model not found", and a half-moved allowlist is worse than an
// unmoved one. Renames is old kv key -> new kv key; an entry whose address
// cannot be derived from its key is skipped rather than guessed at.
func (r *Repo) RenameCustomModelReferences(ctx context.Context, renames map[string]string) (combosUpdated, keysUpdated int, err error) {
	if len(renames) == 0 {
		return 0, 0, nil
	}

	// One entry per rename: the prefixed address combos/allowlists/aliases
	// store, plus the bare id the disabled list stores under the alias.
	type renameAddrs struct {
		alias, oldID, oldAddr, newAddr string
	}
	addrs := make([]renameAddrs, 0, len(renames))
	byOldAddr := make(map[string]string, len(renames))
	byAliasOldID := make(map[string]string, len(renames))
	for oldKey, newKey := range renames {
		oldParts := strings.Split(oldKey, "|")
		newParts := strings.Split(newKey, "|")
		if len(oldParts) < 2 || len(newParts) < 2 {
			continue
		}
		alias, oldID, newID := oldParts[0], oldParts[1], newParts[1]
		if alias == "" || oldID == "" || newID == "" || oldID == newID {
			continue
		}
		oldAddr, newAddr := alias+"/"+oldID, alias+"/"+newID
		addrs = append(addrs, renameAddrs{alias, oldID, oldAddr, newAddr})
		byOldAddr[oldAddr] = newAddr
		byAliasOldID[alias+"\x00"+oldID] = newID
	}
	if len(addrs) == 0 {
		return 0, 0, nil
	}
	hasAllowlist := r.HasAllowedModelsTable()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("rename custom model references: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Combos: members are prefixed addresses, replaced exactly. A bare id in
	// a combo is a combo/alias name, not this model, so it is left alone.
	comboRows, err := tx.QueryContext(ctx, `SELECT id, models FROM combos`)
	if err != nil {
		return 0, 0, fmt.Errorf("rename custom model references: read combos: %w", err)
	}
	type comboRewrite struct {
		id, models string
	}
	rewrites := make([]comboRewrite, 0)
	for comboRows.Next() {
		var id, raw string
		if err := comboRows.Scan(&id, &raw); err != nil {
			comboRows.Close()
			return 0, 0, fmt.Errorf("rename custom model references: scan combo: %w", err)
		}
		var members []string
		if err := json.Unmarshal([]byte(raw), &members); err != nil {
			continue
		}
		changed := false
		for i, m := range members {
			if next, ok := byOldAddr[m]; ok {
				members[i] = next
				changed = true
			}
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(members)
		if err != nil {
			comboRows.Close()
			return 0, 0, fmt.Errorf("rename custom model references: encode combo %s: %w", id, err)
		}
		rewrites = append(rewrites, comboRewrite{id, string(encoded)})
	}
	if err := comboRows.Err(); err != nil {
		comboRows.Close()
		return 0, 0, fmt.Errorf("rename custom model references: iterate combos: %w", err)
	}
	comboRows.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, rw := range rewrites {
		if _, err := tx.ExecContext(ctx,
			`UPDATE combos SET models = ?, updatedAt = ? WHERE id = ?`, rw.models, now, rw.id,
		); err != nil {
			return 0, 0, fmt.Errorf("rename custom model references: update combo %s: %w", rw.id, err)
		}
		combosUpdated++
	}

	// Per-key allowlists: one UPDATE per renamed address (the table is keyed
	// by (key, model), so the statement is an indexed point write, not a
	// scan). A key whose allowlist never named the model is untouched.
	if hasAllowlist {
		for _, a := range addrs {
			res, err := tx.ExecContext(ctx,
				`UPDATE `+modelAccessTable+` SET model = ? WHERE model = ?`, a.newAddr, a.oldAddr,
			)
			if err != nil {
				return 0, 0, fmt.Errorf("rename custom model references: update allowlist %s: %w", a.oldAddr, err)
			}
			if n, err := res.RowsAffected(); err == nil {
				keysUpdated += int(n)
			}
		}
	}

	// Model aliases: an alias whose target is the old address follows it.
	// The stored value is a JSON string, so it is parsed (parseJSONString)
	// and re-encoded the same way.
	aliasRows, err := tx.QueryContext(ctx, `SELECT key, value FROM kv WHERE scope = 'modelAliases'`)
	if err != nil {
		return 0, 0, fmt.Errorf("rename custom model references: read aliases: %w", err)
	}
	type kvRewrite struct {
		scope, key, value string
	}
	aliasRewrites := make([]kvRewrite, 0)
	for aliasRows.Next() {
		var key, raw string
		if err := aliasRows.Scan(&key, &raw); err != nil {
			aliasRows.Close()
			return 0, 0, fmt.Errorf("rename custom model references: scan alias: %w", err)
		}
		if next, ok := byOldAddr[parseJSONString(raw)]; ok {
			encoded, err := json.Marshal(next)
			if err != nil {
				aliasRows.Close()
				return 0, 0, fmt.Errorf("rename custom model references: encode alias %s: %w", key, err)
			}
			aliasRewrites = append(aliasRewrites, kvRewrite{"modelAliases", key, string(encoded)})
		}
	}
	if err := aliasRows.Err(); err != nil {
		aliasRows.Close()
		return 0, 0, fmt.Errorf("rename custom model references: iterate aliases: %w", err)
	}
	aliasRows.Close()
	for _, rw := range aliasRewrites {
		if _, err := tx.ExecContext(ctx,
			`UPDATE kv SET value = ? WHERE scope = ? AND key = ?`, rw.value, rw.scope, rw.key,
		); err != nil {
			return 0, 0, fmt.Errorf("rename custom model references: update alias %s: %w", rw.key, err)
		}
	}

	// Disabled lists: one JSON array of bare ids per provider alias. Only
	// the renamed model's own provider row can name its old id.
	disabledRows, err := tx.QueryContext(ctx, `SELECT key, value FROM kv WHERE scope = 'disabledModels'`)
	if err != nil {
		return 0, 0, fmt.Errorf("rename custom model references: read disabled: %w", err)
	}
	disabledRewrites := make([]kvRewrite, 0)
	for disabledRows.Next() {
		var key, raw string
		if err := disabledRows.Scan(&key, &raw); err != nil {
			disabledRows.Close()
			return 0, 0, fmt.Errorf("rename custom model references: scan disabled: %w", err)
		}
		var ids []string
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			continue
		}
		changed := false
		for i, id := range ids {
			if next, ok := byAliasOldID[key+"\x00"+id]; ok {
				ids[i] = next
				changed = true
			}
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			disabledRows.Close()
			return 0, 0, fmt.Errorf("rename custom model references: encode disabled %s: %w", key, err)
		}
		disabledRewrites = append(disabledRewrites, kvRewrite{"disabledModels", key, string(encoded)})
	}
	if err := disabledRows.Err(); err != nil {
		disabledRows.Close()
		return 0, 0, fmt.Errorf("rename custom model references: iterate disabled: %w", err)
	}
	disabledRows.Close()
	for _, rw := range disabledRewrites {
		if _, err := tx.ExecContext(ctx,
			`UPDATE kv SET value = ? WHERE scope = ? AND key = ?`, rw.value, rw.scope, rw.key,
		); err != nil {
			return 0, 0, fmt.Errorf("rename custom model references: update disabled %s: %w", rw.key, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("rename custom model references: commit: %w", err)
	}
	return combosUpdated, keysUpdated, nil
}
