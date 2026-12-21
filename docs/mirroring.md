# Private integration and public Go releases

Gitea owns the implementation history. GitHub owns the
[`github.com/marcuoli/go-oracle-info`](https://github.com/marcuoli/go-oracle-info)
module history, annotated version tags and release pages. Their main commits
and trees can differ. Keep the permanent private checkout on I: and a
separate, disposable GitHub clone on V:. Never add a public push destination
to the private checkout, push a private branch to GitHub, or merge the two
histories. Existing private tags and historical releases stay in place.

Use [the publisher](../scripts/publish_module.ps1) from the public checkout
with PowerShell 7, Git, Python, the configured Go toolchain and authenticated
GitHub CLI. Publication requires separate authorization. The publisher never
pushes a branch, creates a private tag or calls a Gitea release API. The old
`PrivateRefs` and `PrivateRelease` actions are retired. The only Git push it
performs is one exact annotated tag to GitHub.

## Prepare two reviewed candidates

1. Track the implementation in a private issue and reviewed PR. Record the
   private head and tree, including tests, documentation and changelog.
2. Check the live public main and the previous annotated tag, its peeled
   commit and the signed Go proxy record. Resolve any drift before proceeding.
   Start the public projection in a fresh clone of
   `https://github.com/marcuoli/go-oracle-info.git` on that public baseline.
   Use exactly one local commit on a new branch. Transfer only approved
   public files and changes, with sanitized release notes, changelog and
   GitHub noreply commit metadata. Compare modes, runtime, tests, module
   manifests and other intended blobs against the private candidate.
   Review every difference, including deletions. Keep issue references,
   fixture identities, paths, account data, raw Oracle Support captures,
   review files and validation logs out of public Git.
3. Follow [the catalog refresh](release-catalog.md#refresh-before-publish).
   The version-bound review uses the **public** baseline as `history_base`.
   Preserve the published catalog history and original evidence dates. Include
   the four reviewed catalog files in the projection. Before pushing the
   public branch, run `Preview` below. It regenerates the four catalogs under
   the external evidence directory and compares their bytes with the commit.
   A preview cannot authorize a tag.
4. Obtain independent scope, parity and privacy review. Run the configured
   full checks on both exact trees for Windows and guarded Docker VMM Linux.
   Preserve required native and hosted checks. A new candidate needs updated
   evidence for every changed input. Keep the approved private evidence
   outside both checkouts.
5. Merge the private PR with a merge commit. Fast-forward the permanent
   checkout to the verified Gitea main. Push only the reviewed public feature
   branch from the public clone, open a draft GitHub PR and review it against
   the unchanged public base. After checks and approval, merge it with a merge
   commit. Fetch and fast-forward the public clone's main. Both merges must
   have their respective reviewed head as second parent and preserve its
   exact tree. The GitHub first parent must equal the projection's sole parent
   and the catalog history base. Stop on drift or conflict edits.

## Evidence and commands

Supply absolute paths in a private run directory on V:. Set the variables
below to the allocated version, approved origins, paths and retained evidence.
Use the same release directory for all actions. Configure the public clone's
local `user.email` to the reviewed GitHub noreply address for the publishing
account. Both clones need exactly one matching HTTPS fetch and push URL for
`origin`. Obtain the approved private URL independently from the project
record. Keep it out of the public repository and logs.

- `$projectionReview` identifies the private review JSON. It contains
  `reviewer`, `checks`, `passed: true`, private `head` and `tree`, and public
  `public` and `publicTree`. Use full Git object IDs.
- `$validationDirectory` contains matching `.json` and `.log` files for
  `private-windows`, `private-linux`, `public-windows` and `public-linux`.
  Each JSON records `head`, `tree`, `platform` (`windows/amd64` or
  `linux/amd64`), `passed: true`, `race: true`, `exit: 0`, `scans: 2` and
  `log_sha256` for its complete log. Keep compiler, graph, scan and build
  metadata with those receipts. Use the actual validation outputs.
- `$catalogReview` and `$odaCaptures` are the scoped catalog authority inputs.
  `$publicNotes` is the reviewed public release notes file.

```powershell
# From the public projection branch, before its first push
$target = @{ Version = $version; EvidenceDirectory = $releaseEvidence }
$catalog = @{ Review = $catalogReview; OdaCaptures = $odaCaptures }
./scripts/publish_module.ps1 @target @catalog -Action Preview

# After the two PR merges and sync, from clean GitHub main
$delivery = @{
    PrivateCheckout = $privateMainPath
    PrivateOrigin = $approvedGiteaUrl
    ValidationDirectory = $validationDirectory
    ProjectionReview = $projectionReview
}
./scripts/publish_module.ps1 @target @catalog -Action Check
./scripts/publish_module.ps1 @target @catalog @delivery -Action Tag
./scripts/publish_module.ps1 @target -Action PublicRefs
./scripts/publish_module.ps1 @target -Action PublicRelease -ReleaseNotes $publicNotes
./scripts/publish_module.ps1 @target -Action Verify
```

Run each step only after its predecessor succeeds. `Check` verifies the
actual GitHub main and writes `catalog-publish-receipt.json`. `Tag` repeats
that check, verifies private integration, reviewed trees and four validation
logs, then creates the local annotated tag and a create-only
`catalog-publish-transaction.json`. `PublicRefs` publishes only the recorded
object while the review is valid and GitHub main still matches. It verifies
the live tag object and peeled commit. `PublicRelease` creates or checks the
stable release with no attached assets. `Verify` checks the release and
performs a cold Go download with workspaces and VCS disabled, using only
`proxy.golang.org` and `sum.golang.org`. It checks the origin, both signed
sums, the module manifest and every ZIP member against the tagged Git tree.
Retain `official-proxy.json` and `official-sumdb-record.txt` for consumer
handoff. Record the private merge, public merge, tag object and release URL.

## Resume and closeout

Keep the public clone, local tag and original transaction until readback
succeeds. After an interrupted push, re-read the live tag and resume at
`PublicRefs`. If the exact tag already exists, a newer descendant main and
an expired review are acceptable for finishing that transaction. Fetch newer
history first. After release creation, retry `Verify` for proxy propagation.
Never recreate an existing version or force a ref. Stop for a missing
transaction, changed tag, divergent main or an expired review before the
initial push. Preserve the evidence and reconcile the exact state before
starting any new authorized transaction.

Notify dependents with the verified module identity. After detachment and
verified synchronization, remove only the integrated branches and disposable
checkouts, retain the private evidence and close the issue. Run
`scripts/test_publish_module.ps1` and
`python -B -m unittest discover -s scripts` for offline workflow tests.
