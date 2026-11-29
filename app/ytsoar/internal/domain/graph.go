package domain

import (
	"fmt"
	"maps"
	"slices"

	"github.com/yuudev14/ytsoar/pkg/collections"
)

const (
	startNodeName   = "start"
	conditionElseID = "else"
)

type PlaybookData struct {
	Graph        map[string][]string `json:"graph"`
	CurrentNode  string              `json:"current_node"`
	CurrentQueue []string            `json:"current_queue"`
	Visited      []string            `json:"visited"`
}

func IsAcyclicGraph(graph map[string][]string) bool {
	visit := make(collections.Set[string])

	var dfs func(node string) bool
	dfs = func(node string) bool {
		if visit.Has(node) {
			return true
		}
		if len(graph[node]) == 0 {
			return false
		}

		visit.Add(node)

		for _, neighbor := range graph[node] {
			if dfs(neighbor) {
				return true
			}
		}
		visit.Remove(node)
		graph[node] = []string{}

		return false
	}

	for node := range graph {
		if dfs(node) {
			return true
		}
	}

	return false

}

// GraphNode is a playbook step as the editor and the save route send it.
type GraphNode struct {
	Name        string         `json:"name"`
	ConnectorID string         `json:"connector_id"`
	Operation   string         `json:"operation"`
	Parameters  map[string]any `json:"parameters"`
}

// Catalog maps a connector id to its enabled operations and their required parameter names.
type Catalog map[string]map[string][]string

// NewCatalog reads the info.json maps. It keys each operation by OperationKey.
func NewCatalog(infos []ConnectorInfo) Catalog {
	catalog := make(Catalog, len(infos))
	for _, info := range infos {
		id, _ := info["id"].(string)
		operations := map[string][]string{}
		for _, operation := range info.EnabledOperations() {
			required := []string{}
			parameters, _ := operation["parameters"].([]any)
			for _, item := range parameters {
				parameter, _ := item.(map[string]any)
				if isRequired, _ := parameter["required"].(bool); isRequired {
					parameterName, _ := parameter["name"].(string)
					required = append(required, parameterName)
				}
			}
			operations[OperationKey(operation)] = required
		}
		catalog[id] = operations
	}
	return catalog
}

// ValidateGraph returns every problem of the graph, so the caller can fix them in one try.
func ValidateGraph(nodes []GraphNode, edges map[string][]string, handles map[string]map[string]EdgeHandle, catalog Catalog) []string {
	var errs []string
	byName := make(map[string]GraphNode, len(nodes))
	var duplicates []string
	starts := 0
	for _, node := range nodes {
		if _, seen := byName[node.Name]; seen {
			duplicates = append(duplicates, fmt.Sprintf("duplicate node name %q", node.Name))
		}
		byName[node.Name] = node
		if node.Name == startNodeName {
			starts++
		}
	}
	if starts != 1 {
		errs = append(errs, fmt.Sprintf("the playbook must have exactly one %q node, found %d", startNodeName, starts))
	}
	errs = append(errs, duplicates...)

	for _, node := range nodes {
		if node.Name != startNodeName {
			errs = append(errs, validateNode(node, catalog)...)
		}
	}

	for _, source := range slices.Sorted(maps.Keys(edges)) {
		sourceNode, sourceKnown := byName[source]
		if !sourceKnown {
			errs = append(errs, fmt.Sprintf("edge from unknown node %q", source))
		}
		for _, destination := range edges[source] {
			if _, ok := byName[destination]; !ok {
				errs = append(errs, fmt.Sprintf("edge from %q to unknown node %q", source, destination))
				continue
			}
			if destination == startNodeName {
				errs = append(errs, fmt.Sprintf("edge from %q to %q: nothing can come before the start node", source, startNodeName))
			}
			if sourceKnown && sourceNode.ConnectorID == ConditionConnectorID && !isCaseHandle(sourceNode, handles[source][destination]) {
				errs = append(errs, fmt.Sprintf("edge from %q to %q: the handle must be a case id or %q", source, destination, conditionElseID))
			}
		}
	}

	if hasCycle(byName, edges) {
		errs = append(errs, "the graph has a cycle")
	}
	return errs
}

func validateNode(node GraphNode, catalog Catalog) []string {
	operations, ok := catalog[node.ConnectorID]
	if !ok {
		return []string{fmt.Sprintf("node %q: unknown connector %q", node.Name, node.ConnectorID)}
	}
	required, ok := operations[node.Operation]
	if !ok {
		return []string{fmt.Sprintf("node %q: unknown operation %q of connector %q", node.Name, node.Operation, node.ConnectorID)}
	}
	var errs []string
	for _, name := range required {
		if isEmptyParameter(node.Parameters[name]) {
			errs = append(errs, fmt.Sprintf("node %q: required parameter %q is missing", node.Name, name))
		}
	}
	return errs
}

func isEmptyParameter(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

// isCaseHandle checks the handle against the case ids of a condition node. The editor default
// "output" is not a case id, so an unrouted edge fails here.
func isCaseHandle(node GraphNode, handle EdgeHandle) bool {
	if handle.SourceHandle == nil || *handle.SourceHandle == "" {
		return false
	}
	if *handle.SourceHandle == conditionElseID {
		return true
	}
	cases, _ := node.Parameters["cases"].([]any)
	for _, item := range cases {
		item, _ := item.(map[string]any)
		if id, _ := item["id"].(string); id == *handle.SourceHandle {
			return true
		}
	}
	return false
}

// hasCycle does not use IsAcyclicGraph, because that one clears the map it gets.
func hasCycle(nodes map[string]GraphNode, edges map[string][]string) bool {
	indegree := make(map[string]int, len(nodes))
	for source, destinations := range edges {
		if _, ok := nodes[source]; !ok {
			continue
		}
		for _, destination := range destinations {
			if _, ok := nodes[destination]; ok {
				indegree[destination]++
			}
		}
	}

	var queue []string
	for name := range nodes {
		if indegree[name] == 0 {
			queue = append(queue, name)
		}
	}
	visited := 0
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		visited++
		for _, destination := range edges[name] {
			if _, ok := nodes[destination]; !ok {
				continue
			}
			indegree[destination]--
			if indegree[destination] == 0 {
				queue = append(queue, destination)
			}
		}
	}
	return visited < len(nodes)
}
