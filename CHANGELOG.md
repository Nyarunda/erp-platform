# Changelog

Newest first. One entry for each merged change: what changed for users, then what to do after deploying.

## 30 December 2026

- Journals can be posted, reversed, copied and saved as drafts. A company can set rules for its dimensions, make every branch balance by itself, and set a largest journal. See the [user guide](docs/user-guide.md#journals). After deploying: run `erp migrate`, then give the new permissions to the roles that need them. Administrators have them already. Run `erp check-ledger` every night until the hosting feature does it.
- Fiscal years and monthly periods. A year starts in any month, periods close in order, and the latest closed period can be reopened with a reason. See the [user guide](docs/user-guide.md#fiscal-years-and-periods). After deploying: run `erp migrate`, then give the new permissions to the roles that need them. Administrators have them already.
- The app has a new look, with the menu at the side, light and dark colours, and pages that fit a phone. After deploying: nothing to do.
- Accounts, account categories and dimensions can be set up on screen, each in a tree. A role can be limited to one branch, region or other dimension value. See the [user guide](docs/user-guide.md). After deploying: run `erp migrate`, then give the new permissions to the roles that need them. Administrators have them already.
- Each organisation now has its own database, so one client can be backed up and restored alone. See the [backup guide](docs/backup.md). After deploying: `ERP_DATABASE_URL` and `ERP_OWNER_DATABASE_URL` now lead to the directory database, and the owner role must be allowed to create databases (`ALTER ROLE erp_owner CREATEDB`). Organisations from a trial of the earlier version are not carried over; start again with an empty database, as [docs/running.md](docs/running.md) shows.
- Organisations, companies, users and roles. Users sign in with a password and a code from their phone, and see only the companies that their roles allow. Each client's data is kept apart by the database. The first page now needs sign-in, and system status moved to `/status`. See the [user guide](docs/user-guide.md). After deploying: set `ERP_SECRET_KEY` (make it with `erp new-key`), run `erp migrate`, then create an organisation with `erp create-tenant`.
- The project foundation runs: one program with the server, a first page that shows system status, and database migrations. Tests and security checks run on every pull request. There is no live system yet, so nothing to deploy. To try it, see [docs/running.md](docs/running.md).
- Checked 42 finance processes against Business Central and ERPNext, and designed the ones that were missing: tax returns, withholding, bank matching, revaluation, deferrals, collections, opening balances and more. Nothing to deploy.
- The first release is now the core ERP: finance, items, inventory, procurement, fixed assets, payables, receivables and budgets. Industry apps come later, chosen by client. Nothing to deploy.
- The application stack is now Go, Vue and Tailwind CSS, replacing the proposed Python, Django and React. Nothing to deploy.
- First project documents: brief, technical design, roadmap, working rules and the finance design. Nothing to deploy.
