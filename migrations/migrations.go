// Package migrations registers GopherCRM 2.0's portable 3-DB schema migrations,
// including GoCake's built-in refresh-token (authentication.CreateAuthTokens)
// and background job (jobs.RegisterMigrations) tables.
package migrations

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/migrations"
)

// Source returns the ordered migration source for `cake migrations migrate`.
func Source() *migrations.Source {
	return jobs.RegisterMigrations(migrations.NewSource()).
		Add(authentication.TokenMigrationVersion, &authentication.CreateAuthTokens{}).
		Add(20261215000000, &CreateUsers{}).
		Add(20261215000001, &CreateLeads{}).
		Add(20261215000002, &CreateCustomers{}).
		Add(20261215000003, &CreateCompanies{}).
		Add(20261215000004, &CreateDeals{}).
		Add(20261215000005, &CreateProductsAndQuotes{}).
		Add(20261215000006, &CreateTicketsAndTasks{}).
		Add(20261215000007, &CreateAdminAndIntegrations{}).
		Add(20261215000008, &CreateFormsAndAutomations{}).
		Add(20261215000009, &CreateAEO{}).
		Add(20261218000000, &AEORealRuns{}).
		Add(20261218000100, &AddWebhookDeliveryAttempts{}).
		Add(20261218000200, &AutomationRunsWithoutRecord{}).
		Add(20261218000300, &WebhookEventsAsJSON{})
}
