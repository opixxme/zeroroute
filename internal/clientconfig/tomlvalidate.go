// ZRouterX — maintained by https://github.com/opixxme/zeroroute
package clientconfig

import (
	"fmt"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

type tomlDefinitionKind uint8

const (
	tomlImplicitTable tomlDefinitionKind = iota
	tomlDottedTable
	tomlExplicitTable
	tomlArrayTable
	tomlValue
)

type tomlName struct {
	parent int
	key    string
}

type tomlDefinition struct {
	kind  tomlDefinitionKind
	table int
	scope int
}

// tomlValidation records decoded key components by parent namespace, rather
// than searching all earlier siblings as go-toml's SeenTracker does. Each array
// table element and inline table gets its own namespace. Old array elements
// become unreachable without walking or copying their descendants.
//
// Dotted-key tables may be extended only within the header scope that created
// them. A scope number freezes them when a header changes, without repeatedly
// walking a whole subtree. Implicit parents introduced by headers, unlike dotted
// keys, can still be explicitly declared later.
type tomlValidation struct {
	names   map[tomlName]tomlDefinition
	next    int
	current int
	scope   int
	scalars []byte
}

func validateTOML(buf []byte) error {
	v := tomlValidation{names: make(map[tomlName]tomlDefinition)}
	var p unstable.Parser
	p.Reset(buf)
	for p.NextExpression() {
		n := p.Expression()
		var err error
		if n.Kind == unstable.KeyValue {
			err = v.keyValue(n, v.current)
		} else {
			v.scope++
			err = v.header(n)
		}
		if err != nil {
			return err
		}
	}
	if err := p.Error(); err != nil {
		return err
	}
	if len(v.scalars) == 0 {
		return nil
	}
	// The syntax parser fully validates strings and booleans, but leaves
	// numeric bounds, underscores and calendar/time validity to the decoder.
	// Decode those original literals in one array: this retains the library's
	// scalar semantics with exactly one key for its quadratic duplicate tracker.
	v.scalars = append(v.scalars, ']')
	var values struct{ V []any }
	return toml.Unmarshal(v.scalars, &values)
}

func (v *tomlValidation) namespace() int {
	v.next++
	return v.next
}

func (v *tomlValidation) header(n *unstable.Node) error {
	parent := 0
	keys := n.Key()
	for keys.Next() {
		name := tomlName{parent: parent, key: string(keys.Node().Data)}
		if !keys.IsLast() {
			def, exists := v.names[name]
			if exists && def.kind == tomlValue {
				return fmt.Errorf("toml: %q is a value, not a table", name.key)
			}
			if !exists {
				def = tomlDefinition{kind: tomlImplicitTable, table: v.namespace()}
				v.names[name] = def
			}
			parent = def.table
			continue
		}
		var err error
		v.current, err = v.declareTable(name, n.Kind == unstable.ArrayTable)
		if err != nil {
			return err
		}
	}
	return nil
}

func (v *tomlValidation) declareTable(name tomlName, array bool) (int, error) {
	def, exists := v.names[name]
	if array {
		if exists && def.kind != tomlArrayTable {
			return 0, fmt.Errorf("toml: %q is already defined, not an array table", name.key)
		}
		def = tomlDefinition{kind: tomlArrayTable, table: v.namespace()}
	} else {
		if exists && def.kind != tomlImplicitTable {
			return 0, fmt.Errorf("toml: table %q is already defined", name.key)
		}
		if !exists {
			def.table = v.namespace()
		}
		def.kind = tomlExplicitTable
	}
	v.names[name] = def
	return def.table, nil
}

func (v *tomlValidation) keyValue(n *unstable.Node, parent int) error {
	keys := n.Key()
	for keys.Next() {
		name := tomlName{parent: parent, key: string(keys.Node().Data)}
		def, exists := v.names[name]
		if keys.IsLast() {
			if exists {
				return fmt.Errorf("toml: key %q is already defined", name.key)
			}
			v.names[name] = tomlDefinition{kind: tomlValue}
			return v.value(n.Value())
		}
		if !exists {
			def = tomlDefinition{kind: tomlDottedTable, table: v.namespace(), scope: v.scope}
			v.names[name] = def
		} else if def.kind != tomlImplicitTable && !(def.kind == tomlDottedTable && def.scope == v.scope) {
			return fmt.Errorf("toml: cannot extend already defined key or table %q", name.key)
		}
		parent = def.table
	}
	return nil
}

func (v *tomlValidation) value(n *unstable.Node) error {
	switch n.Kind {
	case unstable.InlineTable:
		parent := v.namespace()
		children := n.Children()
		for children.Next() {
			if err := v.keyValue(children.Node(), parent); err != nil {
				return err
			}
		}
	case unstable.Array:
		children := n.Children()
		for children.Next() {
			if err := v.value(children.Node()); err != nil {
				return err
			}
		}
	case unstable.String, unstable.Bool:
		// Already fully validated by unstable.Parser.
	default:
		if len(v.scalars) == 0 {
			v.scalars = append(v.scalars, "V=["...)
		}
		v.scalars = append(v.scalars, n.Data...)
		v.scalars = append(v.scalars, ',')
	}
	return nil
}
