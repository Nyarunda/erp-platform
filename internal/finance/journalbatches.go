package finance

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

const maxDraftsInBatch = 500

// JournalBatch is a named list of drafts that are posted together, each as its own journal.
type JournalBatch struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// JournalBatches lists the batches of a company. Drafts name the batch they are in.
func JournalBatches(s *access.Session, companyID int32) ([]JournalBatch, error) {
	rows, err := queries(s).ListJournalBatches(s.Context(), companyID)
	list := []JournalBatch{}
	for _, b := range rows {
		list = append(list, JournalBatch{b.JournalBatchID, b.Name})
	}
	return list, err
}

var batchMessages = map[string]string{"journal_batches_name": "Another batch has this name."}

// AddJournalBatch adds an empty batch.
func AddJournalBatch(s *access.Session, companyID int32, b JournalBatch) error {
	name, err := cleanName(b.Name)
	if err != nil {
		return err
	}
	_, err = queries(s).AddJournalBatch(s.Context(), financedb.AddJournalBatchParams{CompanyID: companyID, Name: name, UserID: s.User()})
	return explain(err, batchMessages)
}

// ChangeJournalBatch gives a batch another name.
func ChangeJournalBatch(s *access.Session, companyID, id int32, b JournalBatch) error {
	name, err := cleanName(b.Name)
	if err != nil {
		return err
	}
	changed, err := queries(s).UpdateJournalBatch(s.Context(), financedb.UpdateJournalBatchParams{CompanyID: companyID, JournalBatchID: id, Name: name})
	if err == nil && changed == 0 {
		return access.Refuse(access.NotFound, "This batch does not exist.")
	}
	return explain(err, batchMessages)
}

// RemoveJournalBatch removes an empty batch.
func RemoveJournalBatch(s *access.Session, companyID, id int32) error {
	_, err := queries(s).DeleteJournalBatch(s.Context(), financedb.DeleteJournalBatchParams{CompanyID: companyID, JournalBatchID: id})
	return explainRemoval(err, "batch", map[string]string{
		"journal_drafts_batch": "This batch still has drafts. Post or remove them first. Some may be those of a colleague.",
	})
}

// joinBatch makes sure that a batch exists and has room for one more draft.
func joinBatch(s *access.Session, companyID int32, id *int32) error {
	if id == nil {
		return nil
	}
	q := queries(s)
	if _, err := q.LockJournalBatch(s.Context(), financedb.LockJournalBatchParams{CompanyID: companyID, JournalBatchID: *id}); errors.Is(err, pgx.ErrNoRows) {
		return access.Refuse(access.Invalid, "This batch does not exist any more. Choose another one.")
	} else if err != nil {
		return err
	}
	count, err := q.CountDraftsInBatch(s.Context(), financedb.CountDraftsInBatchParams{CompanyID: companyID, JournalBatchID: id})
	if err == nil && count >= maxDraftsInBatch {
		return access.Refuse(access.Invalid, "A batch holds up to %d drafts. Start another batch.", maxDraftsInBatch)
	}
	return err
}

// JournalTemplate is a journal to start from. Like a draft, it can be unfinished.
type JournalTemplate struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	JournalText
}

// JournalTemplates lists the templates of a company.
func JournalTemplates(s *access.Session, companyID int32) ([]JournalTemplate, error) {
	rows, err := queries(s).ListJournalTemplates(s.Context(), companyID)
	if err != nil {
		return nil, err
	}
	list := []JournalTemplate{}
	for _, t := range rows {
		one := JournalTemplate{ID: t.TemplateID, Name: t.Name}
		if err := json.Unmarshal(t.Content, &one.JournalText); err != nil {
			return nil, fmt.Errorf("read template %d: %w", t.TemplateID, err)
		}
		list = append(list, one)
	}
	return list, nil
}

// AddJournalTemplate adds a template.
func AddJournalTemplate(s *access.Session, companyID int32, t JournalTemplate) error {
	return saveJournalTemplate(s, companyID, 0, t)
}

// ChangeJournalTemplate changes a template. Journals made from it stay as they are.
func ChangeJournalTemplate(s *access.Session, companyID, id int32, t JournalTemplate) error {
	return saveJournalTemplate(s, companyID, id, t)
}

func saveJournalTemplate(s *access.Session, companyID, id int32, t JournalTemplate) error {
	name, err := cleanName(t.Name)
	if err != nil {
		return err
	}
	t.Date = "" // a new journal gets its own
	content, err := draftContent(t.JournalText)
	if err != nil {
		return err
	}
	q, action := queries(s), "journal_template.added"
	if id == 0 {
		_, err = q.AddJournalTemplate(s.Context(), financedb.AddJournalTemplateParams{CompanyID: companyID, Name: name, Content: content})
	} else {
		action = "journal_template.changed"
		var changed int64
		changed, err = q.UpdateJournalTemplate(s.Context(), financedb.UpdateJournalTemplateParams{CompanyID: companyID, TemplateID: id, Name: name, Content: content})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This template does not exist.")
		}
	}
	if err != nil {
		return explain(err, map[string]string{"journal_templates_name": "Another template has this name."})
	}
	return recordTemplate(s, companyID, action, name)
}

// RemoveJournalTemplate removes a template.
func RemoveJournalTemplate(s *access.Session, companyID, id int32) error {
	name, err := queries(s).DeleteJournalTemplate(s.Context(), financedb.DeleteJournalTemplateParams{CompanyID: companyID, TemplateID: id})
	if err != nil {
		return explainRemoval(err, "template", nil)
	}
	return recordTemplate(s, companyID, "journal_template.removed", name)
}

func recordTemplate(s *access.Session, companyID int32, action, name string) error {
	company, err := queries(s).GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	return s.Record(action, "%s: %s", company, name)
}

func cleanName(text string) (string, error) {
	name, err := cleanText(text, 100)
	if err == nil && name == "" {
		return "", access.Refuse(access.Invalid, "Enter a name.")
	}
	return name, err
}
