# Journals from Excel, vouchers and more checks: plan

| Part | Change |
| --- | --- |
| `db/migrations/00010_journal_checks.sql` | Table `date_limits`, a trigger on `gl_batches` that refuses later dates, and an index for references |
| `db/migrations/00011_dimension_set_order.sql` | Two postings at once with the same new combinations of values no longer block each other |
| `internal/finance/postingrules.go` | The setting `todayIn`, a time zone or nothing |
| `internal/finance/journals.go` | `FindReference` and `CheckDraft` |
| `internal/server/journals.go` | `GET journal-reference`, and warnings from a check |
| `web/src/workbook.ts` | Reads the first sheet of a workbook as text |
| `web/src/journalLines.ts` | Turns the rows into lines, or into a list of problems |
| `web/src/pages/JournalPage.vue` | **Print**, with a print layout |

## Decisions

- **A check leaves no trace.** `Session.Try` undoes the work and also what it recorded. Before this, the server log named a check as a posting.
- **The browser reads the workbook.** The server then needs no upload address and never opens a file from outside. A harmful file can only trouble the page of the person who chose it, and its size is limited before it is unpacked.
- **Only `fflate` is added**, to unpack the file. It is small and needs nothing else. Reading the few parts that we need takes about sixty lines.
- **Amounts stay text.** Excel itself keeps 15 digits, and stores 0.3 at times as 0.30000000000000004. The text is brought back to those 15 digits, as Excel shows it. An amount with more than four decimals is refused, never rounded.
- **The date rule is a trigger on the ledger**, so no function that writes a batch can forget it.
- **Today needs a time zone.** Just after midnight in Nairobi it is still yesterday in the server's clock.
- **One posting at a time makes new sets of dimension values.** Two that made the same two sets in opposite order each waited for the other, and one failed. The wait is short, and only for combinations that nobody has used before.
