# Approvals: requirements

Roadmap item 5a.

## Why

Some documents need a second person before they count. Who that is differs for each client, and changes with the type of document, the amount and the branch. An approver who is away must not stop the work, and a request that nobody answers must not be forgotten.

One engine serves every document. Journals use it first. Purchase orders, payments and other documents follow without a change to the engine.

## What

### Flows

1. A **flow** says how documents of one type are approved. It is set up on screen, for all companies or for one. Without a flow, a document needs no approval. So approval is off until a client switches it on.
2. A flow can have conditions. All of them must fit:

   | Condition | Fits when |
   | --- | --- |
   | Company | The document belongs to it |
   | Amount from, and below | The amount is in this range, in the company's currency |
   | Dimension value, such as a branch | Any line has this value or one below it |
   | Sent by a role | The sender has this role in the company |

3. Flows of one type are in order. The first active one that fits counts, so exceptions go above the general rule. A flow without steps means that no approval is needed.
4. A flow has up to ten **steps**, answered one after the other. A step can have the same conditions as a flow. It is left out when they do not fit, for example the director's step below a certain amount.
5. A step names its **approvers**: users, roles, or the manager of the sender. It says how many different people must approve.
6. A role counts only for documents that its holder's own access covers. A manager who has the role for Mombasa approves documents whose every line is in Mombasa.
7. An approver can join later, for example when the step has waited three days. This passes a slow request up.
8. Changing a flow does not change requests that are already on their way.

### Sending and answering

9. A document is sent with a picture of its content, which the approvers see. Sending is refused, with the name of the step, when too few people could approve it.
10. An approver approves, or rejects with a reason. One rejection ends the request, and the sender can change the document and send it again. The sender can withdraw a request that is still waiting.
11. The sender, and anyone who prepared the document, cannot approve it. A flow can allow it for very small teams.
12. The approval counts for exactly the content that was sent. If the document changes, it must be sent again. A document that needs approval cannot be completed without it, whichever way it is tried.
13. Every answer is kept with the person, time and comment, and cannot be changed.
14. When two people answer at the same moment, both count once, and the second is told if the step was already finished. One request never waits for another.

### Substitutes

15. A user who will be away chooses a substitute and the dates. During that time the substitute can answer everything that waits for the user, including older requests. An approver can also pass one request to a colleague, with a reason. The colleague then answers for the approver, with the same rules as a substitute.
16. Someone who manages approvals can do this for another user, for example when that person is ill.
17. The records show who answered and for whom. The absent user can still answer too.
18. If the substitute is also away, their substitute is asked as well.
19. A substitute never weakens the check:
    - Nobody answers their own document through a substitute.
    - A user and their substitute count as one in a step that needs two.
    - Nobody approves two steps of a request when one of the two was for someone else.
20. When a request is stuck, someone who manages approvals can add an approver to it, with a reason.

### Notifications and reminders

21. A bell on every page shows the number of unread notifications. Approvers are told when a request reaches them. The sender is told the result.
22. When a step is finished, its notifications no longer show as unread for the others.
23. A step can remind its approvers after a number of days, and again after the same number until it is answered.
24. The server sends reminders by itself every hour, also with several servers, and each reminder once.
25. Looking for new notifications does not keep a session alive. An unused browser is still signed out after 30 minutes.

## Permissions in this feature

| Permission | Allows | Can be limited to |
| --- | --- | --- |
| See all approvals | Read every request and its answers | A company |
| Manage approvals | Change flows and managers, set substitutes for others, add an approver to a request. Includes seeing all | The whole organisation only |

Every user can answer what waits for them, follow what they sent, and set their own substitute. An approver sees the picture of the document even without permission for that part of the system.

## What email would need

Notifications stay inside the app for now. Email can be added behind the same function that writes a notification. It needs:

- a mail service or server with an account, and its password in the secret store
- a sender address, with the SPF and DKIM records that keep it out of spam
- a waiting list in the database, sent by the hourly work and tried again after a failure
- a choice for each user of what to receive by email
- the public address of the system, for links. Emails hold a link and no amounts

## Out of scope

- Approving by email or SMS
- Substitutes for one type of document only
- Steps that run side by side. A step can already ask several people at once
- Working days and public holidays. Days are calendar days
- Reminders to customers: item 19

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| May every user choose their own substitute? | Yes, and it is recorded in the activity |
| Must a reversal of a journal be approved too? | No. It needs a reason and is recorded. The owner has not answered yet |
| Is an approved journal posted by itself? | No. Someone who may post presses **Post** |
