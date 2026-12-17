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

	leads, err := lq.All(ctx)
	if err != nil {
		return nil, err
	}
	customersCount, err := cq.Count(ctx)
	if err != nil {
		return nil, err
	}
	companiesCount, err := t.Companies.Find().Count(ctx)
	if err != nil {
		return nil, err
	}
	deals, err := dq.All(ctx)
	if err != nil {
		return nil, err
	}
	tickets, err := tkq.All(ctx)
	if err != nil {
		return nil, err
	}
	tasks, err := tsq.All(ctx)
	if err != nil {
		return nil, err
	}

	leadsByStatus := map[string]int{}
	converted := 0
	for _, l := range leads {
		leadsByStatus[l.Status]++
		if l.Status == LeadStatusConverted {
			converted++
		}
	}
	var convRate float64
	if len(leads) > 0 {
		convRate = float64(converted) / float64(len(leads))
	}

	ticketsByPriority := map[string]int{}
	openTickets := 0
	for _, tk := range tickets {
		ticketsByPriority[tk.Priority]++
		if tk.Status != TicketStatusResolved && tk.Status != TicketStatusClosed {
			openTickets++
		}
	}

	tasksByStatus := map[string]int{}
	pendingTasks := 0
	for _, ts := range tasks {
		tasksByStatus[ts.Status]++
		if ts.Status == TaskStatusPending || ts.Status == TaskStatusInProgress {
			pendingTasks++
		}
	}

	pipeline := BuildPipelineSummary(deals)
	wonByCurrency := map[string]int64{}
	for _, b := range pipeline {
		if b.Stage == DealStageWon {
			wonByCurrency = b.Totals
		}
	}

	return &DashboardSummary{
		Totals: DashboardTotals{
			Leads:        len(leads),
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
