# Table structure and LOB ownership

## Table definitions and keys

Choose an exact schema and table with TablePartitionOptions and select either partitions or subpartitions. TablePartitionDefinitions preserves each dictionary name, parent partition, position, partitioning and subpartitioning methods, and the raw HIGH_VALUE and dictionary HIGH_VALUE_LENGTH. The dictionary returns HIGH_VALUE as LONG where that column is documented. Oracle9i and 10g subpartition rows intentionally omit the bound and length columns. Use a reader qualified to transport the complete LONG and keep any failed read unavailable. TablePartitionKeys returns key names in dictionary ordinal order for the same selected level.

These facts use the connected dictionary. The underlying sources are DBA_PART_TABLES, DBA_TAB_PARTITIONS, DBA_TAB_SUBPARTITIONS, DBA_PART_KEY_COLUMNS and DBA_SUBPART_KEY_COLUMNS. Keep optimizer estimates and exact row counts in the separate statistics and count facts. An admitted successful empty result establishes that the selected view returned zero rows. Missing table access or an unsupported source requires its own evidence.

Oracle references [table partitioning methods](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_PART_TABLES.html), [partitions](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_PARTITIONS.html), [subpartitions](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TAB_SUBPARTITIONS.html), [partition keys](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_PART_KEY_COLUMNS.html), [subpartition keys](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_SUBPART_KEY_COLUMNS.html).

A projected bound carries the original Oracle dictionary length and its validation mode. The SDK rejects incomplete AL32UTF8 text using its UTF-8 byte length. Other database character sets retain the bound and length with the UNVERIFIED length unit. [Oracle USERENV character set](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_CONTEXT.html)

## LOB ownership

LOBOwnership joins the connected dictionary relationships in DBA_LOBS, DBA_LOB_PARTITIONS and DBA_LOB_SUBPARTITIONS for one exact table. Each row distinguishes the table and column from physical data and index names and member names. A column-level row for a partitioned LOB gives the base identity. Inspect actual allocation independently through Segments. Join a subpartition to its parent through the dictionary LOB partition name. Keep an unresolved parent as SQL NULL and retain competing mappings for the caller to evaluate. Oracle9i omits the PARTITIONED flag. Dedicated member views still contribute ownership evidence. For numeric 12 and later, SourceContainer records the connected container identifier.

Oracle references [LOB columns](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_LOBS.html), [LOB partitions](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_LOB_PARTITIONS.html), [LOB subpartitions](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_LOB_SUBPARTITIONS.html).

## Qualification

Use a verified OPEN connection in the selected container with access to the documented DBA views. The SDK accepts admitted numeric release families and keeps query and transport failures attributable to the source. The Oracle reference review covered 12 release families from 9.2 through numeric 26ai. Unit tests verify static selection, exact identity, bounds and ordinals, nullable and ambiguous LOB relationships, cancellation, and atomic JSON. Native SQL and Go driver qualification are independent, including complete LONG transport, real partition and subpartition fixtures, and conventional and Autonomous visibility.
