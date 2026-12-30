# Changelog

Newest first. One entry for each merged change: what changed for users, then what to do after deploying.

## 30 December 2026

- Accounts, account categories and dimensions can be set up on screen, each in a tree. A role can be limited to one branch, region or other dimension value. See the [user guide](docs/user-guide.md). After deploying: run `erp migrate`, then give the new permissions to the roles that need them. Administrators have them already.
- Organisations, companies, users and roles. Users sign in with a password and a code from their phone, and see only the companies that their roles allow. Each client's data is kept apart by the database. The first page now needs sign-in, and system status moved to `/status`. See the [user guide](docs/user-guide.md). After deploying: set `ERP_SECRET_KEY` (make it with `erp new-key`), run `erp migrate`, then create an organisation with `erp create-tenant`.
- The project foundation runs: one program with the server, a first page that shows system status, and database migrations. Tests and security checks run on every pull request. There is no live system yet, so nothing to deploy. To try it, see [docs/running.md](docs/running.md).
- Checked 42 finance processes against Business Central and ERPNext, and designed the ones that were missing: tax returns, withholding, bank matching, revaluation, deferrals, collections, opening balances and more. Nothing to deploy.
- The first release is now the core ERP: finance, items, inventory, procurement, fixed assets, payables, receivables and budgets. Industry apps come later, chosen by client. Nothing to deploy.
- The application stack is now Go, Vue and Tailwind CSS, replacing the proposed Python, Django and React. Nothing to deploy.
- First project documents: brief, technical design, roadmap, working rules and the finance design. Nothing to deploy.
