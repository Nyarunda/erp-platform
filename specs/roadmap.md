# Roadmap

Work from top to bottom. Each item becomes a feature in `specs/features/<slug>/` before any code is written.

## Done

| Item | Left to check |
| --- | --- |
| Finance and reporting design, revision 2 | Owner's review of the recommended decisions |
| Application stack: Go, Vue and Tailwind CSS | Libraries are proven in item 1 |

## Next, in order

| No. | Feature | Why now | Done when |
| --- | --- | --- | --- |
| 1 | Project foundation | Proves the chosen libraries before anything depends on them | The Go server and a Vue page start, tests run on every pull request, and one ledger table works from Go with row security, shared connections and exact decimal amounts |
| 2 | Tenants, companies, sign-in and access | Everything belongs to a tenant, and Go has no ready-made accounts or permissions | Users sign in with a second factor, roles limit what they can do, and a user of one tenant cannot see another's data, shown by tests |
| 3 | Accounts, categories and dimensions | Posting needs them | A finance administrator sets up accounts and a branch tree on screen |
| 4 | Fiscal years and periods | Posting checks the period | Years open from any month, and periods close in order |
| 5 | Posting service and journals | The heart of the system | A journal posts, reverses and refuses every invalid case in the design |
| 6 | Trial balance and ledger detail | First proof of the ledger on screen | Any balance opens its ledger lines |
| 7 | Report engine and common statements | The main improvement over other products; written new in Go | Balance sheet, income statement, cash flow and changes in equity run from setup |
| 8 | Posting policies | Industry apps need automatic accounts | A finance administrator changes an account rule without code |
| 9 | Parties, open items and aged balances | Money owed and due | Aged balances equal the control account on any date |
| 10 | Year end and issued reports | Completes the accounting cycle | A year closes, reopens with a reason, and issued reports stay unchanged |
| 11 | Budgets | Planned against actual | One report shows actual, budget, variance and last year |
| 12 | Tax and bank matching | Needed before a client goes live | A tax return and a bank reconciliation agree with the ledger |
| 13 | First industry app: SACCO loans and deposits | Proves that the core needs no change | A loan is paid out and repaid with no change to the posting service |

## Later

- Insurance, schools and property apps with their report packs
- Group consolidation with eliminations and minority shares
- Currency revaluation
- IFRS 18 and country statement layouts
- Scheduled reports by email
- Client-server installer

## Owner decisions

| Decision | Recommendation | Needed before |
| --- | --- | --- |
| Tenant isolation | Shared tables with row security | Item 2 |
| First industry app | SACCO | Item 13 |
| Countries and accounting standard | General layout first, then the first client's | Item 12 |
