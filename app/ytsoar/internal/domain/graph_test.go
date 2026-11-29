package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAcyclicalGraphs(t *testing.T) {

	tests := []struct {
		graph    map[string][]string
		expected bool
	}{
		{
			graph: map[string][]string{
				"A": {"B", "C"},
				"B": {"D"},
				"C": {"E"},
				"D": {},
				"E": {"F"},
				"F": {},
			},
			expected: false,
		},
		{
			graph: map[string][]string{
				"A": {"B", "C"},
				"B": {"D", "A"},
				"C": {"E", "D"},
				"D": {},
				"E": {"F"},
				"F": {},
			},
			expected: true,
		},
		{
			graph: map[string][]string{
				"A": {"B", "C"},
				"B": {"D"},
				"C": {"E", "D"},
				"D": {},
				"E": {"F"},
				"F": {},
			},
			expected: false,
		},
	}

	for _, test := range tests {
		assert.Equal(t, IsAcyclicGraph(test.graph), test.expected)
	}
}

func TestValidateGraph(t *testing.T) {
	catalog := NewCatalog([]ConnectorInfo{
		{"id": "mail", "operations": []any{
			map[string]any{"operation": "send", "annotation": "send_mail", "enabled": true, "parameters": []any{
				map[string]any{"name": "to", "required": true},
				map[string]any{"name": "cc", "required": false},
			}},
			map[string]any{"operation": "old", "enabled": false},
		}},
		{"id": ConditionConnectorID, "operations": []any{
			map[string]any{"operation": "switch", "parameters": []any{map[string]any{"name": "cases", "required": true}}},
		}},
	})
	handle := func(h string) EdgeHandle { return EdgeHandle{SourceHandle: &h} }
	cases := map[string]any{"cases": []any{map[string]any{"id": "high"}}}

	// valid returns a fresh good graph: start -> a -> cond -> b (high) and c (else).
	valid := func() ([]GraphNode, map[string][]string, map[string]map[string]EdgeHandle) {
		nodes := []GraphNode{
			{Name: "start", Operation: "start"},
			{Name: "a", ConnectorID: "mail", Operation: "send_mail", Parameters: map[string]any{"to": "x@y.z"}},
			{Name: "cond", ConnectorID: ConditionConnectorID, Operation: "switch", Parameters: cases},
			{Name: "b", ConnectorID: "mail", Operation: "send_mail", Parameters: map[string]any{"to": "x@y.z"}},
			{Name: "c", ConnectorID: "mail", Operation: "send_mail", Parameters: map[string]any{"to": "x@y.z"}},
		}
		edges := map[string][]string{"start": {"a"}, "a": {"cond"}, "cond": {"b", "c"}}
		handles := map[string]map[string]EdgeHandle{"cond": {"b": handle("high"), "c": handle("else")}}
		return nodes, edges, handles
	}

	t.Run("accepts a valid graph", func(t *testing.T) {
		nodes, edges, handles := valid()
		assert.Empty(t, ValidateGraph(nodes, edges, handles, catalog))
	})

	t.Run("does not panic on an empty graph", func(t *testing.T) {
		errs := ValidateGraph(nil, nil, nil, catalog)
		assert.Len(t, errs, 1)
		assert.Contains(t, errs[0], "start")
	})

	tests := []struct {
		name   string
		change func(nodes []GraphNode, edges map[string][]string, handles map[string]map[string]EdgeHandle) []GraphNode
		want   string
		count  int // the number of errors, 1 when zero
	}{
		{"rejects a missing start node", func(n []GraphNode, e map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			delete(e, "start")
			return n[1:]
		}, "start", 0},
		{"rejects two start nodes", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			return append(n, GraphNode{Name: "start"})
		}, "start", 2},
		{"rejects an edge into the start node", func(n []GraphNode, e map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			e["b"] = []string{"start"}
			return n
		}, "start node", 2},
		{"rejects an operation name that differs from the annotation", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Operation = "send"
			return n
		}, "unknown operation", 0},
		{"rejects duplicate node names", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			return append(n, n[1])
		}, "duplicate", 0},
		{"rejects an edge to an unknown node", func(n []GraphNode, e map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			e["a"] = append(e["a"], "ghost")
			return n
		}, "unknown node", 0},
		{"rejects an edge from an unknown node", func(n []GraphNode, e map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			e["ghost"] = []string{"a"}
			return n
		}, "unknown node", 0},
		{"rejects a cycle", func(n []GraphNode, e map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			e["b"] = []string{"a"}
			return n
		}, "cycle", 0},
		{"rejects an unknown connector", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].ConnectorID = "nope"
			return n
		}, "unknown connector", 0},
		{"rejects an unknown operation", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Operation = "nope"
			return n
		}, "unknown operation", 0},
		{"rejects a disabled operation", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Operation = "old"
			return n
		}, "unknown operation", 0},
		{"rejects a missing required parameter", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Parameters = map[string]any{"cc": "x"}
			return n
		}, "required parameter", 0},
		{"rejects an empty string as a required parameter", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Parameters = map[string]any{"to": ""}
			return n
		}, "required parameter", 0},
		{"rejects null as a required parameter", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[1].Parameters = map[string]any{"to": nil}
			return n
		}, "required parameter", 0},
		{"rejects an empty list as a required parameter", func(n []GraphNode, _ map[string][]string, _ map[string]map[string]EdgeHandle) []GraphNode {
			n[2].Parameters = map[string]any{"cases": []any{}}
			return n
		}, "required parameter", 2},
		{"rejects the unrouted condition handle", func(n []GraphNode, _ map[string][]string, h map[string]map[string]EdgeHandle) []GraphNode {
			h["cond"]["b"] = handle(ConditionOutputHandle)
			return n
		}, "handle", 0},
		{"rejects an empty condition handle", func(n []GraphNode, _ map[string][]string, h map[string]map[string]EdgeHandle) []GraphNode {
			h["cond"]["b"] = handle("")
			return n
		}, "handle", 0},
		{"rejects a condition edge with no handle", func(n []GraphNode, _ map[string][]string, h map[string]map[string]EdgeHandle) []GraphNode {
			delete(h["cond"], "b")
			return n
		}, "handle", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes, edges, handles := valid()
			nodes = tt.change(nodes, edges, handles)
			errs := ValidateGraph(nodes, edges, handles, catalog)
			if assert.Len(t, errs, max(tt.count, 1)) {
				assert.Contains(t, errs[0], tt.want)
			}
		})
	}

	t.Run("reports all errors at once", func(t *testing.T) {
		nodes, edges, handles := valid()
		nodes[1].ConnectorID = "nope"
		nodes[3].Operation = "nope"
		assert.Len(t, ValidateGraph(nodes, edges, handles, catalog), 2)
	})
}
