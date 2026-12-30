# User guide

## Sign in

You need your organisation code, your email, your password and the 6-digit code from the authenticator app on your phone.

- **First time:** open the set-up link from your administrator. Choose a password of at least 12 characters, scan the QR code with an authenticator app, type the code and press **Finish and sign in**. The link works once, for 72 hours.
- **Wrong details:** the message does not say which one is wrong. After 5 wrong tries, wait 15 minutes. Each 6-digit code works once, so wait for a new one.
- **Lost password or phone:** ask your administrator for a new link.
- You are signed out after 30 minutes without use, and after 12 hours in any case.

## Find your way

- The **menu** is at the side and shows the pages you may open. The button at the left of the top bar puts it away or brings it back. On a phone, that button opens the menu.
- The button at the right of the top bar changes the **colours**: automatic, light or dark. Automatic follows your computer or phone.
- The **bell** shows how many notifications you have not read. Press it to see them, and press one to open what it is about.
- **Sign out** is the button next to your name, at the bottom of the menu.
- When something is saved, a short message appears at the bottom right. It goes away by itself. Long work shows a window with a count and a percentage.

## Companies

Open **Companies** and press **Add company**. Each company keeps its own books in its own currency.

## Categories

Open **Categories** and press **Add category**. Categories group accounts for reports, and all your companies share them.

- **Kind** is asset, liability, equity, income or expense. Everything inside a category has the same kind.
- **Cash flow statement** says which part of the cash flow the category belongs to. Assets, liabilities and equity need it, or the cash flow cannot run. Income and costs usually take **Operating**.
- Give the total depreciation of your equipment a category of its own, with **Operating**. The equipment itself takes **Investing**. The cash flow then adds depreciation back, because it moves no money.
- **IFRS 18 class** is for later statements. You can set it later.

## Accounts

Each company has its own accounts. Add at least one category first.

1. Open **Accounts** and choose the company.
2. Press **Add account**. Type the code and name, and choose the category.
3. Select **Group** for a heading that only holds other accounts. For any other account, choose the **Type**, such as bank or receivable.
4. Choose the group it belongs to under **Inside**, then press **Save**.

To move an account, press **Change** and choose another group. To stop using one, clear **Can be used**. **Remove** works only while nothing uses the account. A **control account**, such as receivables, takes a journal line only when the line names a customer or supplier. See [customers, suppliers and bank accounts](#customers-suppliers-and-bank-accounts). Accounts for stock and fixed assets wait for those parts of the system. Once something is posted to an account, its category, type and currency stay as they are.

## Dimensions

A dimension is what you compare results by, such as branch, product or fund.

1. Open **Dimensions**. With no dimensions yet, **Start with branch and activity** adds the two that most organisations use.
2. Press **Add dimension** for any other, and choose the companies that use it. There is no limit on how many you add.
3. **Column on lines** sets its place on a journal: 1 comes first. Leave it empty for a dimension that you seldom use. It then stays hidden until you press **More dimensions** on the journal, or until a line needs it.
4. Press **Add value** for each entry. Select **Group** for one that holds others, such as a region.

Do not add single customers or suppliers. They have [their own pages](#customers-suppliers-and-bank-accounts). Members and students get their own records later. Moving a value to another group also changes which users can see it.

### Combinations that are not allowed

Some values do not belong together, such as a branch and an activity that it does not have. Under **Combinations that are not allowed**, press **Add combination** and choose the two values. **Any value** stands for the whole dimension, and a group for everything in it. Nobody can then post a line that has both. It counts for all companies. What is posted already stays, and can still be reversed.

## Fiscal years and periods

A period is one month of a company's fiscal year. Its status decides who can post in it.

| Status | Who can post |
| --- | --- |
| Not open yet | Nobody |
| Open | Everyone who may post |
| Adjusting | Adjustments only, such as accruals and audit entries |
| Closed | Nobody |

1. Open **Periods**, choose the company and press **Add fiscal year**. Choose the first month, then press **Save**. Every later year follows the last one by itself.
2. Press **Open** next to the current month. All earlier months open with it.
3. When a month is finished, press **Close**. The button is only next to the earliest month that is not closed, because months close in order. Press **Set to adjusting** first if you still have adjustments to post.

To change a closed month, press **Reopen** next to the latest closed one and give a reason. The month becomes **Adjusting**. The reason stays in **Activity**.

If you chose the wrong first month, press **Remove year** and add it again. This works only for the last year, while none of its months is closed.

## Customers, suppliers and bank accounts

A journal line can name a customer, a supplier or a bank account. The line then posts to a ledger account, such as 1100 Trade debtors, and also counts in the balance of that customer.

1. Open **Finance setup** and press **Add group** under **Groups of customers, suppliers and bank accounts**. Choose what the group is for, give it a name such as Shops, and choose its ledger account. Customers need a receivable account, suppliers a payable account, and bank accounts a bank or cash account.
2. Open **Customers**, **Suppliers** or **Bank accounts**, and press **Add customer**, **Add supplier** or **Add bank account**. This needs the permission **Manage customers, suppliers and bank accounts**.
3. The list shows each balance. Press it to see the lines behind it.

From then on the ledger account of a group takes only lines that name a customer, supplier or bank account, so the two always agree. An account that already has lines of its own cannot be used for a group. Use a new ledger account, and move the balance with a journal.

For a bank account in another currency, choose a ledger account in that currency for its group.

One that has postings cannot be removed. Press **Change** and clear **Can be used on new lines** instead.

## Finance setup

Open **Finance setup** and choose the company. Everything that steers its postings is here, with links to the other setup pages. A change counts from the next posting, and is recorded.

- **Balancing dimension** makes every value of a dimension, such as every branch, balance by itself. Choose a **Clearing account** for it. Every line then needs a branch. When a journal crosses branches, the system adds the clearing lines. Once something is posted, a change needs a reason, and earlier journals keep their lines.
- **Largest journal** stops typing mistakes, such as a nil too many.
- **Refuse dates after today** stops a wrong month or year. Choose the time zone that says when a new day starts.
- **Add rule** says what lines need for a dimension. Choose one account, a group, or all accounts. The nearest rule counts.

| Rule | A line |
| --- | --- |
| Required | Must have a value |
| Default | Gets this value when it has none |
| Within | Must have this value, or one inside it. A single value is filled in for you |
| Blocked | Must not have a value |
| Optional | Has no rule here, also when a group above has one |

Rules can also count for one **Document** only, such as a journal or a sales invoice. For the same account, such a rule comes before a rule for all documents.

## Tax

Open **Finance setup** and press **Tax**. No rate is built in, so finance staff add the tax codes of their country here. Changing them needs the permission **Manage finance setup**.

1. On **Accounts**, add an account of the type **Tax** for tax on sales, and one for tax on purchases.
2. Press **Add tax code**. An example for Kenya is VAT with 16%.
3. Choose the kind and the accounts, and enter the rate with the day it starts.

| Kind | Use it for |
| --- | --- |
| Taxed | A rate, which can also be 0% |
| Exempt | What is outside the tax. It has no rate, but is still counted for the tax return |
| Reverse charge | A purchase on which you owe the tax yourself, and take it back at the same time |

**Comes back** says how much of the tax on purchases you can take back. The rest becomes part of the cost.

**When a rate changes by law**, press **Change**, then **Add rate**, and enter the new rate with its first day. Everything from that day uses it, and nothing that is posted changes. A rate that a posted document used cannot be changed or removed.

**Tax rules** say which code an invoice line gets. Start with one rule for sales and one for purchases without a group. For what is taxed in another way, press **Add tax group**, such as customers abroad or basic food. Give the group to the customer or supplier on its own page, or to a category on **Account rules**, and add a rule for the group. All companies share tax groups and categories, so changing those needs the permission for all companies.

## Account rules

These say which account the lines of an invoice or credit note post to. Invoices themselves come in the next version. You can already set up the rules and try them.

1. Open **Finance setup** and press **Account rules**.
2. Press **Add account rule**. Start with one for income and one for cost, without any condition.
3. Add the exceptions. A rule can have a document, a group of customers or suppliers, a category of goods and services, and a dimension value, such as a branch.

The rule with the most conditions that fit wins. With equally many, the highest **Priority** wins, and then the deepest dimension value. When two rules could tie, the second is refused and the message names the first. Give one of them a higher priority or another condition.

Under **Try the rules**, choose a document, a customer or supplier and some lines, and press **Show what it posts**. It shows each account and amount, and which rule chose it. Nothing is saved.

## Journals

A journal records what no other page does, such as a correction.

1. Open **Journals**, choose the company and press **New journal**.
2. Choose the date and type what it is for.
3. On each line, choose the **Type**: G/L account, Customer, Supplier or Bank account. Then type part of the account's code or name and choose it. Type a debit or a credit. For an account in another currency, also type the amount in that currency.
4. Look at **Before you post**. It says what is still missing, and whether clearing lines will be added.
5. Press **Post journal**. The journal gets its number, such as JV-00001.

| To | Do this |
| --- | --- |
| Finish later, or let a colleague post it | **Save draft**. A draft has no number and is not in the books |
| Correct a posted journal | Open it, press **Reverse** and give a reason. This posts the opposite, and the first journal stays as it is. Then post the right one |
| Post something like it again | Open it and press **Copy** |
| Print a voucher to sign | Open it and press **Print** |

### Tax on a journal line

When the company has tax codes, each line on a G/L account has the column **Tax**. Choose a code under **On purchases** or **On sales**, and type the amount with the tax included. When you post, the system takes the tax out and adds a line for it. For example, rent of 1,160.00 with 16% VAT becomes 1,000.00 of rent and 160.00 of VAT. A copy starts again from the amount you typed. Lines from Excel have no tax, so choose it on the page after loading them.

### Lines from Excel

1. In Excel, put the headings in the first row: Account, Note, Debit, Credit, and a column for each dimension, such as Branch. For lines on a customer, supplier or bank account, add Type. An empty type means G/L account. For an account in another currency, add Currency amount.
2. On **New journal**, press **Load from Excel** and choose the workbook. It must be an `.xlsx` file. Only its first sheet is read.
3. If something does not fit, nothing is loaded, and the page names each row to correct.
4. Look at the lines, then press **Save draft** or **Post journal**. Nothing is saved before that.

### Templates

A template is a journal to start from. On **New journal**, choose it under **Start from**, then check the date and amounts. To make one, fill in a journal and press **Save as template**. This needs the permission **Manage finance setup**. All templates of a company are listed on **Finance setup**.

### Batches

A batch holds the drafts that belong together, such as the rent of all shops.

1. On **Journals**, press **New batch** and type a name.
2. Press **Add journal** in the batch, fill it in and press **Save draft**. Repeat this for each journal.
3. Press **Check**. It tries every journal, saves nothing, and points out references that were used before.
4. Press **Post all**. A window shows how far it is. You can press **Stop** at any time and go on later.

Each journal is posted by itself, so colleagues can go on working. A journal with a problem stays in the batch, and the window says why. The empty batch can be used again.

### Good to know

If a posted journal already has the same reference, **Before you post** names it. You can still post. What changed after a draft was saved, such as an account that is switched off, counts when you post it.

A journal can be reversed once. In a month that is **Adjusting**, you need the permission **Post adjustments**. If your role is limited to a branch, you can post only lines of that branch and see only those lines. You can post 30 single journals in a minute.

## Approvals

Approval means that a second person agrees before a document counts. It is off until someone sets it up. Journals use it first, and later documents will follow.

### Ask for approval

1. On **New journal**, press **Send for approval**. Add a message if you like, and press **Send**. For a whole batch, press **Send for approval** in the batch.
2. While the journal waits, it cannot change. To change it, open the request and press **Withdraw**.
3. The bell tells you the result. When it is approved, open the draft and press **Post journal**, or **Post all** in the batch.

If you change an approved journal, the approval ends and you must send it again. Without an approval that it needs, a journal cannot be posted in any way.

### Answer a request

Open **Approvals**, or press the bell. Open a request to see what was sent.

| To | Do this |
| --- | --- |
| Agree | **Approve** |
| Agree to many at once | Choose them in the list and press **Approve chosen** |
| Send it back | **Reject**, and say what must change |
| Let someone else answer this one | **Pass to a colleague**, and give a reason. Your colleague then answers for you |

You cannot approve what you prepared or sent yourself. A user and the colleague who answers for them count as one person.

### When you are away

Open **Substitutes**, choose a colleague and the days, and press **Save**. On those days your colleague can answer everything that waits for you, and the records show that it was for you. Someone who manages approvals can do this for others, such as a colleague who is ill.

### Set it up

You need the permission **Manage approvals**. Open **Approval setup** and press **Add flow**.

1. Give the flow a name. Say which documents it is for: a company, an amount, a branch or other dimension value, or the role of the sender.
2. Add the steps in order. For each one, choose the approvers: users, a role, or the manager of the sender. Set managers at the bottom of the page.
3. **Remind after days** repeats the notification until someone answers. Under **joins after**, an approver is asked only when the step has waited that long, for example the director after three days.
4. Select **Only for some of these documents** for a step that is not always needed, such as one for large amounts.

The first active flow that fits a document counts, so put exceptions above the general rule. A flow without steps means that no approval is needed. A role that is limited to a branch approves only documents whose every line is in that branch.

If a request says **Nobody can answer**, open it and press **Add an approver**.

## Statements

Open **Statements** for the balance sheet, income statement, cash flow and changes in equity. Choose the statement, the company and the period.

- **Compare with** sets the other column: the period before, the same time last year, or the end of last year. A column stays empty when the company has no periods for all of its dates.
- **Split by** shows a column for each region, branch or other value. **Not set** holds the lines without one. The parts add up to the total. **Show for each part** chooses which dates the parts show.
- **Only for** limits the figures to a value. Choose more to add them. Values of one dimension add up. Values of two dimensions must both fit. Press a value under the choices to leave it out again.
- **Press any underlined figure** to see the ledger lines behind it. A total without a line under it is made from the rows above it.
- Amounts below zero are in brackets, and a dash is nil. Cents show only when an amount has them.
- **Excel** saves a workbook with real numbers, and a sheet for each part. **Print or save as PDF** opens the print window of your browser. For many columns, choose landscape there.

The marks above the figures say how sure they are:

| Mark | Meaning |
| --- | --- |
| Balances, or Adds up | Both sides of the statement are equal |
| Two sides differ | You see only a part of the books, or a journal has lines in different branches. Set a **Balancing dimension** in **Finance setup** to make every branch balance |
| No account missing | Every account is in the statement exactly once |
| Provisional | The period is not closed, so the figures can still change |

When an account is missing, the statement names it and shows no figures. Give its category what it needs, or change the setup of the statement.

The address holds everything you chose. Keep it as a bookmark to open the same view again.

### Change a statement

The four standard statements follow your account categories by themselves. To have other rows or columns, make a copy:

1. Open **Statements**, press **Set up**, and press **Copy** at the statement that is nearest to what you need.
2. Press **Change** at a row, or **Add row**. A row is an amount of accounts, a calculation or a heading. For accounts, choose categories, or every category of a kind.
3. Set the **Columns**. One can also be a calculation with others, such as `NOW - BEFORE`.
4. Press **Save draft**. The system says which accounts are missing or counted twice. Press **See the figures** to look at the draft.
5. When nothing is wrong, press **Put into use**. Everyone who may see statements then finds it in the list.

- **Calculations** use the codes of other rows, numbers, + − × ÷ and brackets, such as `(SALES - COSTS) ÷ SALES × 100`. Dividing by nil gives an empty cell.
- **Turn the sign** makes a credit positive. Use it for income, costs, liabilities and equity, so that income is above zero and costs are below.
- **Proof** is two calculations that must always be equal, such as total assets, and total liabilities and equity. It finds a total that forgets a row. Change it when you change the code of a row that it uses.
- **Do not count this row** is for a row that repeats accounts of another row, such as a cost without a payment that you add back in the cash flow.
- **Versions:** a change to a statement in use makes a new draft, and the old one stays in use until you put the draft into use. Older versions stay under **Versions**.

All companies share the setup, so a statement must fit the accounts of each of them. A statement has up to 300 rows and 12 columns.

## Trial balance

Open **Trial balance** and choose the company. It shows the opening balance, the debits and credits, and the closing balance of every account that has any. It starts with this fiscal year up to the current month.

- Choose other months under **From** and **To**. Choose a branch or another value under **Only for**.
- **Press any amount** to see the lines behind it. The browser's back button brings you back to the same months.
- A group shows the net balance of the accounts in it. The total at the bottom adds up the accounts, not the groups.
- Until a year is closed, the opening balance of income and expense accounts still includes that year's result.

For one branch, debits and credits are equal only if the branch is the **Balancing dimension** in **Finance setup**.

## Ledger

The ledger shows each line of an account, with the balance after it. **Dr** is a debit balance and **Cr** a credit balance.

1. Press an amount in the trial balance, or open **Ledger** and type part of the account's code or name. A group shows the lines of all its accounts.
2. Choose the dates and press **Show**. Leave **From** empty to start at the beginning.
3. Press a document, such as JV-00001, to open the journal. **Show the lines before** opens what makes up the opening balance.

A long ledger shows 100 lines at a time. Press **Show the next lines** for more. If your role is limited to a branch, both pages count only that branch.

## Roles

A role is a list of what its users may do. **Administrator** can do everything and cannot be changed. **Auditor** can see activity. For finance staff, make a role with **Manage accounts**, **Manage categories and dimensions** and **Manage fiscal years and periods**. Someone who enters journals needs **Post journals**. Someone who adds customers needs **Manage customers, suppliers and bank accounts**. Someone who reads balances and their lines needs **See the ledger**. For a manager who needs only the statements, **See statements** is enough. **Manage statements** changes them for all companies. Keep **Post adjustments** and **Manage finance setup** for senior staff. Give **Manage approvals** to someone who does not enter journals, because it decides who must approve them. **See all approvals** is for reading only. Give **Reopen closed periods** only to those who may change a month that is already reported. Press **Add role** to make your own. A change to a role works at once for everyone who has it.

## Users

1. Press **Add user** and type the name and email.
2. Press **Add role**, then choose the role and either **All companies** or one company.
3. To limit the role to one branch or region, choose it in the next box. The user then sees that value and everything inside it. For two branches, add the role twice.
4. Press **Save**, then **Copy link**. Send the link to the user privately, because anyone who has it can finish the set-up.

| To | Do this |
| --- | --- |
| Change someone's roles | **Change** |
| Stop someone from signing in | **Change**, clear **Can sign in**, then **Save**. They are signed out at once |
| Help someone who lost their password or phone | **Reset sign-in**, then send them the new link |

You cannot change your own access, or give more access than you have. Keep at least two administrators, so that one can help the other.

## Activity

**Activity** shows sign-ins, posted and reversed journals, approvals and rejections, substitutes, and changes to users, roles, companies, accounts, categories, dimensions, finance setup, approval setup, fiscal years and periods. Nobody can change these records.
