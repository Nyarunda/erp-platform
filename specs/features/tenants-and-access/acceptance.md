# Tenants and access: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | An empty system | An organisation is created on the server | It has an administrator with a one-time link; the server's own database role cannot do this | `TestServerRoleCannotCreateTenants`, user script 1 |
| 2 | A set-up link | The user chooses a password and connects an app | They are signed in, and the link stops working. Weak passwords, wrong codes and old links are refused | `TestSetupLink`, `access.test.ts`, user script 1 |
| 3 | A user with a password and an app | They sign in with all four details | A session starts | `TestSignIn`, `TestCodesFollowTheStandard`, user script 2 |
| 4 | A wrong organisation, email, password or code | Someone tries to sign in | The answer is the same each time | `TestWrongDetailsGiveOneAnswer` |
| 5 | A code that was used | It is used again | It is refused | `TestCodeWorksOnce` |
| 6 | Twelve wrong tries at the same moment | They reach the server | Only five are checked, then sign-in pauses for 15 minutes | `TestWrongTriesPauseSignIn` |
| 7 | Many wrong tries from one network address | The limit is reached | More tries are refused; right details never count | `TestAddressLimit`, `TestAddressLimitCounts` |
| 8 | A session | 30 minutes without use, 12 hours, sign-out, switch-off or reset | It ends | `TestSessionsEnd`, `TestSwitchedOffUserIsStopped`, `TestResetEndsTheOldSignIn` |
| 9 | A copy of the database | Someone reads it | Passwords, sessions and authenticator secrets cannot be read or moved to another user | `TestStoredSecretsAreProtected` |
| 10 | Every address of the API | It is called without a session, with a forged one, and without the permission | It is refused, and a new address that is not on the list fails the test | `TestEveryAddressChecksAccess`, `TestEveryAddressIsListed` |
| 11 | A user with a role for one company | They sign in | They see that company only, and only the pages they may use | `TestRolesLimitUsers`, `access.test.ts`, user script 3 |
| 12 | A user who manages users or roles | They try to give or manage more access than their own, or change themselves | It is refused | `TestNobodyGivesMoreThanTheyHave` |
| 13 | Two administrators | Each switches the other off at the same time | One succeeds, so one administrator remains | `TestAnAdministratorAlwaysRemains` |
| 14 | Two organisations with rows in every table | One reads, changes, adds or refers to the other's rows, or moves its session there | Nothing is seen or changed | `TestTenantsAreSeparate`, `TestEveryTableHasTenantSecurity` |
| 15 | Sign-ins and access changes | They happen | They are recorded, and the server cannot change the records | `TestActivityIsRecordedAndFixed`, user script 4 |
| 16 | Another website | It sends a request with the user's cookie | It is refused | `TestOtherWebsitesAreRefused` |
