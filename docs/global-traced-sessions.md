# RAC SQL-traced sessions

`performance.ReadGlobalTracedSessions` uses one `GV$SESSION` statement on an
already admitted connection. It reports enabled session rows with their
reporting instance, exact session identifiers and container provenance,
together with reporting members visible under the very same predicate. From
12.1, root uses Oracle-visible container rows and a PDB or non-CDB limits
rows to its own `CON_ID`. The existing local method remains available.

When a visible reporting member has no enabled trace, one member witness keeps
its observed identity separate from the enabled row count. Witnesses carry no
session identity, account, trace flags or row container. An entirely empty
result contains no positive evidence of member visibility. The caller compares
observed members with admitted topology for its report and keeps missing
members unknown. Query completion does not certify all RAC members, all
containers or privileged visibility. Oracle's `CONTAINER_DATA` and account
access apply, including for root.

The native cursor and bounded JSON use `ROW_KIND=TRACED` for session rows and
`ROW_KIND=MEMBER` for visibility witnesses. The buffered decoder projects
witnesses into `ObservedInstanceIDs`. The observer's IDs are separate from
the row's member and container. SQL NULL is preserved. An unavailable or
failed query preserves its error and emits no successful partial evidence.

| Numeric Oracle family | Source selection | Native global evidence |
| --- | --- | --- |
| 9.2 or 10.1 | Unsupported without selecting the trace fact because the trace fields are absent | Not applicable |
| 10.2, 11.1 and 11.2 | Global session trace and instance fields | Pending |
| 12.1, 12.2, 18, 19, 21 and numeric 23 including 26ai | Adds row and observer container IDs | 19.3 direct RAC PDB, see below |

The field boundaries use the [existing release references](traced-sessions.md).
Oracle describes `GV$` session visibility, added `INST_ID`, and container
visibility in [About Dynamic Performance Views (19c)](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/about-dynamic-performance-views.html)
and [About Dynamic Performance Views (26ai)](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/about-dynamic-performance-views.html).

The native check used Go 1.27.5 and the released default V2 session driver on
Oracle 19.3.0.0.0. An already OPEN READ WRITE primary RAC PDB connection as
SYSDBA reported from instance 2 and PDB CON_ID 3. The exact borrowed JSON
path returned member witnesses for instances 1 and 2 with zero enabled
rows on each. Same-connection controls using the same GV$SESSION container
predicate observed 2 and 3 visible sessions respectively. Before and after
controls agreed on member coverage, enabled counts and the observer scope.
The connection closed with the fixture and input unchanged.

This native observation covers one direct PDB SYSDBA profile. Positive traced
sessions, root, non-CDB, ordinary accounts, other Oracle releases, Autonomous
and incomplete native RAC visibility remain unqualified. Static coverage
exercises enabled remote-member rows, visible empty readers, rejected
scope, and omitted legacy container columns.
