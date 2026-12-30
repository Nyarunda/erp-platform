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
- **Sign out** is the button next to your name, at the bottom of the menu.

## Companies

Open **Companies** and press **Add company**. Each company keeps its own books in its own currency.

## Categories

Open **Categories** and press **Add category**. Categories group accounts for reports, and all your companies share them.

- **Kind** is asset, liability, equity, income or expense. Everything inside a category has the same kind.
- **Cash flow statement** and **IFRS 18 class** tell the later reports where the category belongs. You can set them later.

## Accounts

Each company has its own accounts. Add at least one category first.

1. Open **Accounts** and choose the company.
2. Press **Add account**. Type the code and name, and choose the category.
3. Select **Group** for a heading that only holds other accounts. For any other account, choose the **Type**, such as bank or receivable.
4. Choose the group it belongs to under **Inside**, then press **Save**.

To move an account, press **Change** and choose another group. To stop using one, clear **Can be used**. **Remove** works only while nothing uses the account. A **control account**, such as receivables, will be posted to by its own module only.

## Dimensions

A dimension is what you compare results by, such as branch, product or fund.

1. Open **Dimensions**, press **Add dimension** and choose the companies that use it.
2. Press **Add value** for each entry. Select **Group** for one that holds others, such as a region.

Do not add single customers, members or students. They get their own records later. Moving a value to another group also changes which users can see it.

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

## Roles

A role is a list of what its users may do. **Administrator** can do everything and cannot be changed. **Auditor** can see activity. For finance staff, make a role with **Manage accounts**, **Manage categories and dimensions** and **Manage fiscal years and periods**. Give **Reopen closed periods** only to those who may change a month that is already reported. Press **Add role** to make your own. A change to a role works at once for everyone who has it.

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

**Activity** shows sign-ins and changes to users, roles, companies, accounts, categories, dimensions, fiscal years and periods. Nobody can change these records.
