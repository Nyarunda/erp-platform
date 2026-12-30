# Tenants and access: requirements

Roadmap item 2: tenants, companies, sign-in and access.

## Why

Every later record belongs to a client and a company, and every later screen needs to know who is asking. Clients include financial institutions, so a stolen password alone must not open an account, and one client must never see another's data.

On screen a tenant is called an **organisation**, because property clients use "tenant" for something else.

## What

### Organisations and companies

1. An organisation has a short code, a name, and one or more companies. Each company has a code, a name and a currency.
2. We create an organisation with a command on the server, not on a web page. It prints a one-time link for the first administrator.
3. A user belongs to one organisation. A person who works for two has two accounts.

### Sign-in

4. Every user signs in with organisation code, email, password and a 6-digit code from an authenticator app. The second factor is required for everyone, not only finance and administrators.
5. A wrong organisation, email, password or code gives the same message, so nobody can learn which accounts exist.
6. Five wrong tries on an account stop sign-in to it for 15 minutes. Wrong tries from one network address are also limited.
7. A 6-digit code works once.
8. A session ends after 30 minutes without use, after 12 hours in any case, and at once when the user signs out, is switched off or has their sign-in reset.
9. A new user gets a one-time link, valid for 72 hours, to choose a password and connect an authenticator app. The administrator copies the link and gives it to the user.
10. A password has at least 12 characters, with no rule about capitals or symbols. Common passwords, and ones made from the user's email or organisation, are refused.
11. An administrator resets a lost password or phone with a new link. If the only administrator is locked out, a command on the server makes the link.

### Access

12. A role is a named list of permissions. Organisations make their own roles. **Administrator** has every permission and cannot be changed. **Auditor**, which can see activity, is ready to use and can be changed.
13. A user gets each role for all companies or for one company, and sees only those companies.
14. The server checks the permission on every request. The pages also hide what a user cannot do, but that is only for convenience.
15. Nobody can change their own access, or give or manage access that is greater than their own. This also means an organisation always keeps an administrator.
16. Sign-ins and changes to users, roles and companies are recorded. The records cannot be changed by the server, and each is also written to the server log, so that a copy can be kept outside the database.

## Permissions in this feature

| Permission | Allows |
| --- | --- |
| Manage companies | Add and change companies |
| Manage users | Add users, set their roles, switch them off, reset their sign-in |
| Manage roles | Add, change and remove roles |
| See activity | Read the activity records |

All four apply to the whole organisation, so a role that holds one is given for all companies. Later features add permissions that can be limited to one company.

## Out of scope

- Limits by branch or other dimension values: item 3 creates them and adds the limit
- Sending email, single sign-on, passkeys and recovery codes
- A screen for our own staff to manage organisations
- Suspending or deleting an organisation
- Limits on posting, payments and exports: they come with those features
- HTTPS setup and hosting: the installer feature

## Decided

The owner first chose shared tables, and later on 30 December 2026 an own database for each client. [Own databases](../own-databases/requirements.md) replaces the shared tables. Everything else here still holds.

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Must every user have a second factor? | Yes |
| How do users get their link without email? | The administrator copies it and sends it in their own way |
| Are the times right: 30 minutes, 12 hours, 72 hours, 15 minutes? | Yes. They are fixed for all organisations for now |
