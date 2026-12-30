# Posting and journals: requirements

Roadmap item 5. The rules come from the [finance design](../../../docs/finance/design.md) and the [working rules](../../../AGENTS.md#finance-rules).

## Why

Nothing can be posted yet. Every later module, such as invoices, stock and depreciation, writes to the ledger through one posting service. Journals are its first user, and give finance staff a way to record what no module covers.

## What

### The posting service

1. It is the only writer of ledger batches, entries and period balances. All three are written in one transaction. The server's role can read these tables but not write to them.
2. Posted rows are never changed or removed. The database refuses it, also for the owner role.
3. A batch has at least two lines, and its debits equal its credits.
4. It refuses, and names the line and the account or dimension:

   | What is wrong | |
   | --- | --- |
   | Batch | Not balanced, fewer than two lines, or the class for closing a year, which only item 20 may use |
   | Date | No fiscal year has it, or its period is not open yet or closed. An adjusting period takes only adjustments |
   | Account | Unknown, of another company, a group or switched off. A journal cannot use a control account |
   | Amount | Zero, more than four decimals, too large, or currency amounts that do not fit together |
   | Dimension value | Unknown, a group, switched off, two of one dimension, or of a dimension that the company does not use |
   | Dimension rule | A required value is missing, a blocked one is given, or a value is outside its part of the tree |
   | Balancing dimension | A line has no value for it |

5. **A repeated request posts once.** Each request has a key. The same request again gives the first batch back, also when both arrive together. The same key with other content is refused.
6. Each line holds three amounts: in the company's currency, in the currency of the transaction and in the currency of the account.
7. When many users post to one account, each balance is spread over up to four rows, so that they wait less for each other.
8. A posting that hangs is stopped, so that it cannot hold up the closing of a period.
9. `erp check-ledger` compares the period balances of every client with the ledger, and checks that every batch balances. The hosting feature runs it every night.

### Dimension rules and the balancing dimension

10. A company sets rules for a dimension on all accounts, on a group of accounts or on one account. The nearest rule counts: the account's own, then that of the group above it, and so on.

    | Rule | Effect on a line |
    | --- | --- |
    | Required | Must have a value |
    | Default | Gets this value when it has none |
    | Blocked | Must not have a value |
    | Within | Must have a value inside this part of the tree |
    | Optional | No rule. It lifts a rule from higher up |

11. A company can choose one balancing dimension, such as branch, and a clearing account. Then every line needs a value for it. When a posting crosses branches, the service adds a clearing line for each, so that every branch balances by itself.

### Journals

12. A journal has a date, an optional reference, what it is for, and lines with an account, note, dimension values and a debit or credit. It is entered in the company's currency. A line on an account in another currency also needs its amount in that currency.
13. Posted journals are numbered for each company without gaps: JV-00001, JV-00002.
14. An unfinished journal can be saved as a draft, changed and removed. A draft has no number and is not in the ledger. Its author sees it, and so does everyone who may post for the whole company. When two people change or post the same draft, the second is told.
15. A journal in an adjusting period is posted as an adjustment. That needs its own permission.
16. A journal is corrected by reversing it, with a date and a reason. The reversal is a new journal with the opposite amounts, also of the clearing lines. It works when an account or value was switched off since. A journal is reversed once, and a reversal cannot be reversed. A journal can be copied to a new one.
17. A company can set the largest journal it accepts. A user can post 30 times in a minute. More is refused and logged as a warning.
18. A user whose role is limited to a branch posts only lines of that branch, and sees only those lines of a journal, with a note that there are others.
19. Postings, reversals and changes to the rules are in the activity records.

### What a first posting locks

20. The category, type, currency and group setting of an account with entries, and the currency of the company. A fiscal year with entries cannot be removed.

## Permissions in this feature

| Permission | Allows | Can be limited to |
| --- | --- | --- |
| See journals | Read posted journals | A company, a dimension value |
| Post journals | Post, reverse, and keep drafts. Includes seeing journals, accounts and periods | A company, a dimension value |
| Post adjustments | Also post and reverse in an adjusting period. Includes posting journals | A company, a dimension value |
| Manage posting rules | Change the dimension rules, balancing dimension and largest journal. Includes seeing accounts | A company |

## Out of scope

- Trial balance and ledger detail: item 6
- Posting policies, which choose accounts by themselves: item 8. Rules by type of document come with them
- Open items: item 9. Lines on receivable and payable accounts came with [account types](../account-types/requirements.md)
- Exchange rates and revaluation: item 18. The user types both amounts
- Recurring journals, and accruals that reverse by themselves: these are period-end runs, items 14 and 18. Until then, copy a journal
- Approval of journals before posting, built later as [approvals](../approvals/requirements.md), and attachments
- Closing a year: item 20

## Open questions

The owner confirmed all three defaults on 30 December 2026.

| Question | Default if nobody answers |
| --- | --- |
| Must a second person approve a journal? | No. Someone can save a draft for a colleague to post. A client can switch [approvals](../approvals/requirements.md) on since then |
| May a reversal have an earlier date than its journal? | No |
| May the balancing dimension change after the first posting? | Yes, and it is recorded. Earlier batches keep their lines, so a balance sheet for the new dimension is complete only from the change |
