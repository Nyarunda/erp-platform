# Handover note

For whoever continues this project, a person or a coding agent, with no memory of what came before. As of 30 December 2026. Update it with every feature.

## Where it stands

- **Built and on `main`:** roadmap items 1 to 8, and what the owner added along the way: a database for each client, journal templates and batches, dimension order and combinations, approvals with substitutes and notifications, Excel lines and vouchers, and customers, suppliers and bank accounts. The [roadmap](../specs/roadmap.md#done) lists them all.
- **Next:** item 9, invoices and open items. Nobody has started it.
- **No client uses the system yet.** There is no live server and no real data. What must come first is in the [roadmap](../specs/roadmap.md#before-the-first-real-client-goes-live).
- **Waiting for the owner:** the [open decisions](../specs/roadmap.md#still-open), and trying the user scripts. Neither stops item 9.

## Start here

1. Read [AGENTS.md](../AGENTS.md). It wins over habit and general standards.
2. Read the [brief](../specs/brief.md), the [technical design](../specs/tech-design.md) and the [roadmap](../specs/roadmap.md).
3. Follow [running.md](running.md) until the program runs and all tests pass, before you change anything. If they do not pass on a fresh `main`, say so first.
4. Read one finished feature from spec to test. [Trial balance and ledger](../specs/features/trial-balance-and-ledger/requirements.md) shows the pattern: its `ledger.go` in `internal/finance` and `internal/server`, and its two pages.
5. Read the designs for your item. [AGENTS.md](../AGENTS.md#read-before-you-start) says which belong to it. For reports, these are [report definitions](finance/design.md#report-definitions), [reporting requirements](finance/design.md#reporting-requirements) and the [report cases](finance/report-cases.md).

## How a feature goes

The [feature loop](../AGENTS.md#feature-loop) has the rules. In practice:

1. Start a branch `feature/<slug>` from the latest `main`.
2. Write the short spec: requirements, plan and acceptance. Give each open question a default.
3. Build in small slices, with tests in each. Rules about money go in the database and are tested there.
4. Run everything, then use the feature in a real browser. This has found mistakes that no test did.
5. Update the guide, changelog, roadmap and this note, and write the user scripts.
6. Open a pull request in plain language. The owner merges.

## Good to know

- **Migrations:** 00014 is the last. Item 9 starts at 00015. Never edit one that is on `main`. Try it down and up again.
- **SQL and Go:** after changing SQL, generate the code again. A check on every pull request fails when it is old.
- **Build the pages before the program.** The program holds the pages inside it, so an old build shows old pages.
- **A new address** fails the tests until it is in the lists of `internal/server/access_test.go`. That is on purpose.
- **A new permission** needs its place in `internal/access/access.go`, its words in `web/src/permissions.ts`, and its name in `web/src/testing.ts`.
- **Limited users:** a role can cover one branch only. `Reach` in `internal/access` says what the user may see. `ReadTrialBalance` shows how to use it.
- **Trying it in a browser:** follow [running.md](running.md). Sign-in needs a 6-digit code. A script can calculate it from the secret that the set-up page shows, as a normal authenticator app does.
- **Statements:** a new kind of amount, such as budget, goes in `ReadStatement` and in `measures`. A [definition](../specs/features/report-engine/plan.md#how-it-works) is one JSON document for each version. To change a standard statement, add a version in a new migration.
- **A new category or account** can make a client's own statement incomplete. That is on purpose: it names the account and shows no figures.
- **A slow query after five fast ones:** PostgreSQL makes one plan for all questions from the sixth time on. `TuneForStatement` switches that off for statements. Measure a large query more than five times on one connection.
- **Dimension sets:** a ledger line points to one set of values, not to each value. Filters turn the chosen values into a list of sets first.
- **Words on screen** differ from words in the code: organisation is `tenant`, and customer, supplier or bank account is `sub_account`. Pages and the user guide never say tenant or sub-account.
- **Account types:** the posting service knows none. Add one with `RegisterSubType` in `internal/finance/subaccounts.go`. `TestAnotherType` shows how. A ledger account with a group takes only lines that name one of its customers, suppliers or bank accounts, and one that has other lines cannot get a group.
- **Invoices start from `BuildDocument`** in `internal/finance/preview.go`. It chooses the accounts and tax of a document and returns the lines that `post_batch` reads. **Try the rules** already uses it, so what users tried is what posts.
- **Tax is checked twice.** Go calculates it in `taxsplit.go`, and `write_taxes` in the database refuses a tax that does not fit the code, the rate of the day or the ledger line. A rate or kind that is used is protected by a key.
- **Tax on a journal is included in the typed amount.** `tax_entries` holds what was taken out. That is how a copy shows the typed amount again.
- **Order of locks in a posting:** sub-accounts, then groups, then accounts, and one lock for each organisation for new dimension sets. Another order can make two postings block each other.
- **Too many connections in the tests:** a local PostgreSQL allows 100, and the full Go tests can reach that when other work uses it too. Run the failed test again alone before you look for a mistake.
- **The report prototype is not here.** It was a trial in Python. The engine in `internal/finance` was written new, and passes the same [report cases](finance/report-cases.md).
- **This repository is public.** Never add secrets, client data or files from other projects.

## Prompt to start item 9

Open the coding agent in this folder and paste this:

```text
You are taking over this ERP project. Everything you need is in this repository. You have no earlier context, so read before you change anything.

1. Read AGENTS.md, docs/handover.md, specs/brief.md, specs/tech-design.md and specs/roadmap.md, in that order. AGENTS.md holds the rules, and they win over your usual habits.
2. Update main, follow docs/running.md, and run every test. Tell me the result. If something fails before you change anything, stop and show me.
3. Then do roadmap item 9, invoices and open items. First read docs/finance/design.md, the parts of docs/finance/processes.md on invoices, credit notes, tax and matching, the payables and receivables parts of docs/core/design.md, and what the roadmap says that earlier features changed for item 9. Read the finished feature in specs/features/posting-policies as an example.
4. Start the branch feature/invoices from main. Write requirements.md, plan.md, acceptance.md and user-tests.json in specs/features/invoices, copied from the template. No code before the spec. Show me a summary in plain words, with any question that would change the goal. Use a sensible default for the rest, write it in the spec, and carry on.
5. Build it in small slices with tests in each. Your first migration is 00015. Country tax rules are setup, never code. Split it into two or three pull requests if it gets large, each working by itself.
6. When all tests pass, start the program and go through the whole feature in a real browser, also at phone width and in dark mode. If you cannot use a browser, say so and give me the steps to try.
7. Update the user guide, changelog, roadmap and handover note. Then open a pull request in plain language: what changes for users, what you checked, what you could not check, and what to do after deploying.

Never push to main, never merge, never edit a migration that is on main, never weaken or skip a test, and never write to the ledger except through post_batch and reverse_batch. Do only item 9. I merge.
```

For a later item, change the number, the branch, the folder and the documents to read. [AGENTS.md](../AGENTS.md#read-before-you-start) says which design belongs to which area.
