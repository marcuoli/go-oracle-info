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

## Constraint and index name provenance

`objects.ReadConstraintNameProvenance` takes the existing `ConstraintsRequest`.
It reads the same exact owner and optional table and returns the existing flags
alongside raw `DBA_CONSTRAINTS.GENERATED`, `INDEX_OWNER`, and `INDEX_NAME`.
Oracle documents `GENERATED NAME` and `USER NAME`. For constraints on
data use case domains, the 26ai flag refers to the dictionary
`CONSTRAINT_NAME`. Oracle documents the separate `DOMAIN_CONSTRAINT_NAME`
as the user-specified domain name.

`objects.ReadIndexNameProvenance` reads the exact index owner and returns the
top-level status and partitioned flag alongside raw `DBA_INDEXES.GENERATED`,
base object owner and name, index type, and uniqueness. Oracle documents
`Y` and `N` for the name flag. The base object can be owned by a different
schema or be a cluster. Partition rows join through index owner and name.
Subpartition rows also retain the exact parent partition name. The partition
and subpartition readers retain their existing projections.

Both additions provide Statement, Decode, native Rows, and bounded JSON
companions. The legacy readers retain their selections and result shapes.
A projected SQL NULL keeps its Null flag. An unfamiliar non-NULL value keeps
its raw text. Unsupported versions fail before SQL. An Oracle failure retains
its diagnostic and supplies no successful result. A completed empty read
reports complete transport in the selected scope.

The exact backing index reference can link records from the same admitted
dictionary. Cross-database structural matching needs comparable definitions.
The [selected-object DDL reader](certification-evidence.md#application-definitions)
can supply exact application DDL when the account has access.

## PUBLIC synonym maintenance

Use the additive `objects.ReadPublicSynonymMaintenance` on the caller's
admitted OPEN connection with SELECT visibility on SYS.DBA_SYNONYMS and SYS.DBA_OBJECTS.
It reads the exact PUBLIC declaration and independent visible metadata for
the synonym object and its immediate local target. An optional exact
`TargetOwner` restricts the declaration's target owner. The existing synonym
inventory and projections stay available.

The declaration retains its owner, name, target owner and name, DB_LINK, and
ORIGIN_CON_ID when projected. ORIGIN_CON_ID belongs to the declaration. The
target evidence describes what is visible in the executing connection's
dictionary. The selector skips the object lookup for remote or incomplete
targets and preserves their declarations. It never opens a link or follows a
synonym chain. Subobjects and package/type bodies do not count as target
matches.

For each lookup, a zero match count means no matching object is visible.
A count greater than one is ambiguous. Only a unique match supplies an
object type and raw maintenance flag. A skipped target carries a SQL NULL
count. Both maintenance flags and declaration origin are optional projected
columns. SQL NULL and unfamiliar non-NULL flags keep their source values.
A completed empty result is distinct from an unsupported selector or
a failed Oracle read. The bounded JSON reader publishes only complete
results. Native Rows returns the caller's actual cursor.

| Numeric Oracle family | PUBLIC synonym selection |
| --- | --- |
| 9.2 | Declaration and visible object identity/type/count |
| 10.1 and 10.2 | Same legacy fields |
| 11.1 and 11.2 | Same legacy fields |
| 12.1 with no confirmed patch set or 12.1.0.1 | Same legacy fields |
| 12.1.0.2 and later 12.1 patch sets | Adds declaration origin and both maintenance flags |
| 12.2, 18c, 19c and 21c | Same expanded fields |
| Numeric 23c, 23ai and 26ai (23.26.x) | Same expanded fields |
| Other numeric families or unparsed version | Unsupported before SQL |

The matrix records dictionary applicability and selector coverage. Qualify
actual account visibility and execution separately. Oracle documents the DBA
layouts through ALL_SYNONYMS and ALL_OBJECTS.

- [Oracle 9.2 synonyms](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch2141.htm) and [objects](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch290.htm).
- [Oracle 12.1 synonyms](https://docs.oracle.com/database/121/REFRN/GUID-DCDB52FF-8339-4EDE-B36A-2E12AFE25D33.htm) and [objects](https://docs.oracle.com/database/121/REFRN/GUID-AA6DEF8B-F04F-482A-8440-DBCB18F6C976.htm).
- [Oracle 26ai synonyms](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_SYNONYMS.html), [objects](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_OBJECTS.html) and [valid synonym target types](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/CREATE-SYNONYM.html).

Read-only Go SDK qualification on Oracle 19.3.0.0.0 and Autonomous
23.26.4.1.0 used OPEN READ WRITE direct PDB sessions. Each complete
declaration inventory and its visible immediate object evidence matched
independent dictionary reads on the same session. The comparison included
declarations without a visible object, an exact bounded target owner, and a
complete empty owner selection. Both sessions closed and the collection
opened no database links. Native evidence covers those two connection
profiles.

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

The name provenance selectors use the same numeric admission as the original
dictionary readers. The projected fields were checked in Oracle's 9.2, 10.1,
10.2, 11.1, 11.2, 12.1, 12.2, 18c, 19c and 21c references and the current
26ai reference. Oracle redirects its 23 reference pages to the 26ai reference.
The selectors are statically checked for numeric 23 releases, including 23.26.
Numeric version admission is independent of native execution and account grants.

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

## Native qualification of name provenance

The default V2 session driver in go-oracle-session v0.28.2 completed both
name provenance reads on two direct OPEN READ WRITE PDB profiles. Read-only
controls in sample application schemas and an Oracle-maintained dictionary
owner exposed the raw generated and user-named cases.

| Numeric release and account | Generated and user-named constraints | Generated and user-named indexes | Matching generated and user-named backing indexes |
| --- | ---: | ---: | ---: |
| 19.3.0.0.0, SYSDBA | 65 and 98 | 313 and 96 | 23 and 29 |
| 23.26.4.1.0, Autonomous ADMIN | 41 and 94 | 6 and 70 | 1 and 25 |

Both profiles preserved the existing constraint and index projections, returned
constraints with SQL NULL backing references, and completed empty reads for an
absent owner. The sampled partition and subpartition reads completed empty.
The sessions closed with their original account, instance and PDB identity
verified before and after collection. These runs leave positive child linkage,
native NULL name flags, other accounts, and other releases unqualified. Tests
cover a projected SQL NULL name flag and unfamiliar raw values.
