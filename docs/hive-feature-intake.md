# Feedback feature requests in the Hive inbox

Feedback needs an intake confirmation for the exact item that Hive stored.
Carry a stable Feedback request ID, the configured product ID and display
name, title, and description. Show Other as a product in the item and keep
the request text as user-provided content for the reviewer.

## Intake evidence

Hive's mail relay can store Markdown in the inbox. The Hive recent-mail log
distinguishes accepted mail, mail awaiting approval, and rejected mail. SMTP
acceptance alone cannot establish that the item is in the inbox. The relay
endpoint authenticates the hub relay and the Inbox upload endpoint requires
a verified owner or read-write dashboard session. An authenticated single
Markdown upload reports HTTP 201 with one successful result, including
`source` and `item_id`. A retry can allocate another item, so preserve the
Feedback request ID for reconciliation before retrying an uncertain result.

The Hive inbox owner needs to choose either a proven machine sender with an
accepted-item confirmation path or a service integration scoped to storing
and confirming an inbox item. The dashboard's owner-equivalent API token and
personal dashboard sessions are unsuitable for Feedback's service credential.

## Reviewer handoff

In the Hive Inbox, an authorized reviewer explicitly selects the item and
uses the RFC action, which calls `POST /api/inbox/route` with the item source,
item ID, and `destination: "spek_rfc"`. HTTP 202 confirms that Hive queued the
route. Check the route state separately for confirmation that Hive handed the
item to Spektacular. The deployed Inbox role policy controls who can route an
item. Keep any automatic routing rules from matching these submissions.

## Deployment verification

1. With the approved machine identity, submit a synthetic Other request.
   Capture the Feedback request ID, accepted-item receipt and Hive item ID.
2. Confirm the Inbox shows Other, the exact synthetic title and description,
   and the request ID. Verify that a rejected or pending intake does not
   count as delivered. Retry an uncertain submission only after reconciling
   the request ID against the inbox.
3. Confirm that the intake identity and a read-only reviewer cannot route
   the item to Spektacular. Use an authorized reviewer to start the route.
   Verify that the Spektacular draft starts with the same product and request.
4. Record the non-secret receipt form, Inbox role and route result on #17.
   Keep Feedback delivery disabled until the owner confirms the contract.

## Source references

- [Hive email intake and recent-mail responses](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/docs/api-reference/knowledge.md)
- [Single-file upload responses](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_inbox_uploads.go)
- [Inbox route and permissions](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_inbox.go) and [Spektacular destination](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/inbox/spek.go)
