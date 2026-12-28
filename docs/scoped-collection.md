# Scoped collection and numeric releases

Use the caller's admitted OPEN reader and its observed numeric version. The
SDK does not open connections, change containers, authorize access or choose
a report policy. Each result describes the connected account's visibility.
An empty complete read means no matching visible rows. A failed, denied or
unsupported read cannot establish absence.

## Direct schema privileges

Use `grants.ReadSchemaPrivileges` with an exact list of grantees, schemas,
or both (intersection). Each supplied list accepts up to 1,000 names.
For direct PUBLIC evidence pass `Grantees: []string{"PUBLIC"}`. The selector
binds names with binary comparison. It reads GRANTEE, PRIVILEGE, SCHEMA,
ADMIN_OPTION, COMMON and INHERITED from SYS.DBA_SCHEMA_PRIVS. Preserve SQL
NULLs and separate inherited/common flags. There is no grantor projection or
implicit role expansion. The [Oracle reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_SCHEMA_PRIVS.html)
dates this view to 26ai. Use observed 23.26.x, including later RUs in that
numeric family. A 23 documentation redirect alone does not qualify an older
view. Other versions return an error before SQL.

For complete conventional PUBLIC object, column and direct role evidence,
use the three grant readers with `ClassifiedRequest`, exact `Names: []string{"PUBLIC"}`
and both application-only switches off. A positive N filter can remove an
unresolved account before the caller inspects it. Keep unresolved principals
and direct synonym targets visible through classification. Use
`objects.ReadPublicSynonymMaintenance` for the declaration and visible direct
target, without opening a database link. Never infer a grant from a synonym.

## LOB mappings and exact counts

`storage.ReadLOBOwnershipBatch` binds one owner and 1–1,000 distinct exact
tables in one query. The provenance retains the table list even on an empty
read. The mappings preserve column, physical data and index names, unresolved
parents, ambiguous matches and current container evidence where available.
A dictionary relationship alone does not prove allocated bytes. The original
single-table statement and result contract remain available.

`objects.ReadExactCount` accepts one ordinary table, partition, or subpartition.
The caller admits workload, scope, cutoff and the actual parent-child relation.
Oracle addresses a subpartition by its table-unique name. A partition is
required in the request even when only the subpartition is named in SQL.
Identifiers are quoted individually. A successful observation has exactly one
non-NULL unsigned decimal. Zero is a count. The optional bounded parallel hint
is admitted on the reviewed 19, 21 and 23 families and carries no scheduling
guarantee.

For each new fact, the matching Statement and Decode methods support existing
buffered transports. Decode alone does not prove completion. Rows returns the
native cursor for caller iteration, error checking and close. JSON consumes
its own bounded result and withholds the entire envelope on any error. The
client facade resolves the numeric version for each call.

## Statement selection

The existing typed entry points retain their prior major-only gates. Append
`ForRelease` to Statement, Decode, Read, Rows or JSON entry points in the
families below and supply the observed numeric version as the last argument.
For example, `database.ReadCPUCountForRelease(ctx, reader, req, version)`
reads the configured parameter in the connected session. It does not measure
host CPUs. Match the version to the options' OracleMajor. An empty version
selects the original gate. Use the typed configuration's raw cluster parameter
and the full registered component list for caller-side interpretation.

The family sequence is 9.2, 10.1, 10.2, 11.1, 11.2, 12.1 (including
12.1.0.1 and 12.1.0.2), 12.2, 18, 19, 21 and numeric 23 (including 23.26).
For each row the stated family and subsequent listed families select the same
typed projection unless noted. Earlier families and unknown numeric majors
are unsupported before execution. Numeric 26 does not stand in for 23.26.

| Fact | First listed family | Source or constraint |
| --- | --- | --- |
| objects.Schema, ObjectTotals, ObjectInventory, InvalidObjects | 9.2 | DBA_USERS and DBA_OBJECTS, same owner scopes |
| objects.Table, Tables, TableStatistics, TablesStatistics | 9.2 | DBA_TABLES, recorded estimates remain separate from exact counts |
| objects.ExactCount | 9.2 | SELECT COUNT(*) on the admitted object or named member |
| storage.LOBOwnershipBatch | 9.2 | DBA_LOBS, DBA_LOB_PARTITIONS, DBA_LOB_SUBPARTITIONS. PARTITIONED from 10.1, current CON_ID from 12.1 |
| database.Configuration, CPUCount, CharacterSet, Products | 9.2 | V$PARAMETER, NLS_DATABASE_PARAMETERS and DBA_REGISTRY |
| database.Endian | 10.1 | PLATFORM_ID in V$DATABASE and V$TRANSPORTABLE_PLATFORM |
| database.PDBCount | 12.1 | V$PDBS, explicit root only |
| identity.Snapshot | 10.1 | DB_UNIQUE_NAME and PLATFORM_NAME with V$INSTANCE |
| identity.ContainerSource, PDBOpenMode | 12.1 | CDB context and admitted current PDB respectively |
| identity.FullVersionSource | 18 | V$INSTANCE.VERSION_FULL |
| performance.ResourceLimits, dataguard.Status | 9.2 | V$RESOURCE_LIMIT and V$DATABASE |
| performance.Blockers | 10.2 | full V$SESSION shape including BLOCKING_INSTANCE |
| dataguard.Lag | 11.2 | full V$DATAGUARD_STATS shape including DATUM_TIME |
| scheduler.Jobs, services.Names | 10.1 | DBA_SCHEDULER_JOBS and V$SERVICES |
| backup.Jobs | 10.2 | V$RMAN_BACKUP_JOB_DETAILS with bounded sample |
| grants.SchemaPrivileges | 23.26 only | SYS.DBA_SCHEMA_PRIVS |

The release selections and decoding contracts have static fixtures. Native
Oracle execution, grants, specific RUs and driver or application qualification
remain unverified for these additions, including SYS versus ordinary accounts,
Autonomous, non-CDB, root, PDB and RAC visibility. See the corresponding Oracle
Database Reference dictionaries below. DBA views reference the matching ALL
view for their column definitions.

[9.2](https://docs.oracle.com/cd/B10501_01/server.920/a96536/toc.htm) ·
[10.1](https://docs.oracle.com/cd/B13789_01/server.101/b10755/toc.htm) ·
[10.2](https://docs.oracle.com/cd/B19306_01/server.102/b14237/toc.htm) ·
[11.1](https://docs.oracle.com/cd/B28359_01/server.111/b28320/toc.htm) ·
[11.2](https://docs.oracle.com/cd/E11882_01/server.112/e40402/toc.htm) ·
[12.1](https://docs.oracle.com/database/121/REFRN/toc.htm) ·
[12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/toc.htm) ·
[18](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/toc.htm) ·
[19](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/toc.htm) ·
[21](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/toc.htm) ·
[23](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/toc.htm) ·
[26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/toc.htm)
