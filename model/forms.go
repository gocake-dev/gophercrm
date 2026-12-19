package model

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/datasource"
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
		InList("target_type", []any{FormTargetLead, FormTargetTicket}, validation.Message("target_type must be lead or ticket")).
		Add("fields_json", "validFields", validation.Rule{Func: validFormFields, Message: "fields_json must be a JSON array of fields with a unique name and a type of text, email, tel, textarea, select or checkbox"}).
		GreaterThanOrEqual("min_submit_seconds", 0, validation.Message("min_submit_seconds must be >= 0")))
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[WebForm]) error {
		rules.Add(rules.IsUnique([]string{"slug"}, "A form with this slug already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// Form targets and submission states.
const (
	FormTargetLead   = "lead"
	FormTargetTicket = "ticket"

	SubmissionAccepted       = "accepted"
	SubmissionSpam           = "spam"
	SubmissionPendingConfirm = "pending_confirm"
)

// FormFieldTypes lists the input types of a form field.
var FormFieldTypes = []string{"text", "email", "tel", "textarea", "select", "checkbox"}

// defaultFormFieldMaxLength bounds an answer whose field sets no max_length.
const defaultFormFieldMaxLength = 5000

// FormField is one input of a web form, an element of fields_json.
type FormField struct {
	Name      string   `json:"name"`
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	Required  bool     `json:"required"`
	MaxLength int      `json:"max_length,omitempty"`
	Options   []string `json:"options,omitempty"`
}

// Fields decodes FieldsJSON.
func (f *WebForm) Fields() ([]FormField, error) {
	var fields []FormField
	err := json.Unmarshal([]byte(f.FieldsJSON), &fields)
	return fields, err
}

func validFormFields(v any, _ *validation.Context) (bool, string) {
	s, _ := v.(string)
	var fields []FormField
	if json.Unmarshal([]byte(s), &fields) != nil {
		return false, ""
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if strings.TrimSpace(f.Name) == "" || seen[f.Name] || !slices.Contains(FormFieldTypes, f.Type) || f.MaxLength < 0 {
			return false, ""
		}
		seen[f.Name] = true
	}
	return true, ""
}

// FormSubmitInput is the public form submission payload. The honeypot field
// and the time the visitor took are the spam signals.
type FormSubmitInput struct {
	Answers        map[string]string `json:"answers"`
	Honeypot       string            `json:"_hp"`
	ElapsedSeconds int               `json:"elapsed_seconds"`
}

// checkFormAnswers keeps the answers to the form's fields, trimmed, and
// returns the validation errors of those that break their field's rules.
func checkFormAnswers(fields []FormField, answers map[string]string) (map[string]string, validation.Errors) {
	clean := make(map[string]string, len(fields))
	errs := validation.Errors{}
	fail := func(field, rule, msg string) {
		errs[field] = append(errs[field], validation.RuleError{Rule: rule, Message: msg})
	}
	for _, f := range fields {
		val := strings.TrimSpace(answers[f.Name])
		if f.Type == "checkbox" && val != "true" {
			val = "" // unticked: a required checkbox must be ticked
		}
		maxLen := f.MaxLength
		if maxLen == 0 {
			maxLen = defaultFormFieldMaxLength
		}
		switch {
		case val == "" && f.Required:
			fail(f.Name, "required", "This field is required")
		case val == "":
		case len(val) > maxLen:
			fail(f.Name, "maxLength", fmt.Sprintf("Use at most %d characters", maxLen))
		case f.Type == "email" && !validation.Email(val):
			fail(f.Name, "email", "Enter a valid email address")
		case f.Type == "select" && !slices.Contains(f.Options, val):
			fail(f.Name, "inList", "Choose one of the listed options")
		}
		if val != "" {
			clean[f.Name] = val
		}
	}
	return clean, errs
}

// SubmitWebForm checks a public submission against the form's fields and
// origins, absorbs spam silently, and either asks for a double opt-in by
// email or creates the lead or ticket at once.
func (t *Tables) SubmitWebForm(ctx context.Context, slug, origin string, in FormSubmitInput) (*FormSubmission, error) {
	form, err := t.WebForms.Find().Where(map[string]any{"WebForms.slug": strings.ToLower(strings.TrimSpace(slug)), "WebForms.is_active": true}).FirstOrFail(ctx)
	if err != nil {
		return nil, err
	}
	if !form.allowsOrigin(origin) {
		return nil, ErrForbidden
	}
	sub := &FormSubmission{FormID: form.ID, Status: SubmissionAccepted, CreatedAt: time.Now().UTC().Truncate(time.Second)}
	if strings.TrimSpace(in.Honeypot) != "" || in.ElapsedSeconds < form.MinSubmitSeconds {
		raw, err := json.Marshal(in.Answers)
		if err != nil {
			return nil, err
		}
		sub.Status, sub.IsSpam, sub.PayloadJSON = SubmissionSpam, true, truncate(string(raw), defaultFormFieldMaxLength)
		return sub, t.WebForms.Submissions.SaveOrFail(ctx, sub)
	}
	fields, err := form.Fields()
	if err != nil {
		return nil, err
	}
	answers, errs := checkFormAnswers(fields, in.Answers)
	if form.DoubleOptIn && answers["email"] == "" && len(errs["email"]) == 0 {
		errs["email"] = validation.FieldErrors{{Rule: "required", Message: "An email address is needed to confirm this request"}}
	}
	if len(errs) > 0 {
		return nil, validation.NewFailedError(errs)
	}
	raw, err := json.Marshal(answers)
	if err != nil {
		return nil, err
	}
	sub.PayloadJSON = string(raw)
	if !form.DoubleOptIn {
		return sub, t.materializeFormSubmission(ctx, form, sub, answers)
	}
	sub.Status, sub.ConfirmToken = SubmissionPendingConfirm, randomHex(16)
	err = t.WebForms.Transactional(ctx, func(txCtx context.Context) error {
		if err := t.WebForms.Submissions.SaveOrFail(txCtx, sub); err != nil {
			return err
		}
		return t.sendFormConfirmation(txCtx, form, sub, answers["email"])
	})
	return sub, err
}

// allowsOrigin reports whether a browser on origin may submit the form: any
// origin when the form lists none, and requests without an Origin header.
func (f *WebForm) allowsOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if strings.TrimSpace(f.AllowedOrigins) == "" || origin == "" {
		return true
	}
	for _, o := range strings.Split(f.AllowedOrigins, ",") {
		if strings.EqualFold(strings.TrimSpace(o), origin) {
			return true
		}
	}
	return false
}

// ConfirmWebFormSubmission completes a double opt-in: it creates the lead or
// ticket of the pending submission that token belongs to. It locks the
// submission row inside a transaction so concurrent confirmations cannot create
// duplicate records.
func (t *Tables) ConfirmWebFormSubmission(ctx context.Context, token string) (*FormSubmission, error) {
	trimmed := strings.TrimSpace(token)
	var confirmed *FormSubmission
	err := t.WebForms.Transactional(ctx, func(txCtx context.Context) error {
		found, err := t.WebForms.Submissions.Find().Where(map[string]any{
			"FormSubmissions.confirm_token": trimmed,
			"FormSubmissions.status":        SubmissionPendingConfirm,
		}).FirstOrFail(txCtx)
		if err != nil {
			return err
		}
		sub, err := t.WebForms.Submissions.GetForUpdate(txCtx, found.ID)
		if err != nil {
			return err
		}
		if sub.Status != SubmissionPendingConfirm || sub.ConfirmToken != trimmed {
			return &datasource.RecordNotFoundError{Table: "form_submissions"}
		}
		form, err := t.WebForms.Get(txCtx, sub.FormID)
		if err != nil {
			return err
		}
		var answers map[string]string
		if err := json.Unmarshal([]byte(sub.PayloadJSON), &answers); err != nil {
			return err
		}
		if err := orm.SetColumnValue(sub, "status", SubmissionAccepted); err != nil {
			return err
		}
		sub.ConfirmToken = ""
		if err := t.materializeFormSubmission(txCtx, form, sub, answers); err != nil {
			return err
		}
		confirmed = sub
		return nil
	})
	return confirmed, err
}

// materializeFormSubmission creates the lead or ticket of an accepted
// submission and saves the submission, in one transaction.
func (t *Tables) materializeFormSubmission(ctx context.Context, form *WebForm, sub *FormSubmission, answers map[string]string) error {
	return t.WebForms.Transactional(ctx, func(txCtx context.Context) error {
		if form.TargetType == FormTargetTicket {
			subject := answers["subject"]
			if subject == "" {
				subject = "Support request via " + form.Name
			}
			tk := &Ticket{Subject: subject, Description: sub.PayloadJSON, Status: TicketStatusOpen, Priority: PriorityMedium, AssignedToID: form.OwnerID}
			if err := t.Tickets.SaveOrFail(txCtx, tk); err != nil {
				return err
			}
			sub.TicketID = &tk.ID
			return t.WebForms.Submissions.SaveOrFail(txCtx, sub)
		}
		first := answers["first_name"]
		if first == "" {
			first = answers["name"]
		}
		if first == "" {
			first = "Website Visitor"
		}
		lead, err := t.Leads.NewEntity(txCtx, map[string]any{
			"first_name": first,
			"last_name":  answers["last_name"],
			"email":      answers["email"],
			"phone":      answers["phone"],
			"company":    answers["company"],
			"source":     "web_form:" + form.Slug,
			"notes":      sub.PayloadJSON,
		})
		if err != nil {
			return err
		}
		if lead.HasErrors() {
			return validation.NewFailedError(lead.Errors())
		}
		lead.OwnerID = form.OwnerID
		if err := t.Leads.SaveOrFail(txCtx, lead); err != nil {
			return err
		}
		sub.LeadID = &lead.ID
		return t.WebForms.Submissions.SaveOrFail(txCtx, sub)
	})
}
