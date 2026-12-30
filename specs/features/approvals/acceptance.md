# Approvals: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | No flow | A journal is posted or sent | It needs no approval | `TestJournalNeedsApproval`, user script 1 |
| 2 | Flows with conditions and an order | Documents of different amounts, branches and senders are sent | The first active flow that fits counts, and steps that do not fit are left out | `TestTheFirstFlowThatFitsCounts`, `approvals.test.ts`, user script 1 |
| 3 | A flow that cannot work, such as a step for two with one approver | It is saved | It is refused and the step is named | `TestWrongFlowsAreRefused` |
| 4 | A request with several steps | The approvers answer | Each step waits for the one before, everyone is told in time, and every answer is kept | `TestApprovalFromStartToFinish`, user script 2 |
| 5 | A limit by amount | A journal of several lines reaches it in total | It needs approval, and the approver sees the real total | `TestAmountLimitUsesTheJournalTotal` |
| 6 | A rule for a branch, and a default branch | A line leaves the branch empty | The default counts, so the journal needs approval | `TestDefaultValueCountsForApproval` |
| 7 | A journal that waits or is approved | It is changed, removed, or posted with other lines | While it waits, it is refused. After approval, it must be sent again | `TestJournalNeedsApproval`, `TestChangedDocumentIsSentAgain`, user script 2 |
| 8 | An approved journal | It is posted twice at the same moment | It is posted once and the request is finished | `TestJournalNeedsApproval`, `TestDraftPostsOnce` |
| 9 | The sender, or someone who prepared the document | They try to approve it | It is refused, also through a substitute | `TestNobodyApprovesTheirOwn` |
| 10 | Roles, limited roles and managers as approvers | A document is sent | Only holders whose access covers every line, or the right manager, can answer | `TestRolesAndManagers` |
| 11 | Several people answer at once | Their answers arrive | Each counts once, and the step ends once | `TestAnswersAtOnce` |
| 12 | An approver who is away | The substitute answers | It counts for the absent user, once, and only on those days | `TestSubstitutes`, `TestSubstituteOfASubstitute`, user script 3 |
| 13 | An approver who passes one request on | The colleague answers | It counts for the approver, and other requests stay where they are | `TestPassingOnOneRequest`, `approvals.test.ts`, user script 3 |
| 14 | A request that nobody answers | The days pass | Its approvers are reminded, a later approver joins, and each reminder is sent once | `TestReminders` |
| 15 | A request that nobody can answer | Someone who manages approvals adds an approver | The new approver is told and can answer | `TestStuckRequests` |
| 16 | Users with and without a part in a request | They open it | Only those with a part, or with **See all approvals** in its company, see it | `TestWhoSeesApprovals` |
| 17 | The server's database role | It tries to change what was sent or answered | The database refuses | `TestSentAndAnsweredNeverChange` |
| 18 | An open page that only looks for notifications | 30 minutes pass | The user is signed out | `TestAutomaticRequestsDoNotKeepASessionAlive` |
| 19 | A batch of drafts | **Send for approval**, then many requests are approved at once | Each is one request in the progress window, and drafts that need no approval are left alone | `approvals.test.ts`, user script 4 |
| 20 | Every new address | It is called without a session or permission | It is refused | `TestEveryAddressChecksAccess`, `TestPersonalAddressesNeedASession` |
