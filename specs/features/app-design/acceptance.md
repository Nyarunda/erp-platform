# App design: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A user with some permissions | They sign in | The menu shows only their pages, in groups | `shows only what the user may do`, `groups the menu` |
| 2 | A wide screen | The user puts the menu away and opens the app again | The menu is still away | `remembers that the menu is put away`, user script 1 |
| 3 | A phone | The user opens the menu and chooses a page | The page opens and the menu closes | `closes the menu after a choice`, user script 2 |
| 4 | Any page | The user changes the colours | They change at once and stay after opening the app again | `remembers the colours`, user script 1 |
| 5 | Any page | It is opened at a width of 390 pixels | The page itself does not scroll sideways. Wide tables scroll inside their frame | User script 2 |
| 6 | The built program | A page is opened | Nothing is loaded from other sites or refused by the security policy | Looked at in a real browser, 30 December 2026 |
