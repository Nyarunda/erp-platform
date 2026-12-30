# Approvals: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00009_approvals.sql` | Tables for flows, steps and approvers, requests with their own copy of the steps, answers, managers, substitutes, requests passed on, and notifications. Number 00008 belongs to the dimension order |
| `internal/approval` | The engine: `setup.go`, `requests.go`, `people.go` (who may answer), `substitutes.go`, `reminders.go` |
| `internal/notify` | Writes and reads notifications. The only place that a later email channel has to change |
| `internal/access` | Two permissions, background work for each client, and requests that do not keep a session alive |
| `internal/server` | API addresses |
| `cmd/erp` | The server starts the hourly reminders |
| `web` | Pages **Approvals**, one approval, **Substitutes**, **Notifications** and **Approval setup**, and the bell |

## How a module uses it

A module registers its document type once, then calls four functions inside its own transaction:

| Function | When |
| --- | --- |
| `Submit` | The user sends the document. It says when no approval is needed |
| `Require` | Just before the document is completed. It refuses when a needed approval is missing or the content differs |
| `Finish` | After it is completed, with the new number. One approval completes one document |
| `Free` | Before a change or removal. It refuses while the document waits, and ends an approval when the content changes |

The module gives the type, company, own number, title, amount, the dimension values of each line, a picture to show and the exact content. The engine keeps a SHA-256 fingerprint of the content.

## Journals

- What is sent is a saved draft. Sending first posts it on trial and undoes it, so nobody is asked about a journal that cannot post.
- The content, the lines and the picture come from the ledger lines of that trial. So a default branch that posting fills in counts for the choice of flow, and leaving a branch empty does not avoid a rule.
- `postJournal` calls `Require` after the lines are written and before they are saved. A refusal undoes the posting. Single journals, drafts and batches all pass there.
- **Check** in a batch does not ask for approval, because it only tries the journal.
- The page asks for each draft of a batch one by one, in the shared progress window.

## How it works

- **Requests copy their steps**, so a change of setup never moves a request that is on its way. The manager is looked up when sending. Holders of a role are looked up when answering, so that someone who lost the role cannot answer.
- **Substitutes are looked up when answering**, and nothing is reassigned. When the absence ends, the substitute's right ends by itself.
- **Locks:** an answer locks the row of its own request only. Setup changes wait for each other.
- **One live request for a document** is a unique index, so two clicks cannot send it twice.
- **The server's role** can add answers but not change them, and cannot change what was sent. Column rights in the database enforce this.
- **Absences are moments, not dates.** The browser sends the start and end of the day in the user's own time zone.
- **Reminders** lock the requests that are due and skip those that another server is handling.

## Slices

1. Tables, people and requests, with tests
2. Setup and substitutes, with tests
3. Notifications and reminders, with tests
4. API, with tests
5. Pages, with tests, then the whole flow in a real browser
6. Journals
7. Guides, changelog and roadmap

## Risks

- **A flow that nobody can answer.** Sending is refused early. If people leave later, the request shows it, and an approver can be added.
- **Someone removes a flow to avoid it.** Managing approvals is its own permission, and every change is in the activity records.
- **Many waiting requests.** Who may answer is worked out when the list opens, over the waiting requests only. The list shows the oldest 200.
