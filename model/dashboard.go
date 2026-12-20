package model

import (
	"context"
)

// DashboardSummary holds real-time CRM KPIs scoped to the viewer's permissions.
type DashboardSummary struct {
	Totals             DashboardTotals       `json:"totals"`
	LeadConversionRate float64               `json:"lead_conversion_rate"`
	LeadsByStatus      map[string]int        `json:"leads_by_status"`
	TicketsByPriority  map[string]int        `json:"tickets_by_priority"`
	TasksByStatus      map[string]int        `json:"tasks_by_status"`
	Pipeline           []PipelineStageBucket `json:"pipeline"`
	WonByCurrency      map[string]int64      `json:"won_by_currency"`
}

// DashboardTotals holds top-level entity counts.
type DashboardTotals struct {
	Leads        int `json:"leads"`
	Customers    int `json:"customers"`
	Companies    int `json:"companies"`
	OpenTickets  int `json:"open_tickets"`
	PendingTasks int `json:"pending_tasks"`
}

// BuildDashboardSummary computes CRM KPIs, applying ownerScopeID for non-admin staff.
func (t *Tables) BuildDashboardSummary(ctx context.Context, ownerScopeID *int) (*DashboardSummary, error) {
	lq := t.Leads.Find()
	cq := t.Customers.Find()
	dq := t.Deals.Find()
	tkq := t.Tickets.Find()
	tsq := t.Tasks.Find()
	if ownerScopeID != nil {
		lq = lq.Where(map[string]any{"Leads.owner_id": *ownerScopeID})
		cq = cq.Where(map[string]any{"Customers.assigned_to_id": *ownerScopeID})
		dq = dq.Where(map[string]any{"Deals.owner_id": *ownerScopeID})
		tkq = tkq.Where(map[string]any{"Tickets.assigned_to_id": *ownerScopeID})
		tsq = tsq.Where(map[string]any{"Tasks.assigned_to_id": *ownerScopeID})
	}

	customersCount, err := cq.Count(ctx)
	if err != nil {
		return nil, err
	}
	companiesCount, err := t.Companies.Find().Count(ctx)
	if err != nil {
		return nil, err
	}

	// The rows are only counted, so they are read in bounded batches
	// rather than loaded whole.
	leadsByStatus := map[string]int{}
	totalLeads, converted := 0, 0
	err = eachInBatches(ctx, lq, "Leads.id", func(l *Lead) int { return l.ID }, func(l *Lead) {
		totalLeads++
		leadsByStatus[l.Status]++
		if l.Status == LeadStatusConverted {
			converted++
		}
	})
	if err != nil {
		return nil, err
	}
	var convRate float64
	if totalLeads > 0 {
		convRate = float64(converted) / float64(totalLeads)
	}

	ticketsByPriority := map[string]int{}
	openTickets := 0
	err = eachInBatches(ctx, tkq, "Tickets.id", func(tk *Ticket) int { return tk.ID }, func(tk *Ticket) {
		ticketsByPriority[tk.Priority]++
		if tk.Status != TicketStatusResolved && tk.Status != TicketStatusClosed {
			openTickets++
		}
	})
	if err != nil {
		return nil, err
	}

	tasksByStatus := map[string]int{}
	pendingTasks := 0
	err = eachInBatches(ctx, tsq, "Tasks.id", func(ts *Task) int { return ts.ID }, func(ts *Task) {
		tasksByStatus[ts.Status]++
		if ts.Status == TaskStatusPending || ts.Status == TaskStatusInProgress {
			pendingTasks++
		}
	})
	if err != nil {
		return nil, err
	}

	pipeline, err := PipelineSummary(ctx, dq)
	if err != nil {
		return nil, err
	}
	wonByCurrency := map[string]int64{}
	for _, b := range pipeline {
		if b.Stage == DealStageWon {
			wonByCurrency = b.Totals
		}
	}

	return &DashboardSummary{
		Totals: DashboardTotals{
			Leads:        totalLeads,
			Customers:    int(customersCount),
			Companies:    int(companiesCount),
			OpenTickets:  openTickets,
			PendingTasks: pendingTasks,
		},
		LeadConversionRate: convRate,
		LeadsByStatus:      leadsByStatus,
		TicketsByPriority:  ticketsByPriority,
		TasksByStatus:      tasksByStatus,
		Pipeline:           pipeline,
		WonByCurrency:      wonByCurrency,
	}, nil
}
