# Fiscal years and periods: requirements

Roadmap item 4.

## Why

Every posting belongs to a period, and finance must be able to stop changes to a month once it is reported. Clients start their year in different months, so the year cannot be fixed in the program.

## What

### Fiscal years

1. Each company has its own fiscal years. The first one starts in any month. It starts on the first day of the month.
2. Every later year starts on the day after the last one ends, so there is never a gap or an overlap.
3. A year has 12 monthly periods. For a first short year, or when a company moves its year end, it can have 1 to 18.
4. The next year can be added and used before the old one is closed.
5. The last year can be removed while none of its periods is closed, so that a wrong start month can be corrected. Once something is posted in it, the ledger prevents this (item 5).

### Periods

6. A period has one of four statuses:

   | Status | Who can post | Moves to |
   | --- | --- | --- |
   | Not open yet | Nobody | Open |
   | Open | Normal posting | Adjusting, Closed |
   | Adjusting | Adjustment and closing batches only | Open, Closed |
   | Closed | Nobody | Adjusting, by reopening |

7. The periods of a new year are not open yet, so a wrong date cannot post into a future month. Opening a period also opens every earlier one that is not open yet.
8. Periods close in order: a period closes only when every earlier one of the company is closed, also those of earlier years.
9. Only the latest closed period can be reopened. It needs a reason and its own permission, and it goes to Adjusting.
10. Closing waits for a posting that is still in progress, and a posting that starts later sees the closed period.
11. The database makes these checks. The server's role cannot write to the tables, only call the functions.
12. Every change is in the activity records, with the reason for reopening.

## Permissions in this feature

| Permission | Allows | Can be limited to |
| --- | --- | --- |
| See fiscal years and periods | Read them | A company, a dimension value |
| Manage fiscal years and periods | Add and remove years; open, adjust and close periods | A company |
| Reopen closed periods | Reopen the latest closed period, with a reason | A company |

The last two include the first.

## Out of scope

- Posting, and who may post in an adjusting period: item 5. The posting service must lock the period row for sharing before it reads the status
- Closing a year into retained earnings, and reopening it: item 20. Until then the last period of a year closes like any other. Item 20 will refuse that and close it together with the year
- Checks before closing, such as unposted invoices or missing runs. Each module adds its own
- Locks by area, such as sales or stock, and letting a role in for a limited time. An area has nothing to lock before its module exists. Item 9 brings the first one
- Years before the first one. Enter older history as opening balances (item 21)
- Weekly or 4-4-5 periods

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Should a period open by itself when its month starts? | No. Someone opens it |
| Must the person who reopens a period be someone else than the one who closed it? | No, but the two permissions can be given to different people |
