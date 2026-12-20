# Structural evidence for database objects

Use `objects.ObjectStructureOptions` to select one owner and one scope in the connected dictionary. The caller supplies an admitted reader and its observed numeric release. The SDK binds the owner, compares it using binary collation and checks it again when decoding. Every row carries the local container number as `SOURCE_CON_ID`. Keep that number with its own endpoint. Equal numbers across two databases do not establish a relationship.

## Dictionary projections

Each statement reads one SYS view. The identity columns below become `OWNER` and `OBJECT_NAME`. The links describe the corresponding ALL view in the Oracle Database Reference. Each listed field keeps its dictionary spelling in the rowset. A selected SQL NULL remains distinct from a field absent from the projection.

| Scope in objects | Source | Identity columns | Other dictionary fields |
| --- | --- | --- | --- |
| `StructureObjectOrigins` | [DBA_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_OBJECTS.html) | OWNER, OBJECT_NAME | OBJECT_TYPE, SUBOBJECT_NAME, GENERATED, SECONDARY, EDITION_NAME |
| `StructureTableLayouts` | [DBA_PART_TABLES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_PART_TABLES.html) | OWNER, TABLE_NAME | PARTITIONING_TYPE, SUBPARTITIONING_TYPE, PARTITION_COUNT, PARTITIONING_KEY_COUNT, SUBPARTITIONING_KEY_COUNT, REF_PTN_CONSTRAINT_NAME, INTERVAL, AUTOLIST |
| `StructureTableMembers` | [DBA_TAB_PARTITIONS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_PARTITIONS.html) | TABLE_OWNER, TABLE_NAME | PARTITION_NAME, PARTITION_POSITION, SUBPARTITION_COUNT, COMPOSITE, INTERVAL, HIGH_VALUE_LENGTH, HIGH_VALUE |
| `StructureTableSubmembers` | [DBA_TAB_SUBPARTITIONS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_SUBPARTITIONS.html) | TABLE_OWNER, TABLE_NAME | PARTITION_NAME, SUBPARTITION_NAME, SUBPARTITION_POSITION, HIGH_VALUE_LENGTH, HIGH_VALUE |
| `StructurePartitionKeys` | [DBA_PART_KEY_COLUMNS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_PART_KEY_COLUMNS.html) | OWNER, NAME | OBJECT_TYPE, COLUMN_NAME, COLUMN_POSITION |
| `StructureSubpartitionKeys` | [DBA_SUBPART_KEY_COLUMNS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_SUBPART_KEY_COLUMNS.html) | OWNER, NAME | OBJECT_TYPE, COLUMN_NAME, COLUMN_POSITION |
| `StructureIndexLayouts` | [DBA_PART_INDEXES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_PART_INDEXES.html) | OWNER, INDEX_NAME | TABLE_NAME, LOCALITY, ALIGNMENT, PARTITIONING_TYPE, SUBPARTITIONING_TYPE, PARTITION_COUNT, PARTITIONING_KEY_COUNT, SUBPARTITIONING_KEY_COUNT |
| `StructureIndexMembers` | [DBA_IND_PARTITIONS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_PARTITIONS.html) | INDEX_OWNER, INDEX_NAME | PARTITION_NAME, PARTITION_POSITION, SUBPARTITION_COUNT, COMPOSITE, HIGH_VALUE_LENGTH, HIGH_VALUE |
| `StructureIndexSubmembers` | [DBA_IND_SUBPARTITIONS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_SUBPARTITIONS.html) | INDEX_OWNER, INDEX_NAME | PARTITION_NAME, SUBPARTITION_NAME, SUBPARTITION_POSITION, HIGH_VALUE_LENGTH, HIGH_VALUE |
| `StructureIndexColumns` | [DBA_IND_COLUMNS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_COLUMNS.html) | INDEX_OWNER, INDEX_NAME | TABLE_OWNER, TABLE_NAME, COLUMN_NAME, COLUMN_POSITION, DESCEND |
| `StructureIndexExpressions` | [DBA_IND_EXPRESSIONS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_IND_EXPRESSIONS.html) | INDEX_OWNER, INDEX_NAME | TABLE_OWNER, TABLE_NAME, COLUMN_POSITION, COLUMN_EXPRESSION |
| `StructureConstraintColumns` | [DBA_CONS_COLUMNS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_CONS_COLUMNS.html) | OWNER, CONSTRAINT_NAME | TABLE_NAME, COLUMN_NAME, POSITION |
| `StructureConstraintDefinitions` | [DBA_CONSTRAINTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_CONSTRAINTS.html) | OWNER, CONSTRAINT_NAME | TABLE_NAME, CONSTRAINT_TYPE, GENERATED, R_OWNER, R_CONSTRAINT_NAME, DELETE_RULE, DEFERRABLE, DEFERRED, INDEX_OWNER, INDEX_NAME, ORIGIN_CON_ID, SEARCH_CONDITION |
| `StructureIdentitySequences` | [DBA_TAB_IDENTITY_COLS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_IDENTITY_COLS.html) | OWNER, TABLE_NAME | COLUMN_NAME, GENERATION_TYPE, SEQUENCE_NAME |
| `StructureVirtualColumns` | [DBA_TAB_COLS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_COLS.html) | OWNER, TABLE_NAME | COLUMN_NAME, HIDDEN_COLUMN, USER_GENERATED, VIRTUAL_COLUMN, DATA_TYPE, DEFAULT_LENGTH, DATA_DEFAULT |
| `StructureAuxiliaryTables` | [DBA_TABLES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TABLES.html) | OWNER, TABLE_NAME | IOT_TYPE, IOT_NAME, NESTED, SECONDARY |
| `StructureNestedStorage` | [DBA_NESTED_TABLES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_NESTED_TABLES.html) | OWNER, TABLE_NAME | PARENT_TABLE_NAME, PARENT_TABLE_COLUMN |
| `StructureMaterializedViewLogs` | [DBA_MVIEW_LOGS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_MVIEW_LOGS.html) | LOG_OWNER, LOG_TABLE | MASTER |
| `StructureSecondaryObjects` | [DBA_SECONDARY_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_SECONDARY_OBJECTS.html) | SECONDARY_OBJECT_OWNER, SECONDARY_OBJECT_NAME | INDEX_OWNER, INDEX_NAME, SECONDARY_OBJDATA_TYPE |

The object projection covers tables, indexes, LOBs, their partition and subpartition objects, sequences, triggers, materialized views and views. The auxiliary projection restricts tables to IOT-related, nested or secondary entries. The virtual column projection excludes ordinary column defaults. Relationships such as identity sequence ownership, nested storage and a log's master are explicit. Keep the physical names for diagnostics.

* Check the parent object, edition, local scope, ordered keys and partitioning method before interpreting bounds or positions. A position can change after partition maintenance. For interval tables, Oracle reports a fixed `PARTITION_COUNT` of 1048575. Count the actual member observations separately. For hash layouts, verify the declared cardinality and every position in the relevant parent before using an ordinal. A generated flag concerns its own dictionary row. A name prefix cannot establish provenance.
* A local index follows its table layout. A global index has its own keys and partition bounds. Resolve [LOB ownership](table-structure.md#lob-ownership) using the base column and dictionary member relationships before examining [storage attributes](storage-settings.md).
* Interpret a referenced constraint through its referenced owner and key. An unresolved reference, an inaccessible predicate, conflicting candidates or a different origin container can prevent identification. Keep duplicate candidates. Never execute expressions from the dictionary.
* Each LONG is projected last. The bound and virtual expression projections include `HIGH_VALUE_LENGTH_UNIT` and `DEFAULT_LENGTH_UNIT` respectively. Both use the same [character set and length checks](table-structure.md#table-definitions-and-keys) as the per-table reader. A length marked `UNVERIFIED` does not prove completeness. The caller must qualify the driver's full LONG transport for expressions and predicates without a published byte length.

## Release selection and qualification

The following selection applies separately to every scope above. Existing per-table, storage and name provenance APIs keep their respective release contracts.

| Observed family | Selection for these projections | Documentation |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | Unsupported before execution | Outside this connected-container contract |
| 12.1, 12.2, 18 | Unsupported before execution | No legacy projection defined |
| 19 | Exact fields listed above | Oracle Database Reference 19c |
| 21 | Same projection | [Oracle Database Reference 21c](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/) |
| 23 including 23ai and 23.26 | Same projection | The 23 links redirect to the [26ai reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/). Earlier 23 RUs require separate native evidence. |

No special RU boundary is assumed. Marketing names and an unrecognized numeric family cannot select SQL. Static statement and decoding tests cover release dispatch, identities, raw expressions, SQL NULLs and rejected evidence. Documentation and static tests cannot establish native database, service, privilege or driver qualification.

## Reading and completion

`ObjectStructureStatement` returns SQL and arguments. `DecodeObjectStructure` validates a supplied result without asserting cursor completion. `ReadObjectStructure` returns a typed observation after a successful bounded read. `ObjectStructureRows` lends the native cursor to the caller, who must check both iteration and close errors. `ObjectStructureJSON` owns the cursor and validates the complete envelope before publication. A successful empty observation establishes only that the selected view returned no visible rows. Failed or over-limit observations cannot establish absence.
