# Journal templates, batches and progress: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A template | A user starts a journal from it | The lines are filled in. Someone without the permission cannot change it | `TestJournalTemplates`, `journals.test.ts`, user script 1 |
| 2 | A batch with a wrong journal | **Post all** | The others are posted. The wrong one stays, with its reason | `TestJournalBatches`, `journals.test.ts`, user script 2 |
| 3 | A batch | **Check** | Problems are shown and nothing is saved, not even a number | `TestCheckSavesNothing` |
| 4 | A draft | It is posted twice, also at the same moment | There is one journal, and both answers name it | `TestDraftPostsOnce` |
| 5 | A colleague's batch is being posted | Others post | Nobody is refused, and nobody waits longer than a moment | `TestBatchDoesNotBlockOthers` |
| 6 | Long work | It runs, is stopped, or loses the connection | The window shows count and percentage, and stops cleanly | `progress.test.ts` |
| 7 | Any page | Something is saved | A short message appears and goes away | `progress.test.ts` |
| 8 | A company with postings | Someone changes the balancing dimension without a reason | It is refused. With a reason it is recorded | `TestPostingRules`, user script 3 |
| 9 | Another organisation, another company, or a limited role | It uses batches, templates or drafts of others | Nothing is seen or changed | `TestTenantsAreSeparate`, `TestJournalBatches` |
