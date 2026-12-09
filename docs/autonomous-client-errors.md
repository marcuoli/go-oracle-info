# Autonomous Serverless client errors

`alertlog.ClientErrorsStatement`, `DecodeClientErrors`, `ReadClientErrors`,
`ClientErrorsRows`, and `ClientErrorsJSON` read a bounded slice of
`V$CLIENT_ERRORS`. The caller supplies a verified profile and current PDB ID,
using its own admitted connection or complete bounded reader.

The selection exposes `ERROR_NUM`, `ERROR_TIME_UTC`, and `CON_ID`. Oracle
documents `ERROR_TIME` as a UTC `TIMESTAMP(9)`. The SDK keeps exactly nine
fractional digits and SQL NULL. The projection uses Gregorian date fields
independent of the session calendar. The query constrains rows to both the caller's
container ID and the executing session's current PDB. A server UTC threshold
bounds the sample from 1 second to 7 days, with a required limit of 1 to 1,000
rows. Rows with SQL NULL time have unknown age and sort after dated rows.
Within a timestamp the query sorts by error number, with SQL NULL last. The
decoder checks canonical timestamps and chronological order and retains tie order
from the source.
Duplicate records remain distinct. A completed empty selection has zero rows.
Permission, query, decoding, terminal and cancellation failures remain errors.

The typed and JSON provenance records the exact numeric release, admitted
profile, container, bounds and selected-source completion. Error messages, SQL
identifiers, user identifiers and other private payloads stay outside this
projection. The existing `Entries` and `Counts` methods retain their ADR
source. A completed client-error sample establishes only visible source rows
in the admitted PDB.

## Oracle release and profile qualification

Oracle documents this view for Autonomous Database Serverless in the
[July 22, 2025 service release note](https://docs.oracle.com/en-us/iaas/releasenotes/autonomous-database-serverless/2025-07-query-for-client-errors.htm)
and lists the fields in the [view reference](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/v-client-errors.html).
The caller must independently verify the Serverless deployment before selecting
the named profile. Verify the OLTP workload, OPEN READ WRITE current PDB, TCPS
and an ADMIN login without SYSDBA. The Oracle OLTP workload identifier alone
does not establish the deployment model. Oracle documents 19c and 26ai as the
[Autonomous Serverless database options](https://docs.oracle.com/en/cloud/paas/autonomous-database/serverless/adbsb/experienced-database-users.html).
The selector admits those numeric families regardless of RU and returns the
outcome of one bounded query. A confirmed scope with a new RU can exercise the
projection without prior qualification on that RU.

| Numeric release and deployment | Source selection and static coverage | Native SQL and Go driver evidence |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1, 12.2, 18 | Outside the documented Serverless service families. Static selector rejects before SQL. | No applicable managed service fixture. |
| 19.x Autonomous Serverless | Both documented projections selected. Static tests cover dispatch on different RUs, actual error propagation, provenance and empty results. | On 19.33.0.1.0, the Go typed readers completed with 22 scan rows and four client-error rows, including one SQL NULL code. All four timestamp values passed nine-digit UTC decoding. Prior native coverage included a one-second empty sample. Other RUs were unexecuted. |
| 21, 23c and 23ai outside the numeric 23.26 family | Outside the documented Serverless service families. Static selector rejects before SQL. | No applicable managed service fixture. |
| 23.26.x Autonomous Serverless (26ai) | Same projections. Static tests cover an additional RU, dispatch, actual error propagation, provenance and empty results. | On 23.26.4.1.0, SQLcl and the Go typed readers each completed with two scan rows and an empty client-error result. Populated client-error rows and other RUs were unexecuted. |
| Self-managed, Dedicated, CDB root or non-CDB | Outside the caller-admitted Serverless PDB scope on every release. The client-error selector also rejects other supplied profiles. | Self-managed WSLC instances cannot qualify managed service access. |

Access-denied and terminal cursor paths are exercised with deterministic
unit fixtures. The current native Go checks used go-oracle-session v0.28.0
with the default V2 driver on OPEN READ WRITE Serverless OLTP PDBs over TCPS as
ADMIN without SYSDBA. The seven-day sample limit was 1,000 rows. The same plan
serves statement, typed, rows and JSON APIs. This run exercised the typed SDK
readers. Application and additional driver qualification are separate.
