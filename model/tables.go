// Package model defines GopherCRM 2.0's ORM entities, validation rules,
// authentication/RBAC services, and GDPR-aware soft-delete table gateways.
package model

import "github.com/gocake-dev/gocake/orm"

// Tables groups the application's ORM table gateways.
type Tables struct {
	Users         *UsersTable
	Leads         *LeadsTable
	Customers     *CustomersTable
	Companies     *CompaniesTable
	Deals         *DealsTable
	Products      *ProductsTable
	Quotes        *QuotesTable
	Tickets       *TicketsTable
	Tasks         *TasksTable
	Labels        *LabelsTable
	CustomRoles   *orm.Table[CustomRole]
	AuditLogs     *orm.Table[AuditLog]
	Webhooks      *WebhooksTable
	Settings      *orm.Table[Setting]
	Notifications *orm.Table[Notification]
	WebForms      *WebFormsTable
	Automations   *AutomationsTable
	AEO           *AEOTables
}

// NewTables constructs and wires all ORM tables.
func NewTables() *Tables {
	return &Tables{
		Users:         NewUsersTable(),
		Leads:         NewLeadsTable(),
		Customers:     NewCustomersTable(),
		Companies:     NewCompaniesTable(),
		Deals:         NewDealsTable(),
		Products:      NewProductsTable(),
		Quotes:        NewQuotesTable(),
		Tickets:       NewTicketsTable(),
		Tasks:         NewTasksTable(),
		Labels:        NewLabelsTable(),
		CustomRoles:   NewCustomRolesTable(),
		AuditLogs:     NewAuditLogsTable(),
		Webhooks:      NewWebhooksTable(),
		Settings:      NewSettingsTable(),
		Notifications: NewNotificationsTable(),
		WebForms:      NewWebFormsTable(),
		Automations:   NewAutomationsTable(),
		AEO:           NewAEOTables(),
	}
}
