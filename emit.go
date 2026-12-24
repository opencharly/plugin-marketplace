package marketplace

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/opencharly/plugin-marketplace/params"
	"github.com/opencharly/spec/spec"
)

// The generated files that are no Markdown of a family: those of the corpus, and those of each family.
var (
	corpusFiles = []string{
		".claude-plugin/marketplace.json", ".agents/plugins/marketplace.json", ".well-known/skills/index.json",
		"package.json", "profiles.json", "DISPATCHER.md",
	}
	familyFiles = []string{".claude-plugin/plugin.json", ".codex-plugin/plugin.json", ".mcp.json"}
)

// object is a JSON object of a harness's own format. Its keys are written in alphabetical order.
type object map[string]any

// set writes a field only when it has a value.
func (o object) set(key string, value string) object {
	if value != "" {
		o[key] = value
	}
	return o
}

func (o object) list(key string, value []spec.Text) object {
	if len(value) > 0 {
		o[key] = value
	}
	return o
}

// emit writes every file of the corpus.
func emit(m params.Marketplace, families []family) (map[string]string, error) {
	files := map[string]string{}
	var err error
	add := func(at string, value any) {
		raw, failed := json.MarshalIndent(value, "", "  ")
		err = cmp.Or(err, failed)
		files[at] = string(raw) + "\n"
	}
	var claude, codex, index []object
	profiles := map[string][]spec.Name{}
	for _, word := range []string{"developer", "user", "container"} {
		profiles[word] = []spec.Name{}
	}
	for _, f := range families {
		servers, failed := f.servers()
		if failed != nil {
			return nil, failed
		}
		ofClaude, ofCodex := claudePlugin(m, f), codexPlugin(m, f)
		if len(servers) > 0 {
			add(path.Join(f.key, ".mcp.json"), object{"mcpServers": servers})
			ofClaude["mcpServers"], ofCodex["mcpServers"] = "./.mcp.json", "./.mcp.json"
		}
		add(path.Join(f.key, ".claude-plugin/plugin.json"), ofClaude)
		add(path.Join(f.key, ".codex-plugin/plugin.json"), ofCodex)

		entry := claudePlugin(m, f)
		entry["source"], entry["category"] = "./"+f.key, f.Category
		claude = append(claude, entry)
		installation := "INSTALLED_BY_DEFAULT"
		if enabled := m.Settings.Enabled_family; len(enabled) > 0 && !slices.Contains(enabled, spec.Name(f.key)) {
			installation = "AVAILABLE"
		}
		codex = append(codex, object{
			"name": f.Bundle, "category": f.Category,
			"source": object{"source": "local", "path": "./" + f.key},
			"policy": object{"installation": installation, "authentication": "ON_INSTALL"},
		})
		for _, word := range f.Profile {
			profiles[word] = append(profiles[word], f.Bundle)
		}
		for _, p := range f.pages {
			at := p.file(f.key)
			if files[at], failed = p.markdown(); failed != nil {
				return nil, fmt.Errorf("%s: %w", p.node, failed)
			}
			if p.agent {
				continue
			}
			list := []string{"SKILL.md"}
			for _, name := range slices.Sorted(maps.Keys(p.reference)) {
				files[path.Join(path.Dir(at), "references", name)] = marked(p.reference[name])
				list = append(list, "references/"+name)
			}
			index = append(index, object{"name": p.moniker, "files": list})
		}
	}
	add(".claude-plugin/marketplace.json", object{
		"name": m.Imprint, "description": m.Description, "owner": object{"name": m.Keeper}, "plugins": claude,
	})
	add(".agents/plugins/marketplace.json", object{
		"name": m.Imprint, "interface": object{"displayName": m.Caption}, "plugins": codex,
	})
	add("package.json", object{
		"name": m.Imprint, "description": m.Description, "license": m.License, "keywords": []string{"pi-package"},
		"pi": object{"skills": []string{"./*/skills"}},
	})
	add("profiles.json", profiles)
	slices.SortFunc(index, func(a, b object) int { return cmp.Compare(a["name"].(string), b["name"].(string)) })
	add(".well-known/skills/index.json", object{"skills": index})
	files["DISPATCHER.md"] = dispatcher(families)
	return files, err
}

// claudePlugin is a family as Claude Code's manifests describe it. It has no version: Claude Code then
// takes the commit of the marketplace for one, so a user gets each change.
func claudePlugin(m params.Marketplace, f family) object {
	return object{
		"name": f.Bundle, "author": object{"name": m.Keeper}, "repository": address(m.Codebase), "license": m.License,
	}.set("description", string(f.Description)).set("homepage", string(m.Homepage)).list("keywords", f.Keyword)
}

func codexPlugin(m params.Marketplace, f family) object {
	name := cmp.Or(f.Caption, spec.Text(f.Bundle))
	about := cmp.Or(f.Description, name)
	return object{
		"name": f.Bundle, "description": about, "author": object{"name": m.Keeper}, "repository": address(m.Codebase),
		"skills": "./skills/",
		"interface": object{
			"displayName": name, "shortDescription": about, "longDescription": about, "developerName": m.Keeper,
			"category": f.Category, "capabilities": []string{"Instructions"},
			"defaultPrompt": []string{fmt.Sprintf("Use %s for this task.", name)},
		},
	}
}

// address is the page of a repository, whose name has no host on GitHub (D-REF-3).
func address(repo spec.Repo) string {
	if strings.Count(string(repo), "/") == 1 {
		return "https://github.com/" + string(repo)
	}
	return "https://" + string(repo)
}

// servers are the MCP servers of the family as `.mcp.json` has them.
func (f family) servers() (object, error) {
	out := object{}
	for name, row := range f.Mcp_server {
		server := object{}.set("command", string(row.Command)).list("args", row.Arg).set("url", string(row.Url))
		if row.Url != "" {
			server["type"] = "http"
		}
		if len(row.Env) > 0 {
			server["env"] = row.Env
		}
		out[name] = server
	}
	for name, server := range f.Server {
		if _, ok := out[name]; ok {
			return nil, fmt.Errorf("the family %s has two MCP servers %s, in mcp_server and in server", f.key, name)
		}
		if url, ok := server["url"]; ok {
			out[name] = object{"type": "http", "url": url}
			continue
		}
		argv, _ := server["argv"].([]any)
		if len(argv) == 0 {
			return nil, fmt.Errorf("the family %s has an MCP server %s without a command", f.key, name)
		}
		out[name] = object{"command": argv[0], "args": argv[1:]}
	}
	return out, nil
}

// markdown is the page's file as its author wrote it, with the banner below its frontmatter. An agent
// definition's frontmatter gets the model and the tools its node gives.
func (p page) markdown() (string, error) {
	rest, ok := strings.CutPrefix(p.text, "---\n")
	front, body, closed := strings.Cut(rest, "\n---\n")
	if !ok || !closed {
		return "", fmt.Errorf("%s has no frontmatter", p.Location)
	}
	if p.agent {
		for line := range strings.Lines(front) {
			for _, key := range []string{"model:", "tools:"} {
				if strings.HasPrefix(line, key) {
					return "", fmt.Errorf("the frontmatter of %s has %q, which its node gives", p.Location, key)
				}
			}
		}
		front += "\nmodel: " + string(cmp.Or(p.Agent.Model, "inherit"))
		if len(p.Agent.Tool) > 0 {
			var tools []string
			for _, tool := range p.Agent.Tool {
				tools = append(tools, string(tool))
			}
			front += "\ntools: " + strings.Join(tools, ", ")
		}
	}
	return "---\n" + front + "\n---\n\n" + marked(body), nil
}

// marked is a text below the banner, with one line end after it.
func marked(text string) string { return banner + "\n\n" + strings.Trim(text, "\n") + "\n" }

// dispatcher is the table that says which skill to load for what, from the `trigger:` of each. A rulebook
// takes it between the two markers.
func dispatcher(families []family) string {
	var b strings.Builder
	b.WriteString("<!-- BEGIN GENERATED SKILL DISPATCHER -->\n| Trigger (what the user said or you're about to do) | Skill to load |\n|---|---|\n")
	cell := strings.NewReplacer("\n", " ", "\r", " ", "|", " ")
	for _, f := range families {
		for _, p := range f.skills() {
			var triggers []string
			for _, trigger := range p.Trigger {
				triggers = append(triggers, cell.Replace(string(trigger)))
			}
			if len(triggers) > 0 {
				fmt.Fprintf(&b, "| %s | `/%s:%s` |\n", strings.Join(triggers, " / "), f.Bundle, p.moniker)
			}
		}
	}
	b.WriteString("<!-- END GENERATED SKILL DISPATCHER -->\n")
	return b.String()
}
