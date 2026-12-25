# Autonomous Database Cloud Identity

Use the typed `identity.ReadCloudIdentity` selector with an admitted reader, or
use its caller-owned cursor or bounded JSON companion on an already connected
OPEN Autonomous Database PDB. The statement restricts the visible row to the
current PDB, requires an open mode, and checks the executing session's
documented Autonomous workload marker (DWCS, OLTP, or JDCS). The Cloud Identity
payload does not have to contain any particular field for a row to qualify.
Connection configuration, instance admission, and feature policy belong to the
caller.

The identity columns include the database name, OCIDs, region, deployment type,
workload, availability domain, compute and storage settings, and documented
network and tool metadata. Object and array metadata retain Oracle's returned
JSON text when it fits the SQL projection. Session user, SYSDBA state,
protocol, service and open mode document the scope at query time. Values vary
with service, deployment, settings and access. Treat infrastructure, tenant and
network data as caller-private.

| Oracle release family | SQL selector |
| --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1, 12.2, 18c | Unsupported before SQL. |
| 19c (numeric 19.x) | Current OPEN Autonomous PDB projection. The service documentation describes the Cloud Identity fields. |
| 21c, 23c/23ai outside the numeric 23.26 series | Unsupported before SQL. |
| 26ai (numeric 23.26.x) | Same current OPEN Autonomous PDB projection. The database reference documents CLOUD_IDENTITY in V$PDBS. |

Family admission selects a statement. Actual catalog access and payload
availability depend on the admitted PDB and its service. One row with an absent
optional field retains SQL NULL. A successful zero-row result means no row met
the scope predicates. Oracle catalog and privilege errors propagate separately
from both a completed empty result and the unsupported-version error. Resource
Principal and OCI resource views have separate access policies.

Read-only validation on Autonomous 19.33.0.1.0 and 23.26.4.1.0 each
returned one row through the default V2 connector on an OPEN READ WRITE
PDB using a non-SYSDBA OLTP session. In both cases an independent query
on the same connection agreed with the OCI database name and PDB scope.
Other release updates, workloads, and deployment variants have separate
runtime coverage requirements.

[Oracle Serverless tenancy details](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/autonomous-database-support-ocid.html) ·
[Oracle Dedicated tenancy details](https://docs.oracle.com/en/cloud/paas/autonomous-database/dedicated/adbaa/obtain-tenancy-details.html) ·
[Oracle V$PDBS reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-PDBS.html) ·
[Oracle SYS_CONTEXT reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/SYS_CONTEXT.html) ·
[Oracle Serverless client errors](https://docs.oracle.com/en/cloud/paas/autonomous-database/serverless/adbsb/v-client-errors.html)


## Complete, caller-private document

Use `identity.ReadCloudIdentityDocument` to retain the entire Oracle
`CLOUD_IDENTITY` document from the same admitted current OPEN PDB read.
`result.Identity` carries the existing typed projection and can be used with
`platform.Identify`. A returned row's `result.Payload` preserves SQL NULL or
the exact Oracle JSON text, including unknown keys, JSON nulls, absent keys,
arrays, strings, numeric text and original whitespace. The SDK never rebuilds
the document from its known fields. Ordinary marshaling of the typed result
omits `Payload`. The explicit `CloudIdentityDocumentRows` and
`CloudIdentityDocumentJSON` companions include the original document as a text
column. Keep the full payload, related IDs and topology data private to the
caller. Reports and logs should select only their required safe fields.

The statement selects Oracle's `VARCHAR2(32767)` directly without substring or
narrowing conversion and checks the returned UTF-8 code-point count against
`LENGTH4`. The typed and JSON paths reject inconsistent length/NULL, invalid
UTF-8 or malformed JSON, and enforce the source size limit. A complete
zero-row result and SQL NULL document are distinct. The JSON envelope also
enforces its caller's separate byte budget. Raw cursor callers own validation,
iteration and close. [Oracle LENGTH semantics](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/LENGTH.html)

`ApplicationsCount` and `AutonomousDataGuardCount` count items in exact,
unique top-level `APPLICATIONS` and `AUTONOMOUS_DATA_GUARD` arrays. An empty
array counts as zero. Missing, null, wrong-type or duplicate keys have no
count. A valid JSON document without a top-level object is retained without
named counts. A count gives no information about application status or Data
Guard configuration.

The original projection, numeric release-family and session predicates
remain unchanged. Static tests cover numeric 19.x and 23.26.x selection, with
all previously unsupported families rejected before SQL. The complete-document
path has separate runtime qualification from the fixed projection.

## OCI database name

Use `identity.ReadOCIDatabaseName` when only the configured OCI database name
is needed. The selector queries only the DATABASE_NAME field from the same
current OPEN Autonomous PDB as CloudIdentity. It exposes neither the internal
database/PDB names nor the OCI display name. The release-family and service
checks above also apply to the single-field selector.

The result, real caller-owned cursor, and bounded JSON preserve Oracle's
nullable text. The `Client.OCIDatabaseName` scalar maps a successful empty
result to NoRows and a present SQL NULL to Null. Oracle query and cursor
errors remain errors. Readers that already collect Cloud Identity can use
its existing DatabaseName field.

## Serverless application table and partition scans

The separate `objects.TableAccessStats` reader uses `DBA_TABLE_ACCESS_STATS` on a
caller-confirmed OPEN Autonomous Serverless PDB. The caller verifies the
deployment and PDB scope before invoking the reader. The SQL limits scope to
the connected PDB. Selection covers the documented Autonomous 19c and 26ai
families (numeric 19.x and 23.26.x) across RUs, with runtime query and access
errors preserved. Oracle excludes
Oracle-maintained schemas from the DBA view. The source reports counts since
the reporting instance started. It also preserves the owner, table, nullable
partition and reporting instance. Each row includes the connected PDB ID.

The original table-scan functions retain a 1,000-row bound. The corresponding
`WithLimit` functions read one extra row for a finite count and fail the
entire typed or JSON read on overflow. Pass `rowset.UnlimitedRows` to remove
the SQL and decode count guard. Apply the same count policy to the reader or
JSON limits. The client JSON facade selects the uncapped SQL for the same
explicit count policy. Raw cursor callers own iteration and limits. Do not use this count to fill optimizer statistics or live table
counts. [Oracle scan-count observations](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/scancount-tracking-views.html)

Read-only Go validation used go-oracle-session v0.28.0 with the default V2
driver on OPEN READ WRITE Serverless OLTP PDBs over TCPS as ADMIN without SYSDBA.
The typed reader completed with 22 rows on 19.33.0.1.0 and two rows on
23.26.4.1.0, with SQL NULL partitions preserved. The [release and scope
matrix](autonomous-client-errors.md#oracle-release-and-profile-qualification)
covers both Serverless readers.
