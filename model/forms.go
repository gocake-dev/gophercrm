package model

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// WebForm defines an embeddable lead or ticket capture form with layered spam controls.
type WebForm struct {
	orm.Entity
	ID               int       `json:"id"`
	Name             string    `json:"name"`
	Slug             string    `json:"slug"`
	TargetType       string    `json:"target_type" orm:"target_type"`
	FieldsJSON       string    `json:"fields_json" orm:"fields_json"`
	AllowedOrigins   string    `json:"allowed_origins" orm:"allowed_origins"`
	DoubleOptIn      bool      `json:"double_opt_in" orm:"double_opt_in"`
	MinSubmitSeconds int       `json:"min_submit_seconds" orm:"min_submit_seconds"`
	IsActive         bool      `json:"is_active" orm:"is_active"`
	OwnerID          *int      `json:"owner_id,omitempty" orm:"owner_id"`
	CreatedAt        time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on WebForm.
func (WebForm) Accessible() map[string]bool {
	return map[string]bool{
		"name": true, "slug": true, "target_type": true, "fields_json": true,
		"allowed_origins": true, "double_opt_in": true, "min_submit_seconds": true, "is_active": true,
	}
}

// FormSubmission stores a visitor submission (including spam & pending double opt-in).
type FormSubmission struct {
	orm.Entity
	ID           int       `json:"id"`
	FormID       int       `json:"form_id" orm:"form_id"`
	PayloadJSON  string    `json:"payload_json" orm:"payload_json"`
	Status       string    `json:"status"`
	ConfirmToken string    `json:"confirm_token,omitempty" orm:"confirm_token"`
	IsSpam       bool      `json:"is_spam" orm:"is_spam"`
	LeadID       *int      `json:"lead_id,omitempty" orm:"lead_id"`
	TicketID     *int      `json:"ticket_id,omitempty" orm:"ticket_id"`
	CreatedAt    time.Time `json:"created_at" orm:"created_at"`
}

// WebFormsTable is the ORM gateway to web_forms and form_submissions.
type WebFormsTable struct {
	*orm.Table[WebForm]
	Submissions *orm.Table[FormSubmission]
}

// NewWebFormsTable constructs WebFormsTable with slug normalization and uniqueness.
func NewWebFormsTable() *WebFormsTable {
	subs := orm.NewTable[FormSubmission](orm.TableConfig{Alias: "FormSubmissions", Table: "form_submissions"})
	t := &WebFormsTable{
		Table: orm.NewTable[WebForm](orm.TableConfig{
			Alias:        "WebForms",
			Table:        "web_forms",
			DisplayField: []string{"name"},
		}),
		Submissions: subs,
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if slug, ok := data["slug"].(string); ok {
			data["slug"] = strings.ToLower(strings.TrimSpace(slug))
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "target_type", "lead")
			orm.ApplyStringDefault(data, "fields_json", "[]")
			if _, ok := data["is_active"]; !ok {
				data["is_active"] = true
			}
			if _, ok := data["min_submit_seconds"]; !ok {
				data["min_submit_seconds"] = 2
			}
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 160).
		RequirePresence("slug", validation.On(validation.OnCreate)).
		NotEmptyString("slug", validation.Message("slug is required")).
		MaxLength("slug", 80).
		InList("target_type", []any{"lead", "ticket"}, validation.Message("target_type must be lead or ticket")))
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[WebForm]) error {
		rules.Add(rules.IsUnique([]string{"slug"}, "A form with this slug already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// FormSubmitInput is the JSON body accepted by POST /api/v1/public/forms/{slug}/submit.
type FormSubmitInput struct {
	Answers        map[string]string `json:"answers"`
	Honeypot       string            `json:"_hp"`
	ElapsedSeconds int               `json:"elapsed_seconds"`
}

// SubmitWebForm processes a public form submission with origin allowlist,
// honeypot, time-trap spam detection, and optional double opt-in confirmation.
func (t *Tables) SubmitWebForm(ctx context.Context, slug, origin string, in FormSubmitInput) (*FormSubmission, error) {
	form, err := t.WebForms.Find().Where(map[string]any{"WebForms.slug": strings.ToLower(strings.TrimSpace(slug)), "WebForms.is_active": true}).FirstOrFail(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(form.AllowedOrigins) != "" && origin != "" {
		allowed := false
		for _, o := range strings.Split(form.AllowedOrigins, ",") {
			if strings.EqualFold(strings.TrimSpace(o), strings.TrimSpace(origin)) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, ErrForbidden
		}
	}

	rawPayload, _ := json.Marshal(in.Answers)
	if len(rawPayload) == 0 {
		rawPayload = []byte("{}")
	}
	isSpam := strings.TrimSpace(in.Honeypot) != "" || (form.MinSubmitSeconds > 0 && in.ElapsedSeconds < form.MinSubmitSeconds)

	sub := &FormSubmission{
		FormID:      form.ID,
		PayloadJSON: string(rawPayload),
		IsSpam:      isSpam,
		Status:      "accepted",
		CreatedAt:   time.Now().UTC().Truncate(time.Second),
	}
	if isSpam {
		sub.Status = "spam"
		if err := t.WebForms.Submissions.SaveOrFail(ctx, sub); err != nil {
			return nil, err
		}
		return sub, nil
	}
	if form.DoubleOptIn {
		sub.Status = "pending_confirm"
		sub.ConfirmToken = randomHex(16)
		if err := t.WebForms.Submissions.SaveOrFail(ctx, sub); err != nil {
			return nil, err
		}
		return sub, nil
	}
	if err := t.materializeFormSubmission(ctx, form, sub, in.Answers); err != nil {
		return nil, err
	}
	return sub, nil
}

// ConfirmWebFormSubmission confirms a double opt-in token and creates the Lead or Ticket.
func (t *Tables) ConfirmWebFormSubmission(ctx context.Context, token string) (*FormSubmission, error) {
	sub, err := t.WebForms.Submissions.Find().Where(map[string]any{
		"FormSubmissions.confirm_token": strings.TrimSpace(token),
		"FormSubmissions.status":        "pending_confirm",
	}).FirstOrFail(ctx)
	if err != nil {
		return nil, err
	}
	form, err := t.WebForms.Get(ctx, sub.FormID)
	if err != nil {
		return nil, err
	}
	var answers map[string]string
	_ = json.Unmarshal([]byte(sub.PayloadJSON), &answers)
	sub.Status = "accepted"
	sub.ConfirmToken = ""
	if err := t.materializeFormSubmission(ctx, form, sub, answers); err != nil {
		return nil, err
	}
	return sub, nil
}

func (t *Tables) materializeFormSubmission(ctx context.Context, form *WebForm, sub *FormSubmission, answers map[string]string) error {
	return t.WebForms.Transactional(ctx, func(txCtx context.Context) error {
		if form.TargetType == "ticket" {
			subj := strings.TrimSpace(answers["subject"])
			if subj == "" {
				subj = "Support request via " + form.Name
			}
			tk := &Ticket{
				Subject:      subj,
				Description:  sub.PayloadJSON,
				Status:       TicketStatusOpen,
				Priority:     PriorityMedium,
				AssignedToID: form.OwnerID,
			}
			if err := t.Tickets.SaveOrFail(txCtx, tk); err != nil {
				return err
			}
			sub.TicketID = &tk.ID
		} else {
			first := strings.TrimSpace(answers["first_name"])
			if first == "" {
				first = strings.TrimSpace(answers["name"])
			}
			if first == "" {
				first = "Website Visitor"
			}
			lead, err := t.Leads.NewEntity(txCtx, map[string]any{
				"first_name": first,
				"last_name":  strings.TrimSpace(answers["last_name"]),
				"email":      strings.TrimSpace(answers["email"]),
				"phone":      strings.TrimSpace(answers["phone"]),
				"company":    strings.TrimSpace(answers["company"]),
				"source":     "web_form:" + form.Slug,
				"notes":      sub.PayloadJSON,
			})
			if err != nil {
				return err
			}
			if lead.HasErrors() {
				return errors.New("invalid lead submission fields")
			}
			lead.OwnerID = form.OwnerID
			if err := t.Leads.SaveOrFail(txCtx, lead); err != nil {
				return err
			}
			sub.LeadID = &lead.ID
		}
		return t.WebForms.Submissions.SaveOrFail(txCtx, sub)
	})
}
