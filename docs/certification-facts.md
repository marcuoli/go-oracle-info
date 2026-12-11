# Certification dictionary and session facts

These facts read the caller-admitted OPEN connection. The Oracle account
needs SELECT visibility on the indicated DBA or dynamic view. The DBA
dictionary scopes to the connected container. The SDK does not substitute an
ALL or USER view after an access error. A completed empty selection describes
the admitted scope, and an unavailable or failed selection supplies no rows
for comparison.

| Fact | Oracle source and result |
| --- | --- |
| Constraints | DBA_CONSTRAINTS returns exact owner, table, name, type, STATUS and VALIDATED. Enforcement and validation stay independent. Owner is required. An optional exact table narrows the query. |
| Index usability | DBA_INDEXES supplies the index level and its PARTITIONED flag. Oracle defines its STATUS for nonpartitioned indexes. DBA_IND_PARTITIONS supplies the partition and COMPOSITE flag. DBA_IND_SUBPARTITIONS supplies the actual parent and child. Each level has its own raw STATUS. Unprojected and SQL NULL columns stay distinct. |
| Synonyms | DBA_SYNONYMS supplies the exact owner, synonym, declared target owner/name, and nullable DB_LINK. The literal PUBLIC is an explicit separate owner selection. It does not resolve a target, follow synonym chains, or open a link. |
| Session counts | V$SESSION on the connected member groups all Oracle-visible session types by nullable username, documented service, raw status, type, and documented container. Counts are exact positive decimal text. Root admits Oracle-visible rows and direct PDB and non-CDB reads are limited to their own CON_ID where available. The result carries source container independently. The caller admits and verifies the reporting member and container, including for an empty result. |
| Declared link validity | DBA_DB_LINKS projects OWNER, DB_LINK and raw VALID. The existing inventory query and shapes stay intact. Oracle documents YES and NO. SQL NULL and unrecognized values remain raw. The dictionary flag supplies no reachability result. The SDK does not open links, read credentials, or query the remote destination. |

## Oracle release selection

The four scoped dictionary selectors use their documented columns across the
reviewed numeric Oracle families. The DBA view descriptions reference the
corresponding ALL layouts. The versions below are selector evidence and static
test cases. Native execution and privilege qualification are separate.

| Numeric version | Constraints, index levels and synonyms | Grouped sessions | Declared link VALID |
| --- | --- | --- | --- |
| 9.2 | Standard dictionary columns | Username, raw status and type. Service and container columns omitted. | Unsupported before SQL |
| 10.1, 10.2 | Standard dictionary columns | Adds SERVICE_NAME. Container columns omitted. | Unsupported before SQL |
| 11.1, 11.2 | Standard dictionary columns | Same as 10g. | Unsupported before SQL |
| 12.1, 12.2 | Standard dictionary columns | Adds raw and source CON_ID. | Unsupported before SQL |
| 18 | Standard dictionary columns | Same as 12c. | Oracle documents VALID from 18c. |
| 19, 21 | Standard dictionary columns | Same as 12c, with account and member scope. | Oracle documents VALID. |
| Numeric 23, including 23c/23ai and 23.26 (26ai) | Standard dictionary columns | Same projection in the CDB architecture. | Oracle documents VALID. |

The session reader reports one member. A member the caller did not admit or
observe supplies no count. Other accounts, closed PDBs, and partial CDB/RAC
visibility require their own coverage. None of these reads changes grants,
database settings, or fixture state.

Oracle reference sources checked December 10, 2026:

- [9.2 reference](https://docs.oracle.com/cd/B10501_01/server.920/a96536/toc.htm), [10.1 reference](https://docs.oracle.com/cd/B13789_01/server.101/b10755/toc.htm), [10.2 reference](https://docs.oracle.com/cd/B19306_01/server.102/b14237/toc.htm), [11.1 reference](https://docs.oracle.com/cd/B28359_01/server.111/b28320/toc.htm), and [11.2 reference](https://docs.oracle.com/cd/E11882_01/server.112/e40402/toc.htm).
- [12.1 reference](https://docs.oracle.com/database/121/REFRN/toc.htm), [12.2 reference](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/), [18 reference](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/), [19 reference](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/), [21 reference](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/), and [26ai reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/).
- [Constraint flags](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_CONSTRAINTS.html), [index status](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_INDEXES.html), [partition status](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_PARTITIONS.html), [subpartition status](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_SUBPARTITIONS.html), and [declared synonym targets](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_SYNONYMS.html).
- [9.2 V$SESSION](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch3171.htm), [10.1 V$SESSION](https://docs.oracle.com/cd/B13789_01/server.101/b10755/dynviews_2073.htm), [12.1 V$SESSION](https://docs.oracle.com/database/121/REFRN/GUID-28E2DC75-E157-4C0A-94AB-117C205789B9.htm), and [26ai V$SESSION](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-SESSION.html).
- [18 DB links](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/ALL_DB_LINKS.html), [19 DB links](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_DB_LINKS.html), [21 DB links](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/ALL_DB_LINKS.html), and [26ai DB links](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_DB_LINKS.html).

## Read-only Oracle observations

The native checks used Go 1.27.5 and the released default V2 session driver.
The fixtures were already OPEN READ WRITE. The queries were read-only.
Instance and container admission was checked on the same session before and
after each set of reads.

| Observed release and role | Connected scope | Observation |
| --- | --- | --- |
| 19.3.0.0.0, SYSDBA | PDB | Constraint enforcement and validation combinations, whole indexes, partition rows, complete empty subpartitions, 11,521 PUBLIC synonyms, complete empty declared link flags, and two session groups. |
| 19.32.0.0.0, SYSTEM | Root and direct PDB | Both scopes returned constraints, whole indexes, partitions, private and PUBLIC synonyms, and local session groups. Subpartitions and selected declared link flags were complete empty. |
| 23.26.1.0.0, SYSTEM | Root and direct PDB | Both scopes returned constraints, whole indexes, partitions, private and PUBLIC synonyms, and local session groups. Subpartitions and selected declared link flags were complete empty. |
| 23.26.4.1.0, Autonomous ADMIN | Direct PDB | Scoped constraints, whole indexes, partitions, complete empty subpartitions, one declared link flag of YES, and one local session group. The complete PUBLIC synonym read matched the independent count of 33,475. A 25,000-row transport bound returned a capacity error with zero published rows. |

The querying sessions observed zero open links before and after their reads.
This control covers the querying session. Positive subpartition and remote
synonym rows, a native dictionary NO flag, older releases, other privilege
profiles, and full RAC member coverage remain unqualified. Static tests cover
projected NULLs, remote declarations, dictionary NO, and omitted fields.
