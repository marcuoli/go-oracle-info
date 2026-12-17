# Current PDB logging observations

The caller admits an OPEN user PDB on its existing Oracle connection and passes
its exact container ID, exact name and observed numeric Oracle version in
`identity.PDBLoggingOptions`. Each read independently binds the ID and binary
name against its executing session with `SYS_CONTEXT('USERENV',...)`. The source
predicates exclude non-CDB connections, CDB$ROOT and PDB$SEED. The caller admits
the container type. OPEN verification and lease affinity
belong to the caller. SELECT access to each indicated SYS dictionary view is
required independently.

| SDK reader | Oracle source | Selected fields |
| --- | --- | --- |
| `identity.ReadPDBForceLogging` | `SYS.DBA_PDBS` | Exact current `PDB_ID` and `PDB_NAME` as `CON_ID` and `CON_NAME`, plus `FORCE_LOGGING` and `FORCE_NOLOGGING` |
| `identity.ReadPDBSupplementalLogging` | `SYS.DBA_SUPPLEMENTAL_LOGGING` | Exact executing-session `CON_ID` and `CON_NAME` plus the PDB's `MINIMAL` |

Both readers return zero or one row. The typed identity is a `uint32` container
ID and exact container name. Native Rows and JSON retain the two identity text
columns. Oracle documents YES and NO for the logging flags. The SDK preserves
all source text and SQL NULL. A visible row with a NULL flag is distinct from a
completed empty read. Empty describes the exact admitted selection, including
when the session guard finds no matching scope. Invalid options and unsupported
releases stop before SQL. Oracle read/privilege and transport errors preserve
their cause and return no evidence for that source. A valid completed sibling
read is independent.

The existing `identity.ReadDatabaseInfo` and its `V$DATABASE` source retain
their database-level contract. The PDB API neither uses it as a fallback nor
infers effective policy from combined CDB/PDB flags.

## Source applicability

Oracle references checked 2026-12-17. The two PDB facts have the same transport
and scope guards, with independent source selection:

| Oracle family | DBA_PDBS force and nologging | DBA_SUPPLEMENTAL_LOGGING minimal | Static selection tests | Native SDK execution |
| --- | --- | --- | --- | --- |
| 9iR2 (9.2) | Unsupported | Unsupported | Both rejected | No PDB |
| 10gR1 (10.1) | Unsupported | Unsupported | Both rejected | No PDB |
| 10gR2 (10.2) | Unsupported | Unsupported | Both rejected | No PDB |
| 11gR1 (11.1) | Unsupported | Unsupported | Both rejected | No PDB |
| 11gR2 (11.2) | Unsupported | Unsupported | Both rejected | No PDB |
| 12cR1 (12.1) | From 12.1.0.2 per Oracle footnote | Documented in 12.1 without a patch-set restriction | 12.1.0.1 supplemental only and 12.1.0.2 both | Unqualified |
| 12cR2 (12.2) | Documented | Documented | Both selected | Unqualified |
| 18c | Documented | Documented | Both selected | Unqualified |
| 19c | Documented | Documented | Both selected | Unqualified |
| 21c | Documented | Documented | Both selected | Unqualified |
| 23c/23ai (numeric 23) | 23 reference redirects to current 26 reference | Same redirect | Both selected | Unqualified |
| 26ai (numeric 23.26) | Documented | Documented | Both selected | Qualified on one OPEN managed PDB as described below |

[12.1 force column footnote](https://docs.oracle.com/database/121/REFRN/GUID-439126EA-A6B6-45B8-AAFA-37EE4356BBEF.htm) ·
[12.1 supplemental PDB scope](https://docs.oracle.com/database/121/REFRN/GUID-6C561CEE-E5D0-4F61-B5C2-87A722DFBE26.htm)

- 12.2 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/DBA_SUPPLEMENTAL_LOGGING.html)
- 18 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/DBA_SUPPLEMENTAL_LOGGING.html)
- 19 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_SUPPLEMENTAL_LOGGING.html)
- 21 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/DBA_SUPPLEMENTAL_LOGGING.html)
- 23 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/DBA_SUPPLEMENTAL_LOGGING.html)
- 26 [DBA_PDBS](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_PDBS.html), [DBA_SUPPLEMENTAL_LOGGING](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_SUPPLEMENTAL_LOGGING.html)

[Oracle SYS_CONTEXT reference](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_CONTEXT.html)

## Native qualification

Both PDB selectors completed through the Go SDK in a single OPEN READ WRITE
Oracle 23.26.4.1.0 Autonomous PDB session using ADMIN without SYSDBA over TCPS
on the OLTP service. Each returned one row with the admitted container identity.
The force and nologging flags were YES and NO, and the minimal supplemental
logging flag was NO. The database-level force logging source returned NO on the
same lease. A separate conventional 19.3.0.0.0 OPEN direct PDB SYSDBA session
verified the existing database-level read. Native qualification of the two new
selectors remains scoped to the single Autonomous profile above.
