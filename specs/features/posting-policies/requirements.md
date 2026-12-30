# Account rules and tax codes: requirements

Roadmap item 8. Builds on [account types](../account-types/requirements.md), [dimension rules](../posting-and-journals/requirements.md#dimension-rules-and-the-balancing-dimension) and the [tax design](../../../docs/finance/processes.md#tax). The design calls the account rules posting policies.

## Why

Someone who enters an invoice should not need to know which income account or tax account it uses. Finance decides that once. Invoices come next (item 9) and need these rules. Tax can be used now already, on journals.

## What

### Tax codes

1. A company has tax codes, such as VAT16. A code has a kind, the accounts for tax on sales and on purchases, and rates with a start date.

   | Kind | On a sale | On a purchase |
   | --- | --- | --- |
   | Taxed, also at 0% | Tax on sales | Tax on purchases |
   | Exempt | No tax, but the amount is recorded for the return | The same |
   | Reverse charge | Not possible | Both, so nothing is paid to the supplier |

2. A rate also says how much of the tax on purchases can be recovered. The rest joins the cost.
3. A new rate counts from its start date. It never changes what is posted. A rate that a posted document used cannot be changed or removed, and neither can the kind of its code.
4. Tax accounts are ledger accounts of the type **Tax**.
5. A company rounds tax on each line, or on the whole document.

### Which tax code

6. Customers and suppliers can be in a tax group, such as Export. Goods and services have a tax group too, such as Medicine.
7. A tax rule says which code counts for sales or purchases, for a group of customers or suppliers, a group of goods and services, both, or all. A rule can also say **No tax**.
8. A company without rules for sales has no tax on sales. When it has some and none fits, the document is refused. Nothing is guessed. The same goes for purchases.

### Which account

9. An account rule names the account for income or for cost. It can be limited to a kind of document, a group of customers or suppliers, a category of goods and services, and a dimension value with everything inside it.
10. The control account of a customer or supplier still comes from its group, and tax accounts from the tax code. No rule chooses them a second time.
11. Categories of goods and services are a list for the whole organisation, each with its usual tax group.

### Which rule wins

12. The rule with the most conditions. Then the higher priority. Then, for two values of one dimension, the one deeper in the tree.
13. A tie is refused when it is saved, and the message names the other rule. Two rules tie when one document can fit both and nothing above decides. Moving a dimension value never makes a tie: of two values that fit one line, the deeper one wins wherever they stand.
14. **Try the rules** shows what a document would post: every line, its account, and the rule that chose it. It posts nothing.

### Tax on journals

15. A journal line on a G/L account can have a tax code, for a sale or a purchase. The amount on the line then **includes** the tax, so debits still equal credits as typed. Posting splits it into the net amount and the tax.
16. The posted journal shows the code, the rate and the amount with tax. A tax line has the note and dimension values of its line, except values that the tax account does not take.
17. Drafts, templates, batches, copies, reversals and approvals keep the tax. A draft uses the rate of its date when it is posted. If the tax changed after an approval, the journal needs approval again.
18. Every tax amount is recorded with its code, rate, base and tax date, in the same transaction as the ledger. The database refuses a tax record that does not equal its ledger line. A reversal records the opposite.

### Dimension rules by document

19. A dimension rule can count for one kind of document only, such as journals. On the same account or group it wins over a rule for all documents.

### Access

20. **Manage finance setup** changes all of this. The lists that companies share need it for all companies. Everyone who may see accounts can read it. Changes are recorded.

## Out of scope

- Invoices and credit notes themselves (item 9). The four kinds are known here, so their rules can be set and tried
- Choosing another code or tax amount on an invoice line (item 9)
- Withholding tax (item 10), the tax return and the tax date of late documents (item 17), and tax due when cash is paid, which waits until a country needs it
- Tax on a line in another currency (item 18)
- Tax codes in lines loaded from Excel. Choose them on the page after loading
- Rules for stock, assets and other line roles. Their items add them

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Should tax codes for Kenya be ready in a new company? | No. Finance adds them on screen, and the guide shows VAT as an example. A country pack can come later |
| Does an amount on a journal line include tax? | Yes, so the journal balances as typed |
| Round tax by line or by document? | By line, until the company changes it |
| Should the most specific rule win over a higher priority? | Yes, as the finance design says |
