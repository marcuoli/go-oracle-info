# Tablespace names for read-only encryption evidence

`database.ReadTablespaceNames` reads the Oracle `V$TABLESPACE` fixed view as
`SYS.V_$TABLESPACE` on the caller's admitted OPEN session. The lookup is a
separate dataset from `ReadEncryptedTablespaces`. Each read has independent
completion and errors. `TablespaceNamesStatement`, `DecodeTablespaceNames`,
`TablespaceNamesRows`, and `TablespaceNamesJSON` share one projection.

The selector returns `TS#` as `TABLESPACE_ID`, `NAME` as `TABLESPACE_NAME`, and
the executing `INST_ID`. In 12.1 and later families it also returns raw view
`CON_ID` and the session's `OBSERVER_CON_ID`. The connected account needs
visibility of the fixed view. A completed empty inventory and SQL NULL values
are valid observations. Legacy container fields are unprojected. A native
cursor is caller-owned. The JSON path consumes a separate cursor and publishes
only complete bounded results.

Use the same admitted physical lease and scope when pairing with encryption
evidence. Match the executing member, exact source container and tablespace ID,
after checking the observer scope. On pre-12.1 non-CDB reads, match the executing
member and tablespace ID with both container fields unprojected. In a root
observation, keep source container zero distinct from every concrete container.
Leave missing, ambiguous or NULL names unresolved and preserve the original
encryption row. Two reads on the same session are separate observations.

| Numeric release | Oracle source | Selection |
| --- | --- | --- |
| 9.2 | [Reference](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch3220.htm#1127743) | Non-CDB only, no container fields |
| 10.1 | [Reference](https://docs.oracle.com/cd/B14117_01/server.101/b10755/dynviews_2135.htm#sthref3536) | Non-CDB only, no container fields |
| 10.2 | [Reference](https://docs.oracle.com/cd/B19306_01/server.102/b14237/dynviews_2156.htm#i1420852) | Non-CDB only, no container fields |
| 11.1 | [Reference](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_3093.htm#i1420852) | Non-CDB only, no container fields |
| 11.2 | [Reference](https://docs.oracle.com/cd/E11882_01/server.112/e40402/dynviews_3100.htm#i1420852) | Non-CDB only, no container fields |
| 12.1 | [Reference](https://docs.oracle.com/database/121/REFRN/GUID-E6BF227D-CFAA-43EB-A7C9-F0AF293FDEC0.htm) | Non-CDB, root or current PDB |
| 12.2 | [Reference](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-TABLESPACE.html) | Non-CDB, root or current PDB |
| 18 | [Reference](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/V-TABLESPACE.html) | Non-CDB, root or current PDB |
| 19 | [Reference](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-TABLESPACE.html) | Non-CDB, root or current PDB |
| 21 | [Reference](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/V-TABLESPACE.html) | Root or current PDB |
| 23 and 26ai (numeric 23.26) | [Reference](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/V-TABLESPACE.html) redirects to the [26ai reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-TABLESPACE.html) | Root or current PDB |

The non-CDB predicate on 12.1 through 19 requires both source and observer
container zero. Root requires observer one and retains every visible source
container. Current PDB requires the source to equal the observer and the
observer to exceed two. The caller establishes OPEN state and exact connection,
role, container type and any cross-member coverage. An unsupported version or
scope fails before SQL. Static selector and transport tests cover these release
families independently of live Oracle and driver qualification.
