package main

import (
	"cmp"
	"fmt"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// taskState orders the queue's state column: work not started, then running,
// then finished.
type taskState uint8

const (
	taskWaiting taskState = iota
	taskRunning
	taskDone
)

func (s taskState) String() string {
	switch s {
	case taskRunning:
		return "running"
	case taskDone:
		return "done"
	default:
		return "waiting"
	}
}

const (
	dashboardTickInterval = 120 * time.Millisecond
	activityHistoryLength = 64
	maximumUnitsPerTick   = 4
)

type task struct {
	name  string
	done  int
	total int
}

func (t task) state() taskState {
	switch {
	case t.done >= t.total:
		return taskDone
	case t.done > 0:
		return taskRunning
	default:
		return taskWaiting
	}
}

func formatRate(tasksPerTick int) string { return fmt.Sprintf("%d tasks/tick", tasksPerTick) }

type queue struct{ table *kit.DataTable[task] }

func newQueue(theme kit.Theme) *queue {
	return &queue{table: kit.NewDataTable(kit.DataTableConfig[task]{
		Behavior: base.ListConfig[task]{Items: tasks(), Key: func(t task) string { return t.name }},
		Scope:    theme.Scope(),
		Columns: []kit.DataColumn[task]{
			{
				Title: "task", Size: layout.Flex(2).AtLeast(8),
				Text:    func(t task) string { return t.name },
				Compare: func(a, b task) int { return cmp.Compare(a.name, b.name) },
			},
			{
				Title: "state", Size: layout.Fixed(9), Cell: stateCell,
				Compare: func(a, b task) int { return cmp.Compare(a.state(), b.state()) },
			},
			{
				Title: "progress", Size: layout.Flex(3).AtLeast(12), Cell: progressCell,
				Compare: func(a, b task) int { return cmp.Compare(a.done*b.total, b.done*a.total) },
			},
		},
	})}
}

func (q *queue) Element() scene.Element { return q.table.Element() }

func (q *queue) rows() *base.List[task] { return q.table.Controller() }

func stateCell(of task, theme kit.Theme) kit.Cell {
	style := theme.Muted
	if of.state() == taskDone {
		style = theme.Success
	}
	return kit.LabelCell(kit.Label{Text: of.state().String(), Style: style, Ellipsis: theme.Glyphs.Ellipsis})
}

func progressCell(of task, theme kit.Theme) kit.Cell {
	return kit.Cell{Paint: func(view grid.View, _ grid.Style) {
		kit.Progress{Theme: theme, Done: of.done, Total: of.total, Percent: true}.Draw(view)
	}}
}

func (q *queue) advance(by int) bool {
	if by <= 0 {
		return false
	}
	items := q.rows().Items()
	changed := false
	for i := range items {
		item := &items[i]
		if item.done >= item.total {
			continue
		}
		item.done = min(item.done+by, item.total)
		changed = true
	}
	if changed {
		q.rows().SetItems(items)
	}
	return changed
}

func (q *queue) completionTotals() (completedUnits, totalUnits int) {
	for _, item := range q.rows().Items() {
		completedUnits += item.done
		totalUnits += item.total
	}
	return completedUnits, totalUnits
}

func tasks() []task {
	return []task{
		{name: "build", done: 3, total: 12},
		{name: "test", done: 1, total: 20},
		{name: "vet", done: 0, total: 6},
		{name: "lint", done: 0, total: 9},
	}
}
