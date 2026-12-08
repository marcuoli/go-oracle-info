# Physical Oracle file inventories

The three [storage fact families](api-reference.md#storage) read independently
from a caller-admitted database session. Use a verified non-CDB or CDB root
where the database is mounted or open. Callers own admission and may require
OPEN. A PDB or unknown scope returns before the file query. Oracle 21c and
later admit CDB root only. The projection
does not switch containers or inspect the filesystem.

| Fact | Source and meaning |
| --- | --- |
| Control-file members | `V$CONTROLFILE` inventory with the exact visible member name, status, recovery-destination flag, block size and file size in blocks where the source supplies them. Oracle uses SQL NULL status for a valid member. |
| Block change tracking | `V$BLOCK_CHANGE_TRACKING` status, file name and size in bytes. A returned disabled row with no filename is a separate observation from an empty result or query failure. |
| Flashback log files | `V$FLASHBACK_DATABASE_LOGFILE` catalog names, log/thread/sequence numbers, bytes, first SCN, civil first time, and type where available. Inventory is limited to rows visible to the reporting session. |

The control-file member view describes physical member names visible to Oracle.
The `control_files` parameter remains configured input. `V$DATAFILE` and
`V$TEMPFILE` remain the control-file descriptions of other files.
FRA usage and flashback retention remain independently observed.

Each row retains the local reporting `INST_ID`. The multitenant layout
preserves the view's raw `CON_ID` and separately records the connected
`SOURCE_CON_ID`. A root row may report database-wide `CON_ID = 0`.
The source container must agree with caller admission when the result contains
rows. An empty result carries only the scope supplied by the caller. Visible
inventory establishes neither physical RAC coverage nor a common snapshot.
File sizes and SCNs retain exact decimal text. An omitted legacy column has
a nil typed pointer, a projected SQL NULL has its own value, and a complete
empty result remains empty. Unavailable or denied sources return an error.

## SQL compatibility

The archived and current Oracle Database Reference pages were checked for
each supported projection. Static selection fixtures cover each row below.
A first-time scope or server-family choice receives no native qualification
from these tests.

| Numeric family | Control-file projection | Block change tracking | Flashback log files |
| --- | --- | --- | --- |
| 9.2 | Name and status | Unsupported | Unsupported |
| 10.1, 10.2 | Adds recovery-destination flag | Status, filename, bytes | Unsupported |
| 11.1, 11.2.0.1 and 11.2 without positive patch-set evidence | Adds block size and file size in blocks | Same fields | Name, log/thread/sequence, bytes, first SCN and time |
| 11.2.0.2 and later 11.2 patch sets | Same fields | Same fields | Adds type |
| 12.1, 12.2 | Adds `CON_ID` | Adds `CON_ID` | Adds `CON_ID` |
| 18, 19, 21, 23 including 23.26 builds branded 26ai | Same as 12c | Same as 12c | Same as 12c |

The library projects `FIRST_TIME` at Oracle DATE's whole-second precision
as a Gregorian civil timestamp without a timezone. It uses
`LOG_NUMBER`, `THREAD_NUMBER`, `SEQUENCE_NUMBER` and `FIRST_CHANGE_SCN`
for Oracle's corresponding hash-suffixed source columns.

## Native qualification

A read-only Go 1.27.4 check through the default V2 connector queried an OPEN
READ WRITE 26ai primary at numeric release 23.26.1.0.0. The current
container was CDB$ROOT and the account was SYSTEM without SYSDBA.
`V$CONTROLFILE` returned one member with SQL NULL status, block size 16384,
1162 blocks, Oracle CON_ID 0 and source CON_ID 1. Block change tracking
returned one DISABLED row with SQL NULL filename, bytes and raw CON_ID. The
flashback file view completed with zero rows while FLASHBACK_ON was NO.
A PDB route independently failed the root preflight before any file query.

Application preview checks also observed one control-file member, one
disabled tracking row with nullable file metadata and an empty flashback
inventory on OPEN Oracle 19.32.0.0.0 and 23.26.1.0.0 roots as SYSTEM. The
three selected source statements for these releases match the qualified
SDK runtime. Native qualification remains open for older release families,
other accounts, non-CDB instances, managed services, mounted sessions and
positive flashback files. The checks used existing fixture state.

## Oracle references

- [9.2 V$CONTROLFILE](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch334.htm#1112101), [10.1 V$CONTROLFILE](https://docs.oracle.com/cd/B14117_01/server.101/b10755/dynviews_1049.htm), [10.2 V$CONTROLFILE](https://docs.oracle.com/cd/B19306_01/server.102/b14237/dynviews_1068.htm), [11.1 V$CONTROLFILE](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_1077.htm)
- [10.1 V$BLOCK_CHANGE_TRACKING](https://docs.oracle.com/cd/B14117_01/server.101/b10755/dynviews_1036.htm), [10.2 V$BLOCK_CHANGE_TRACKING](https://docs.oracle.com/cd/B19306_01/server.102/b14237/dynviews_1052.htm), [11.1 V$FLASHBACK_DATABASE_LOGFILE](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_1133.htm)
- [11.2 Reference](https://docs.oracle.com/cd/E11882_01/server.112/e40402/toc.htm), [11.2 V$FLASHBACK_DATABASE_LOGFILE patch-set footnote](https://docs.oracle.com/cd/E11882_01/server.112/e40402/dynviews_1145.htm), [12.1 Reference](https://docs.oracle.com/database/121/REFRN/toc.htm), [12.2 Reference](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/toc.htm), [18 Reference](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/toc.htm)
- [19c V$CONTROLFILE](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-CONTROLFILE.html), [19c V$BLOCK_CHANGE_TRACKING](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-BLOCK_CHANGE_TRACKING.html), [19c V$FLASHBACK_DATABASE_LOGFILE](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-FLASHBACK_DATABASE_LOGFILE.html)
- [21c Reference](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/toc.htm), [23ai Reference](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/toc.htm), [26ai Reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/toc.htm)
- [Oracle 21c non-CDB desupport](https://docs.oracle.com/en/database/oracle/oracle-database/21/upgrd/oracle-database-changes-deprecations-desupports.html)
