# Scoped table column lengths

`objects.ReadColumnLengths` reads visible table column declarations from
`SYS.DBA_TAB_COLUMNS` with membership in `SYS.DBA_TABLES`. The caller admits the
current container and dictionary privileges and supplies one exact owner and
an optional exact table. Quoted names retain their case. Oracle's
`DBA_TAB_COLUMNS` excludes system-generated hidden columns. This read neither
enumerates other containers nor reads application rows.

The result preserves each owner, table and column name, `DATA_TYPE`,
`DATA_TYPE_OWNER`, `DATA_LENGTH` in bytes, `CHAR_LENGTH` and `CHAR_USED`.
Oracle's raw character-length values and flags include SQL NULL when returned.
Multitenant-era projections also record the executing session's `CON_ID`.
Completed empty means no matching visible declarations in the selected scope.
Permission, transport, decoding, cancellation and budget failures retain
their error and publish no successful prefix. A pure decode does not assert
transport completion. Native Rows transfers cursor ownership to the caller.

`AboveStandardOnly` limits the projection to built-in `VARCHAR2` and
`NVARCHAR2` with `DATA_LENGTH` greater than 4,000 bytes and built-in `RAW`
with `DATA_LENGTH` greater than 2,000 bytes. These are Oracle's STANDARD byte
ceilings. The positive fact is a recorded declaration larger than that
ceiling. Stored values and DDL compatibility are separate questions,
especially for character-length semantics. This API does not read the
configured `MAX_STRING_SIZE` or infer its setting from an empty result.

## Oracle source applicability

The core projection uses the documented common layout of the
[ALL_TAB_COLUMNS and DBA_TAB_COLUMNS family](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_COLUMNS.html).
Oracle documents the [byte ceilings](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/MAX_STRING_SIZE.html)
and [built-in data type semantics](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/Data-Types.html).
The [time-zone columns source matrix](upgrade-readiness.md#columns-with-time-zone-aware-timestamp-types)
links the earlier dictionary references. Dictionary visibility and caller
privileges still apply to both views.

| Numeric release | Selected statement and static coverage | Native qualification |
|---|---|---|
| 9.2 | Common columns and table membership, without `CON_ID` | Unqualified |
| 10.1 and 10.2 | Common columns and table membership, without `CON_ID` | Unqualified |
| 11.1 and 11.2 | Common columns and table membership, without `CON_ID` | Unqualified |
| 12.1.0.1, 12.1.0.2 and 12.2 | Common columns and executing `CON_ID` | Unqualified |
| 18 | Common columns and executing `CON_ID` | Unqualified |
| 19 | Common columns and executing `CON_ID` | 19.3.0.0.0, OPEN READ WRITE direct PDB, SYSDBA |
| 21 | Common columns and executing `CON_ID` | Unqualified |
| 23 and 23ai | Common columns and executing `CON_ID` | Unqualified |
| 26ai (numeric 23.26) | Common columns and executing `CON_ID` | 23.26.4.1.0, OPEN READ WRITE Autonomous PDB, ADMIN without SYSDBA |

An unsupported numeric family is refused before query execution. A documented
projection or static selector test does not qualify a login, service or RU.

Native checks used the released Session V2 transport. Exact table
declarations agreed with a separate current-container dictionary query on
each endpoint. Exact-owner above-STANDARD reads agreed with independent
counts, and an absent-table control completed empty. The checked owners had
no declarations above the STANDARD ceilings. Positive threshold cases are
covered by static tests.
