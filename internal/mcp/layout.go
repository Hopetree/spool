package mcp

import "errors"

// prepareFlowLayout validates the layout mode and optionally replaces manual
// coordinates with a deterministic DAG layout.
func prepareFlowLayout(in *flowArg) error {
	switch in.Layout {
	case "", "manual":
		return nil
	case "auto":
		autoLayoutFlow(in)
		return nil
	default:
		return errors.New("layout 只能是 manual 或 auto")
	}
}

// autoLayoutFlow places nodes by DAG level: x grows left-to-right with each
// layer, y separates nodes inside the same layer. Edges that reference unknown
// nodes are ignored here; the flow service reports them during validation.
func autoLayoutFlow(in *flowArg) {
	if len(in.Nodes) == 0 {
		return
	}
	index := make(map[string]int, len(in.Nodes))
	for i := range in.Nodes {
		index[in.Nodes[i].ID] = i
	}
	levels := make([]int, len(in.Nodes))
	indegree := make([]int, len(in.Nodes))
	adjacency := make([][]int, len(in.Nodes))
	for _, edge := range in.Edges {
		from, okFrom := index[edge.From]
		to, okTo := index[edge.To]
		if !okFrom || !okTo {
			continue
		}
		adjacency[from] = append(adjacency[from], to)
		indegree[to]++
	}

	queue := make([]int, 0, len(in.Nodes))
	for i := range in.Nodes {
		if indegree[i] == 0 {
			queue = append(queue, i)
		}
	}
	processed := 0
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		processed++
		for _, next := range adjacency[current] {
			if levels[next] < levels[current]+1 {
				levels[next] = levels[current] + 1
			}
			indegree[next]--
			if indegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if processed != len(in.Nodes) {
		// A cycle is invalid; keep a single row so the service can return its
		// normal cycle validation error instead of hiding it behind layout.
		for i := range levels {
			levels[i] = 0
		}
	}

	row := make(map[int]int, len(in.Nodes))
	for i := range in.Nodes {
		level := levels[i]
		in.Nodes[i].X = float64(level) * 260
		in.Nodes[i].Y = 40 + float64(row[level])*130
		row[level]++
	}
}
