# Feedback bug review in Hive

This contract covers Feedback-created GitHub issues. Product IDs and repository
destinations come from the Feedback catalog. Other resolves to
`NerdsWhoFish/services`.

## Gate from issue creation

Use the existing Hive `decision-needed` gate as the pending label. Label
inventory on 2026-12-05 shows the default name on every default catalog
destination, including Services. Confirm that any destinations added later
also have the label. The inspected Hive revision treats the label as a hold
in both issue enumeration and the live claim check. The Dashboard Release
action recognizes it as a hold and records the reviewer who releases it.

Submit the pending label in the original GitHub issue creation request.
Check the GitHub App installation's issue-write grant for each repository and
verify that the creation response includes the pending label. GitHub can
ignore labels for an underprivileged caller. Adding the label in a second
request creates a pickup window. Keep the writer disabled until the
installation and the deployed Hive behavior have passed the checks below.

| Reviewer decision | Action in Hive | Evidence |
| --- | --- | --- |
| Pending | Leave the issue held | Initial GitHub response includes the gate. Hive excludes the issue from normal pickup. |
| Approve | Release the hold from the issue row | Dashboard and GitHub history show who released it. Normal pickup can select an otherwise eligible issue. |
| Deny | Close as won't fix from the issue row while leaving the gate applied | The issue is closed, the decision appears in history and the issue stays ineligible. |

Hive checks release and close permissions against the verified owner or
repository permissions. Keep direct repository label changes and delegated
decision permissions within the same reviewer boundary. Check automation
that might otherwise remove or reinterpret the gate before public rollout.

## Deployment verification

The Hive operator and GitHub App owner run this in a disposable repository
watched by the same Hive configuration as production. Confirm each configured
installation destination, including the Services mapping for Other.

1. Create three synthetic reports using the intended Feedback App identity,
   with the gate included in each create request. Verify the response and the
   GitHub timeline show the gate at creation.
2. Observe the usual Hive pickup cycle with all three pending. Verify each is
   skipped and check the live claim gate for the same result.
3. From a non-reviewer session, attempt both Release and Close as won't fix.
   Verify both are refused and the GitHub state and timeline are unchanged.
4. From a reviewer session, release one report and close another without
   releasing it. Verify both decisions appear in Hive and the next normal
   pickup selects only the released report. Keep the third report pending
   throughout as a control.
5. Record the deployed Hive version, repository and non-secret report
   references, the App grant, reviewer role and the pickup results on #16.
   Enable the Feedback bug writer only after this evidence is available.

## Source references

- [Hive gate label and configuration](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/github/hive_gate_labels.go)
- [Normal issue enumeration](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/github/client.go) and [live claim gate](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/github/issue_claim_gate.go)
- [Dashboard release permission and audit](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_repo_hold.go) and [close decision](https://github.com/hivecommons/hive/blob/853d56ea6c1a78c95286882f186dcf4437e8b590/src/pkg/dashboard/api_repo_item_decision.go)
