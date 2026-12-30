# Trial balance and ledger detail: requirements

Roadmap item 6. The rules come from the [finance design](../../../docs/finance/design.md), requirements R6 and R9, and the [working rules](../../../AGENTS.md#finance-rules).

## Why

Journals can be posted, but nobody can see what an account holds. An accountant needs the balance of every account, proof that the books balance, and the lines behind any figure.

## What

### Trial balance

1. For one company and a range of periods, it shows each account with its opening balance, its debits and credits in the range, and its closing balance. Balances stand in a debit or a credit column. All amounts are in the company's currency.
2. Accounts are shown in their tree. A group shows the net balance of everything inside it. Accounts and groups without any amount are left out.
3. The total adds up the accounts, not the groups. Total debits equal total credits for the opening balance, the movement and the closing balance.
4. It starts with the fiscal year that has today's date, from its first period up to the current one. When no year has today's date, it uses the latest year.
5. It can be limited to one dimension value and everything inside it, such as a branch or a region. When its debits and credits then differ, the page says why.

### Ledger detail

6. **Every amount in the trial balance opens the lines behind it**, for the same dates and dimension value. This also works for a group.

   | Amount | Opens |
   | --- | --- |
   | Opening balance | Every line before the range |
   | Debits, credits, closing balance | The lines in the range, between the opening and the closing balance |

7. For one account or group, and any two dates, it shows the opening balance, each line with a running balance, the total debits and credits, and the closing balance. The first date can be left empty, which means from the beginning.
8. A line shows its date, document, what it is for, dimension values, debit, credit and the balance after it. A group also shows the account. A line in another currency also shows that amount.
9. The document opens the journal, for users who may see journals.
10. Lines are in order of date, then of posting. The page loads 100 at a time. The opening and closing balance are always those of the whole range.
11. The page can also be opened from the menu, to look up any account.
12. The address holds what was chosen, so that a view can be kept as a bookmark, and the browser's back button returns to it.

### Access

13. A new permission **See the ledger** covers both pages. It can be limited to a company or to a dimension value, and includes seeing accounts and periods.
14. A user who is limited to a branch gets balances and lines of that branch only, with a note that there may be more.

## Out of scope

- Choosing rows and columns, comparing years, and splitting by dimension with a “not set” part: item 7
- Export to Excel and PDF: with the report engine, item 7
- Several dimension values at once: item 7
- Issued reports that never change: item 20

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| What is the opening balance of income and expense accounts before last year is closed? | It includes last year's result, because nothing has moved it to retained earnings yet. The books then still balance. Closing a year (item 20) brings it to nil |
| Does See journals also allow the ledger? | No. The ledger shows every module, so it has its own permission. Administrators have it already |
