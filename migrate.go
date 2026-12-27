package marketplace

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// Migrate answers the `migrate` row of the kind (D-SCH-5): it rewrites the fields DESIGN removed or renamed in a
// marketplace node and in its families — `name` to `imprint`, `families` to `family`, `keywords` to `keyword`,
// `profiles` to `profile`, `mcp_servers` and `server` to `mcp_server`, a family's `bundle` as `charly-<name>`, which
// is the name the old generator gave it, and `settings.source_path` removed — and names each rewrite in `change`. A
// body that already has the new fields comes back as it is, unchanged, so running the migration again changes
// nothing. What the old node never said — `keeper`, `codebase`, `license`, `caption` — a person writes.
func (server) Migrate(_ context.Context, in *pb.MigrateInput) (*pb.MigrateOutput, error) {
	var req spec.MigrateInput
	if err := climodel.DecodeReceivedJSON("#MigrateInput", in.GetMigrate(), &req); err != nil {
		return nil, callerror.Errorf("invalid", "#MigrateInput: %s", err)
	}
	body, change := migrateBody(req.Body)
	named := make([]spec.Text, 0, len(change))
	for _, line := range change {
		named = append(named, spec.Text(line))
	}
	out, err := json.Marshal(spec.MigrateOutput{Body: body, Change: named})
	if err != nil {
		return nil, err
	}
	return &pb.MigrateOutput{Migrate: out}, nil
}

// migrateBody rewrites the old fields of one marketplace node and answers its new body and the rewrites made.
func migrateBody(body spec.Opaque) (spec.Opaque, []string) {
	out := spec.Opaque(maps.Clone(body))
	var change []string
	if v, ok := out["name"]; ok {
		delete(out, "name")
		if _, taken := out["imprint"]; taken {
			change = append(change, "name merged into imprint")
		} else {
			out["imprint"] = v
			change = append(change, "name -> imprint")
		}
	}
	if _, ok := out["version"]; ok {
		delete(out, "version")
		change = append(change, "version removed")
	}
	if families, ok := out["families"].(map[string]any); ok {
		delete(out, "families")
		family, taken := out["family"].(map[string]any)
		if !taken {
			family = map[string]any{}
			change = append(change, "families -> family")
		} else {
			change = append(change, "families merged into family")
		}
		for name, f := range families {
			if _, clash := family[name]; clash {
				continue
			}
			// The form with `families` took a family without a category for images; the default is development now.
			if old, ok := f.(map[string]any); ok && old["category"] == nil {
				old = maps.Clone(old)
				old["category"], f = "images", old
			}
			family[name] = f
		}
		out["family"] = family
	}
	if old, ok := out["settings"].(map[string]any); ok {
		settings := maps.Clone(old)
		for _, field := range []string{"source_path", "hooks"} {
			if _, ok := settings[field]; ok {
				delete(settings, field)
				change = append(change, "settings."+field+" removed")
			}
		}
		for _, field := range []string{"enabled_plugins", "enabled_plugin"} {
			if plugins, ok := settings[field].([]any); ok {
				delete(settings, field)
				settings["enabled_family"] = enabledFamilies(plugins)
				change = append(change, "settings."+field+" -> enabled_family")
			}
		}
		if out["settings"] = settings; len(settings) == 0 {
			delete(out, "settings")
		}
	}
	if family, ok := out["family"].(map[string]any); ok {
		for _, name := range slices.Sorted(maps.Keys(family)) {
			f, ok := family[name].(map[string]any)
			if !ok {
				continue
			}
			migrated := maps.Clone(f)
			if _, ok := migrated["version"]; ok {
				delete(migrated, "version")
				change = append(change, fmt.Sprintf("family.%s: version removed", name))
			}
			for _, pair := range [][2]string{{"keywords", "keyword"}, {"profiles", "profile"}} {
				if v, ok := migrated[pair[0]]; ok {
					delete(migrated, pair[0])
					if _, taken := migrated[pair[1]]; taken {
						change = append(change, fmt.Sprintf("family.%s: %s merged into %s", name, pair[0], pair[1]))
					} else {
						migrated[pair[1]] = v
						change = append(change, fmt.Sprintf("family.%s: %s -> %s", name, pair[0], pair[1]))
					}
				}
			}
			if _, ok := migrated["bundle"]; !ok {
				migrated["bundle"] = "charly-" + name
				change = append(change, fmt.Sprintf("family.%s: bundle = charly-%s", name, name))
			}
			servers, taken := migrated["mcp_server"].(map[string]any)
			if !taken {
				servers = map[string]any{}
			}
			if old, ok := migrated["mcp_servers"]; ok {
				delete(migrated, "mcp_servers")
				mergeServers(servers, oldServers(old))
				change = append(change, fmt.Sprintf("family.%s: mcp_servers -> mcp_server", name))
			}
			if old, ok := migrated["server"].(map[string]any); ok {
				delete(migrated, "server")
				mergeServers(servers, serverRows(old))
				change = append(change, fmt.Sprintf("family.%s: server -> mcp_server", name))
			}
			if len(servers) > 0 {
				migrated["mcp_server"] = servers
			}
			family[name] = migrated
		}
	}
	return out, change
}

// enabledFamilies reads the families of the plugins a harness enabled, each once written `charly-<family>@<marketplace>`.
func enabledFamilies(plugins []any) []any {
	families := []any{}
	for _, raw := range plugins {
		plugin, _ := raw.(string)
		plugin, _, _ = strings.Cut(plugin, "@")
		families = append(families, strings.TrimPrefix(plugin, "charly-"))
	}
	return families
}

// oldServers turns the retired `mcp_servers` field into `mcp_server` rows: a list of named servers or a map of them,
// each one a url or a command with its arguments.
func oldServers(old any) map[string]any {
	rows := map[string]any{}
	switch v := old.(type) {
	case map[string]any:
		for name, raw := range v {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if row, ok := serverRow(entry["url"], entry["command"], entry["args"]); ok {
				rows[name] = row
			}
		}
	case []any:
		for _, item := range v {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name, _ := entry["name"].(string)
			if name == "" {
				continue
			}
			if row, ok := serverRow(entry["url"], entry["command"], entry["args"]); ok {
				rows[name] = row
			}
		}
	}
	return rows
}

// serverRows turns the retired `server` field of a family into `mcp_server` rows: each one a url or an argv, written
// plain or nested under its word, as the two retired forms had them.
func serverRows(old map[string]any) map[string]any {
	rows := map[string]any{}
	for name, raw := range old {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		var url, command, args any
		if u, ok := entry["url"]; ok {
			if inner, ok := u.(map[string]any); ok {
				url = inner["url"]
			} else {
				url = u
			}
		}
		if a, ok := entry["argv"]; ok {
			argv := a
			if inner, ok := a.(map[string]any); ok {
				argv = inner["argv"]
			}
			if list, ok := argv.([]any); ok && len(list) > 0 {
				command = list[0]
				if len(list) > 1 {
					args = list[1:]
				}
			}
		}
		if row, ok := serverRow(url, command, args); ok {
			rows[name] = row
		}
	}
	return rows
}

// serverRow is one `mcp_server` row (#McpServer, D-LAW-1): a url, or a command with its arg. An entry that names
// neither is no server and is left out.
func serverRow(url, command, args any) (map[string]any, bool) {
	row := map[string]any{}
	if s, ok := url.(string); ok && s != "" {
		row["url"] = s
		return row, true
	}
	if s, ok := command.(string); ok && s != "" {
		row["command"] = s
		if list, ok := args.([]any); ok && len(list) > 0 {
			row["arg"] = list
		}
		return row, true
	}
	return nil, false
}

// mergeServers adds the rows of one retired field to the family's `mcp_server`; a name already there keeps its row.
func mergeServers(into, from map[string]any) {
	for name, row := range from {
		if _, taken := into[name]; !taken {
			into[name] = row
		}
	}
}
