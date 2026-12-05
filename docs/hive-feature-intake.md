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

## Temporary credential exception

Joey approved using the existing Hive dashboard token as
`FEEDBACK_HIVE_INTAKE_TOKEN` for #17 and #19. The token has owner-equivalent
access, so exposure from Feedback could grant access beyond inbox uploads,
including inbox routing. Joey accepted that risk for this rollout. Store the
token in the Feedback Kubernetes Secret and replace it with a scoped
inbox-intake token when one becomes available. [Decision on #17](https://github.com/NerdsWhoFish/feedback/issues/17#issuecomment-7440651227)

Feedback keeps its existing client and sends uploads to
`POST https://hive.nerdswhofish.com/api/inbox/uploads`. The scoped token can
replace the dashboard token without a client change.

## Reviewer handoff

In the Hive Inbox, an authorized reviewer explicitly selects the item and
uses the RFC action, which calls `POST /api/inbox/route` with the item source,
item ID, and `destination: "spek_rfc"`. HTTP 202 confirms that Hive queued the
route. Check the route state separately for confirmation that Hive handed the
item to Spektacular. The deployed Inbox role policy controls who can route an
item. Keep any automatic routing rules from matching these submissions.

## Deployment verification

1. After the operator merges the delivery flags and the Feedback pod restarts,
   submit a synthetic Other request using the configured intake credential.
   Capture the Feedback request ID, accepted-item receipt and Hive item ID.
2. Confirm the Inbox shows Other, the exact synthetic title and description,
   and the request ID. Verify that a rejected or pending intake does not
   count as delivered. Retry an uncertain submission only after reconciling
   the request ID against the inbox.
3. Confirm that a read-only reviewer cannot route the item to Spektacular.
   Use an authorized reviewer to explicitly start the route and verify that
   the Spektacular draft starts with the same product and request. When the
   scoped intake token replaces the dashboard token, verify that the scoped
   token cannot route the item.
4. Record the non-secret receipt form, Inbox role and route result on #17.

## Source references

- [Hive email intake and recent-mail responses](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/docs/api-reference/knowledge.md)
- [Single-file upload responses](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_inbox_uploads.go)
- [Inbox route and permissions](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_inbox.go) and [Spektacular destination](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/inbox/spek.go)
