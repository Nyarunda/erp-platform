# Journals from Excel, vouchers and more checks: requirements

Follows [journal templates and batches](../journal-batches/requirements.md). The owner asked on 30 December 2026 to take over what is good in the earlier system and to do better where it is weak.

## Why

Long journals are often prepared in Excel, and typing them again brings mistakes. Auditors ask for a signed paper for each journal. A wrong year in a date and an invoice that is recorded twice are common mistakes that nothing catches yet.

## What

### Lines from Excel

1. On a new journal or a draft, **Load from Excel** fills in the lines from an `.xlsx` workbook. The first row has the headings: **Account**, **Note**, **Debit**, **Credit**, **Currency amount** and the name of each dimension. Only the account and the amounts are needed.
2. Everything fits or nothing is loaded. Each problem names its row in Excel. Columns that are not used are named too.
3. Loading only fills in the page. Nothing is saved until the user presses **Save draft** or **Post journal**, so every check of a typed journal also counts for a loaded one. There is no second way to change a draft: one that must not change, because it waits for approval or is approved, cannot be changed by loading either.
4. The workbook stays on the user's computer. Only the lines are sent, when the user saves.

### Voucher

5. **Print** on a posted journal prints a voucher: company, number, date, reference, lines, totals, who posted it, and room for three signatures. It says so when the user may not see all lines.

### Dates after today

6. In **Finance setup** a company can refuse dates after today. It chooses the time zone that says what today is. It is off at first, and a change is recorded.
7. The rule counts for every posting, also for reversals and later modules.

### References used before

8. When a posted journal has the same reference, the page says which one before the user posts. It is a warning, because a reference can rightly come twice. Reversed journals do not count. **Check** of a batch says it too.
9. A user is only told about journals that they may see.

### Checks happen when it posts

10. What changed after a draft was saved counts when it posts: an account that was switched off, became a group or a control account, a value that was switched off, a closed month, or a new rule. Tests prove each of these for a draft, a batch and a check.

## Out of scope

- Many journals from one workbook into a batch
- Attached files, a balancing account on the same line, and dimensions that follow from an account beyond the default rules
- Old `.xls` workbooks
