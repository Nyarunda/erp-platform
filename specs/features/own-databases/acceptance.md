# Own databases: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | An empty system | Two organisations are created | Each has its own database with its own rows only. The server's role cannot create one, and one database refuses a second organisation | `TestTenantsAreSeparate`, `TestCreateTenant`, user script 1 |
| 2 | Two organisations | One uses the other's numbers, or its session or link is moved to the other | Nothing is found | `TestTenantsAreSeparate` |
| 3 | A connection to the wrong client's database | A tenant reads every table | It sees no rows | `TestTenantsAreSeparate` |
| 4 | Creating an organisation stops halfway | Someone tries to use it, and then it is created again | It cannot be used until the second try has finished | `TestUnfinishedClientIsClosedAndCanStartAgain` |
| 5 | One client is behind the program and another's database is missing | Users arrive, and an update runs | Those two are kept out and named in the error. The healthy client works and is updated | `TestOneBrokenClientDoesNotStopOthers` |
| 6 | A client that is behind | Its user signs in | They read that the system is being updated | `TestClientBehindIsTold` |
| 7 | A repaired database | Users come back | It works without restarting the server | `TestOneBrokenClientDoesNotStopOthers` |
| 8 | The directory leads to another client's database | Its user arrives | The server refuses to open it | `TestWrongDatabaseIsRefused` |
| 9 | 12 clients and 1,200 requests at once | They all arrive together | Nobody reads another client's data, and there are at most 80 connections | `TestManyClientsAtOnce` |
| 10 | A backup of one client | It is restored while the server runs | The client has the old data, and the others are not touched | [Backup guide](../../../docs/backup.md), tried by hand on PostgreSQL 16; user script 2 |
