# Journal templates, batches and progress: plan

## What we learned from the owner's earlier system

| There | Here |
| --- | --- |
| A journal is a batch under a template, and posts as a whole | A journal posts as a whole. A batch groups journals, and each posts by itself |
| Ledger tables are locked while a journal posts, so others wait | Only rows are locked, for one journal at a time. Balances are spread over four rows |
| A line names a type of account, such as bank, customer or supplier, and then the account | An account has its own type. Control accounts are closed to journals until parties exist |
| A trial posting runs before a journal goes for approval | **Check** does this, and approval can use it |
| Lines are copied to a second table after posting | The ledger is the record. The draft is removed |
| Long work shows a bar and a count | The same, for every screen |

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00007_journal_batches.sql` | Tables `journal_batches` and `journal_templates`, and `batch_id` on `journal_drafts` |
| `internal/finance/journals.go` | `PostDraft`, which posts or checks one draft |
| `internal/finance/journalbatches.go` | Batches and templates |
| `internal/server/journals.go` | Their addresses, and the limit for batches |
| `web/src/stores/toasts.ts`, `components/ToastList.vue` | Short messages. `useAction` shows one when it is given a text |
| `web/src/stores/progress.ts`, `components/ProgressWindow.vue` | The progress window. `runAll` works through a list |
| `web/src/pages/FinanceSetupPage.vue` | In place of **Posting rules** |

## How it works

- **The browser posts a batch**, one request for each draft. So the count is real, each journal is one short transaction, and there is no background job that can get stuck.
- **The request key of a draft is its number.** Posting it again gives the journal that it became.
- **Check** posts inside a savepoint and undoes it. It uses up no journal number.

## Where approval fits

Every journal that a user types, alone or in a batch, goes through `postJournal` in `internal/finance/journals.go`, before the posting service is called. A draft has a number and a version that goes up with each change. Approval can therefore:

1. call `PostDraft` with `check` before it accepts a request, so that nobody approves a journal that cannot post
2. approve one version of a draft, so that a later change needs a new approval
3. refuse in `postJournal` when the company's setting asks for approval and that version has none

The setting belongs on **Finance setup** and is off by default. It comes with the approval feature, because a switch without anyone to approve would only stop journals.

## Risks

- Journal numbers without gaps mean that two journals of one company are numbered one after the other. The wait is a few thousandths of a second. The tests measure it.
