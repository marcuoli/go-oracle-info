# Scoped storage settings

`objects.ReadStorageSettings` reads one storage scope from the connected Oracle dictionary for an exact owner and optionally an exact table or index. Each scope uses one bounded statement and its own completion. A scope that completes empty contains no visible matching rows in that statement. A denial, cancellation or budget error returns no partial result. Borrowed native Rows transfers the cursor to the caller. JSON uses the same selection and shared cursor finalization.

## Dictionary projections

| Scope | Source | Storage fields |
| --- | --- | --- |
| Table | SYS.DBA_TABLES | PARTITIONED, COMPRESSION, COMPRESS_FOR |
| Table default | SYS.DBA_PART_TABLES | DEF_COMPRESSION, DEF_COMPRESS_FOR |
| Table partition | SYS.DBA_TAB_PARTITIONS | COMPRESSION, COMPRESS_FOR, COMPOSITE |
| Table subpartition | SYS.DBA_TAB_SUBPARTITIONS | COMPRESSION, COMPRESS_FOR |
| Index | SYS.DBA_INDEXES | PARTITIONED, COMPRESSION, PREFIX_LENGTH |
| Index partition | SYS.DBA_IND_PARTITIONS | COMPRESSION, COMPOSITE |
| Index subpartition | SYS.DBA_IND_SUBPARTITIONS | COMPRESSION |
| LOB column | SYS.DBA_LOBS | PARTITIONED, IN_ROW, SECUREFILE, COMPRESSION, DEDUPLICATION, CACHE, LOGGING, ENCRYPT, CHUNK, RETENTION, PCTVERSION, TABLESPACE_NAME |
| LOB default | SYS.DBA_PART_LOBS | DEF_IN_ROW, DEF_SECUREFILE, DEF_COMPRESS, DEF_DEDUPLICATE, DEF_CACHE, DEF_LOGGING, DEF_ENCRYPT, DEF_CHUNK, DEF_RETENTION, DEF_PCTVERSION, DEF_TABLESPACE_NAME |
| LOB partition | SYS.DBA_LOB_PARTITIONS | LOB_PARTITION_NAME, COMPOSITE and the applicable LOB column storage settings except PARTITIONED |
| LOB subpartition | SYS.DBA_LOB_SUBPARTITIONS with SYS.DBA_TAB_SUBPARTITIONS | LOB_PARTITION_NAME and member storage settings. The latter view supplies the logical table partition name. |

The result keeps defaults and reported member settings at distinct scopes. For a table partition with COMPOSITE = YES, the partition compression fields describe defaults for subpartitions. The subpartition rows carry their own settings. Index and LOB partition projections also retain the raw COMPOSITE flag. A
LOB column is reported from its dictionary declaration regardless of segment
allocation. The subpartition read retains unresolved parent and competing
rows, so callers can distinguish ambiguous pairings. The generated
`LOB_PARTITION_NAME` is evidence about one endpoint. Compare logical schema,
table, column, and applicable table member names separately.

A missing projection is represented by a nil field, while Oracle NULL is a
projected value. The views that expose index member compression do not expose
member prefix length in these projections. Use `DBA_INDEXES.PREFIX_LENGTH` only
at index scope. The partitioned index default view does not supply a
compression default in the reviewed reference. `DBA_LOBS.RETENTION` is numeric.
The default and member views report a retention mode. These are separate
observations. Each row from 12.1 onward records the executing session's
`CON_ID`, which identifies the observation context. It does not enumerate
all PDBs.

## Version selection

The table lists documented projection differences. Static selector and
decoder tests use exact numeric examples. Native execution and driver
qualification must be recorded independently for each observed release,
login, deployment, and container state.

| Numeric release | Field and scope differences | Oracle Database Reference |
| --- | --- | --- |
| 9.2 | Table base and table members unavailable. Table default compression available. Index subpartition compression unavailable. Index and index partition supported. LOB base has IN_ROW and numeric RETENTION, with no PARTITIONED or TABLESPACE_NAME projection. LOB default and members omit SecureFile fields and retention. | [9iR2 view index](https://docs.oracle.com/cd/B10501_01/server.920/a96536/toc.htm) |
| 10.1 | Table base adds COMPRESSION. Table members and index subpartition still unavailable. LOB base adds PARTITIONED and TABLESPACE_NAME. | [10gR1 view index](https://docs.oracle.com/cd/B14117_01/server.101/b10755/toc.htm) |
| 10.2 | Same selected fields as 10.1. | [10gR2 view index](https://docs.oracle.com/cd/B19306_01/server.102/b14237/toc.htm) |
| 11.1 | Table methods and table member settings, index subpartition compression, and SecureFile LOB properties available. The LOB default projection also preserves DEF_PCTVERSION. | [11gR1 view index](https://docs.oracle.com/cd/B28359_01/server.111/b28320/toc.htm) |
| 11.2 | Same selected fields as 11.1. | [11gR2 view index](https://docs.oracle.com/cd/E11882_01/server.112/e40402/toc.htm) |
| 12.1 | All listed scopes with executing CON_ID. | [12cR1 view index](https://docs.oracle.com/database/121/REFRN/toc.htm) |
| 12.2 | Same selected fields as 12.1. | [12cR2 Reference](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/ALL_LOBS.html) |
| 18 | Same selected fields as 12.1. | [18c Reference](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/ALL_LOBS.html) |
| 19 | Same selected fields as 12.1. | [19c Reference](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_LOBS.html) |
| 21 | Same selected fields as 12.1. | [21c Reference](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/ALL_LOBS.html) |
| 23 and 23ai | Same selected fields as 12.1. | [23ai Reference](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/ALL_LOBS.html) |
| 23.26 (26ai) | Same selected fields as 12.1. Product branding alone is insufficient version evidence. | [26ai Reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_LOBS.html) |

## Native qualification

The Windows amd64 probe used Go 1.27.5, go-oracle-session v0.28.3 and the
released go-ora V2 driver v2.9.0. It verified both connected PDBs as OPEN
READ WRITE before reading the storage views.

| Runtime | Connection role | Observed tables | Observed indexes | Other storage scopes |
| --- | --- | ---: | ---: | --- |
| Oracle 19.3.0.0.0 PDB | SYSDBA | 18 | 46 | Completed empty |
| Oracle Autonomous 23.26.4.1.0 PDB | ADMIN | 18 | 46 | Completed empty |

Each connection verified all eleven scopes for two selected owners, matching
the independent dictionary row counts and counts of populated compression
and IN_ROW values. Both sessions closed. The selected owners returned no
LOB or partition rows. The native probe therefore verifies those selectors
and their empty outcome. Populated LOB values, composite flags, legacy
projections, scope rejection and transport failures are covered by focused
tests. Other releases and login combinations remain unqualified natively.
