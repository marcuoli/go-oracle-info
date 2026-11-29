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
the named profile. The Oracle OLTP workload identifier alone does not establish
the deployment model. The precise numeric release and login scopes below reflect the verified native
observations.

| Numeric release | Selection and verified scope |
| --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1, 12.2, 18 | Declines before SQL. No native service qualification. |
| 19.33.0.1.0 | Native observation of the Autonomous OLTP current PDB, OPEN READ WRITE, TCPS, ADMIN without SYSDBA. The native SQL session identifies the workload service. Serverless deployment is a separate caller prerequisite. The native read returned 20 rows in a 604,800-second sample, including three SQL NULL error codes. A one-second sample returned zero rows. Observed UTC values retained nine fractional digits and source order. |
| Other 19c versions, 21c, 23c, 23ai and 26ai | Declines before SQL until the exact service, numeric release and profile are independently qualified. |
| Other logins, services, database states, CDB roots and non-CDBs | Declines unqualified profiles. The caller verifies state and scope before invoking the reader. |

Access-denied and terminal cursor paths are exercised with deterministic
unit fixtures. Native validation ran read-only statements through the existing
ADMIN login. Transport
qualification is recorded for the actual published session driver and profile.
