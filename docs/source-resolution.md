# Ask the SDK for the fact

Call the resolved reader once on a single admitted session. Supply observed
release and scope, distinct statement references, and the intended limits.
The SDK selects the applicable projection. The caller retains connection
admission, physical affinity, deadlines, permissions and report policy. A
reader must reject use after lease retirement. Never reconnect during a chain.

## Which operation to call

| Need | Entry point | Source policy |
| --- | --- | --- |
| Executing member's Oracle Home | `Client.OracleHome` or `identity.ReadOracleHome` | [Context, environment, inferred library](oracle-home.md). The main property already includes the library. Use `Client.OracleHomeJSON` for the same policy. |
| Database release | `identity.ReadVersion` | Bootstrap VERSION and read VERSION_FULL on 18+. A retained legacy value carries its precision and any error. |
| Edition | `identity.ReadEdition` | Bootstrap once. Use the actual edition code where supported or explicit legacy banner evidence. A missing modern code stays missing. |
| Configured memory | `memory.Collect` | The guarded ADB path requires an eligible completed primary read. Preserve its evidence. |
| Connected cells | `catalog.ReadCellInventory` in engineeredsystem | Try CELL_TYPE on V$CELL first. Only an isolated typed ORA-00904 permits the two-column layout. Preserve the same sample limit and original failure. Missing type cannot establish Exadata. |
| RAC names | `instances.ReadMemberNames` | Use the admitted visibility version. Only scalar access denial qualifies for the same-anchor effective parameter alternative on 11+. Preserve both attempts and require unique applicable ordinal 1. |
| Hidden parameters | `parameters.ReadHiddenInventory` | Explicit fixed-catalog request only. ORA-00942 or ORA-01031 permits the weaker instance-filtered visible underscore source. A Visible result is partial even if it has zero rows. No fixed-table escalation from an ordinary read. |
| PDB count in CDB$ROOT | `database.ReadRootPDBCount` | Prefer the reported count. On absence or a typed source capability failure, try visible non-seed counts in V$CONTAINERS then V$PDBS. Require exactly one seed on that same read. A nil Count means unavailable. Inspect Attempts for failures. |
| Exact table count | `objects.ReadOptimizedTableCountForRelease` | Choose the existing optimized plan where supported. On earlier recognized releases omit the hint before execution. Never repeat a failed table scan. |
| Explicit application owners | `objects.ReadSelectedObjectTotals`, `ReadSelectedObjectInventory`, `ReadSelectedObjectStatusDetails`, `ReadSelectedObjectIdentities`, `ReadSelectedInvalidObjects`, `ReadSelectedInvalidDetails` | Use the corresponding Classified request and an explicit, nonempty list of admitted owners. All six select both maintenance predicates together when available. Legacy results retain exact owner coverage with OracleMaintainedFilter false. Use strict classified readers if weaker coverage is unacceptable. |

For a previously admitted same-instance VERSION, use `ReadVersionFromBootstrap`
to avoid a second bootstrap. Require Available without Fallback when full
precision is mandatory on capable releases. ResolveEdition reuses successfully
decoded raw edition and complete banners without a query. Keep failed reads
separate. A modern missing edition never becomes a banner inference.

Use users.InventoryOptionsForRelease before requesting optional verifier labels.
The release-aware inventory rejects 11.1 (mandatory authentication and edition
fields), accepts 11.2, omits ORACLE_MAINTAINED and verifier labels on 12.1.0.1,
and permits both on 12.1.0.2+, 12.2, 18, 19, 21 and 23. Ambiguous 12.1 or
mismatched numeric versions fail before SQL. See the
Oracle DBA_USERS column notes in the verifier inventory documentation. For exact counting, objects.ReadTableInventory
can opt into names only after an isolated ORA-00904, ORA-00942 or ORA-01031.
Retain StatisticsFailure. Names alone provide no statistics. HiddenInventory
preserves both attempted provenances on dual failure. EffectiveAttempted records
whether the RAC parameter alternative was entered.

On 11g, explicitly verified [cell hash and path](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/sagug/using-v-cell-gv-cell-views-display-oracle-exadata-storage-server-identification.html)
capability permits only that layout via LegacyColumnsVerified. The release alone
does not establish this capability. For an uncapped request use rowset.UnlimitedRows.
Zero is invalid.

Cancellation, unrelated errors, malformed projections and mixed close errors
must not trigger another source. A genuine SQL NULL and an omitted column
are distinct. Keep the successful source and earlier diagnostic separate.
Raw native Rows and generated dataset JSON represent one SQL projection.
A resolved property may combine evidence and cannot manufacture a cursor.

## Compatibility and evidence

| Numeric family | Root count | Application owner selection | Optimized table count |
| --- | --- | --- | --- |
| 9.2, 10.1, 10.2 | Unsupported | Exact owners where the individual reader supports the release | Unhinted |
| 11.1, 11.2 | Unsupported | Exact owners | Unhinted |
| 12.1.0.1 | Visible counts | Exact owners, no claim of both flags | Unhinted |
| 12.1.0.2 | Visible counts | Both flags | Unhinted |
| 12.2, 18 | Reported then visible | Both flags | Unhinted |
| 19, 21, 23 including 23.26 | Reported then visible | Both flags | Existing metadata plan |

Require a qualified patch level for 12.1 classification. Preserve each reader's
additional version and scope gates. Hidden catalog starts at 11, cell inventory
admits 12, 18, 19, 21 and 23. Numeric 26 is not inferred from 26ai branding.
Only an admitted root can request root counts. Visible counts cannot establish
unrestricted CONTAINER_DATA coverage or exact equivalence to user-created PDBs.
A PDB connection, a RAC peer, another edition or another host is a different
scope. Local SQL bind capture cannot silently replace global coverage.
Stored, session and instance settings remain separate observations.

Oracle Database Reference, checked 2026-12-28, documents
[V$CONTAINERS.PDB_COUNT starting at 12.2.0.1](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-CONTAINERS.html)
and [V$PDBS.NAME](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-PDBS.html).
See [cell visibility](observation-limits.md), [classification](classification-compatibility.md)
and [system parameters](system-parameters.md) for the existing source boundaries.
The source resolution tests use offline fixtures. They do not establish native
Oracle, driver, privilege, OS or multi-member qualification.

## Select optional columns before execution

The following selectors accept observed numeric releases from 11.1, 11.2,
12.1, 12.2, 18, 19, 21 and 23 (including 23.26). Earlier and unknown
families are unsupported. Keep the returned options for decoding as well.

| Selector | Selected columns |
| --- | --- |
| services.DefinitionsRequestForRelease | EDITION on 11.2.0.2+ |
| identity.DatabaseInfoOptionsForRelease | SUPPLEMENTAL_LOG_DATA_PL on 11.1+ |
| storage.TempfileOptionsForRelease | SHARED and INST_ID on 18+ |
| patches.HistoryOptionsForRelease | BUNDLE_SERIES on 11.2.0.2+ within 11g and again on 18+. Omit on 12c given the [conflicting references](core-facts.md). |

Use performance.GlobalTracedSessionsAccessDenied only with the original global
read error. An isolated ORA-00942 or ORA-01031 permits considering separately
admitted member observations. A partial member set cannot establish global coverage.

For an already failed GV$SQL_BIND_CAPTURE observation, first reject terminal
sessions and expired contexts. Pass a typed driver code extractor to
performance.GlobalBindCaptureAllowsLocal. Only trees consisting entirely of
ORA-00904, ORA-00942, ORA-01031 or ORA-12801 qualify for a separate local
observation. Retain the original error, local instance and missing members.
This decision issues no SQL and does not qualify any new release or driver.

Oracle Database Reference, V$DATABASE, checked 2026-12-28, lists
SUPPLEMENTAL_LOG_DATA_PL in [11.1](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_1086.htm)
and [11.2](https://docs.oracle.com/cd/E11882_01/server.112/e40402/dynviews_1097.htm).
The earlier page lists the column and type but has an incomplete description.
Retain the observed value without deriving replication policy. This establishes
documented column availability only. Native 11.1 execution is unqualified.
