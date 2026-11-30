# Container inventory and saved PDB state

Use the same fact API for each admitted Oracle release. An application supplies
the observed numeric release, authenticated handle and known connected scope.
`containers.Inventory` exposes root-visible members or exact current-container
observations. `containers.SavedStates` exposes independently read dictionary
definitions for an admitted CDB root or current PDB. Each definition retains the
stored instance name, including when the member is inactive.

Inventory rows retain the actual reporting `INST_ID`, observed `CON_ID` and
executing `SOURCE_CON_ID`. Root scope keeps the root and visible PDBs, including
any visible seed or application containers. Current-container scope matches
the executing container. Preserve source open/restricted states and duplicates.
DBID and CON_UID use exact decimal text and GUID uses Oracle's hexadecimal RAW
representation. Sizes remain exact bytes. The SDK preserves the value Oracle
reports when the PDB is mounted, including zero or NULL. A missing projected
field is distinct from a selected SQL NULL.

The saved-state root projection keeps its original seven columns. On 12.2.0.1
and later admitted families, the current-PDB selection filters each saved row
to the executing PDB and appends SOURCE_CON_ID to the native and JSON
projections. The decoder checks that all returned rows have the same source
container and that each row CON_ID matches it. The existing typed SavedState
fields are unchanged. A completed empty result means the admitted session saw
no saved definitions through that view.

The application establishes same-session scope and privileges. Scope guards
prevent cross-container overreads if a handle is misplaced. An empty guarded
result does not establish the actual connected scope. Complete means the
selected cursor finished. Visibility can depend on `CONTAINER_DATA`, connected
scope, the login and database/member state. Saved states are configuration.
They do not establish current open mode or an instance's reachability.

Unsupported releases and scopes fail before the cursor opens. A successful
empty read has nonnil empty rows. An explicit ORA-01031 is inaccessible.
ORA-00942, ORA-01109 and ORA-01219 are unavailable observations. The private
cause remains inspectable. Other failures discard the source's prefix. Native
Rows return the caller's actual cursor. JSON consumes a separate cursor through
rowset and counts the complete envelope against the byte limit.

## Source selection and qualification

| Numeric release | GV$CONTAINERS | Saved state | Initial static fixture |
| --- | --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | Unsupported | Unsupported | Version rejected before SQL |
| 12.1.0.1 | Base identity, scope, open/restricted | Unsupported | Base projection without sizes |
| 12.1.0.2 | Base plus TOTAL_SIZE | DBA_PDB_SAVED_STATES in root | Partial optional projection |
| 12.2.0.1 | Add MAX_SIZE and application container fields | Root and current PDB | Modern projection; PDB data link documented |
| 18, 19, 21 | Modern projection | Root and current PDB | Each release selected |
| 23c/23ai, and 26ai numeric 23.26.x through documented RU 23.26.4 | Modern projection | Root and current PDB | Observed numeric major 23 |

The maintained 12.1 reference documents TOTAL_SIZE. The early 12.1.0.1
projection conservatively omits size fields until qualified on that patch set.
The 12.2 reference dates MAX_SIZE and application container fields to
12.2.0.1. Database architecture, OPEN/MOUNT and privileges are independent
of the release profile.
Shortened 12.x version strings without an admitted patch-set number fail before
SQL. An admitted explicit non-CDB scope is unsupported. The 12.1 reference
describes the saved-state view in the CDB. The 12.2 Database Reference §5.231
and later references document the PDB data link, so the current-PDB selection
starts at 12.2.0.1. The 23 reference now redirects to the 26ai reference.
Only the native combinations listed below are qualified.

Oracle sources checked 2026-11-21, with saved-state scope rechecked 2026-11-30.
- [12.1 V$CONTAINERS](https://docs.oracle.com/database/121/REFRN/GUID-8865FE4F-C22F-4B04-BC21-A28FFFC92072.htm)
- [12.1 DBA_PDB_SAVED_STATES](https://docs.oracle.com/cd/E57425_01/121/REFRN/GUID-274837D6-59B3-4C9D-80C5-481BF8298DBA.htm)
- [12.2 V$CONTAINERS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-CONTAINERS.html)
- [12.2 DBA_PDB_SAVED_STATES, Database Reference §5.231](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/database-reference.pdf)
- [18c DBA_PDB_SAVED_STATES](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/DBA_PDB_SAVED_STATES.html)
- [19c DBA_PDB_SAVED_STATES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_PDB_SAVED_STATES.html)
- [21c DBA_PDB_SAVED_STATES](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/DBA_PDB_SAVED_STATES.html)
- [19c V$CONTAINERS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-CONTAINERS.html)
- [26ai V$CONTAINERS](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-CONTAINERS.html)
- [26ai DBA_PDB_SAVED_STATES](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_PDB_SAVED_STATES.html)
- [26ai release update 23.26.4](https://docs.oracle.com/en/database/oracle/oracle-database/26/nfcoa/ru23_26_4.html)

## Native qualification

Native verification of saved states from a current PDB remains pending. The
previous native run established root saved-state access and current-PDB
inventory. The approved local PDB fixtures were stopped at the current-scope
preflight. Static checks cover the new selector, matching source IDs,
successful empty reads and native cursor ownership.

On 2026-11-21, Windows amd64 Go 1.27.4 used go-oracle-session v0.15.0 and
official go-ora/v2 v2.9.0. The Oracle 26ai primary reported numeric
23.26.1.0.0 and READ WRITE. SYSTEM connected without SYSDBA. The root and
its PDB were separate already-admitted connections.

| Scope | Borrowed Rows and bounded JSON | Observed rows |
| --- | --- | --- |
| CDB root | Inventory | 3 |
| CDB root | Saved states | 1 |
| Connected PDB | Inventory | 1 |

Native cursor metadata and JSON column names matched for each dataset. The
shared JSON pipeline consumed the cursor and validated the complete typed
projection. Early 12.1, 12.2 and other release/RU combinations, different
privileges, MOUNT, application roots and multi-member RAC are unqualified.
The reported row counts are observations for those sessions.
