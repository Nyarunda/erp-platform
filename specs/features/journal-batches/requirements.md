# Journal templates, batches and progress: requirements

Asked for by the owner on 30 December 2026, after [posting and journals](../posting-and-journals/requirements.md).

## Why

Month end brings many similar journals. Typing each from nothing and posting them one by one is slow. One person's long posting must not stop a colleague, and everyone should see what the system is doing.

## What

### Templates

1. A company keeps journal templates: a name, and a journal with accounts, notes, dimension values and, where they are always the same, amounts. A new journal can start from one.
2. A template never posts by itself. Only someone who may manage posting rules adds, changes or removes one, and it is recorded.

### Batches

3. A batch is a named list of drafts, such as **December rent**. A draft is in one batch or in none. A batch holds up to 500 drafts.
4. **Post all** posts the drafts of a batch one after another. Each journal is saved by itself. One that is refused stays in the batch as a draft, with the reason on screen, and the others go on.
5. **Check** tries every journal of a batch the same way and saves nothing.
6. **Nobody waits for a batch.** No lock lasts longer than one journal, so colleagues go on posting while a batch runs.
7. Stopping halfway, closing the browser or pressing twice does no harm. What is posted stays posted once, and the rest is still there.
8. An empty batch can be used again or removed.

### Progress and messages

9. Long work shows a window with a bar, a count such as 12 of 40, the percentage, what went wrong and a **Stop** button. Every later screen uses the same window.
10. When something is saved, posted or removed, a short message appears in the corner and goes away by itself. Every screen does this. Errors stay on the page until the next try.

### Finance setup in one place

11. The page **Finance setup** takes the place of **Posting rules**. It holds the balancing dimension, the largest journal, the dimension rules and the journal templates of a company, and links to accounts, categories, dimensions and periods.
12. Once something is posted, changing the balancing dimension or its clearing account needs a reason. The reason is recorded. Earlier batches keep their lines.

## Limits

- A user can check or post 1,000 drafts of batches in a minute. The window waits when that is reached. The limit of 30 for single journals stays.

## Out of scope

- Approval of journals, substitutes, notifications and reminders: built later as [approvals](../approvals/requirements.md)
- Journals that repeat by themselves: items 14 and 18
- Loading lines from a spreadsheet: built later with [journal files and checks](../journal-files-and-checks/requirements.md)
- Lines on customers and suppliers: built later as [account types](../account-types/requirements.md)

## Answers from the owner, 30 December 2026

| Question | Answer |
| --- | --- |
| Must a second person approve a journal? | No. Someone can save a draft for a colleague to post |
| May a reversal have an earlier date than its journal? | No |
| May the balancing dimension change after the first posting? | Yes, from a controlled place in the finance setup, and it is recorded |
