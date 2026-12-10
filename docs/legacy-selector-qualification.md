# Legacy fact selector qualification

The SDK selects a static, read-only projection from the observed numeric release and the caller's admitted scope. Checked 2026-12-10. The table records the static selection. Native coverage follows separately.

| Observed release family | Database NLS | Database options | Default temporary tablespace | Session authentication | ADR entries | ADR counts | RMAN autobackup | Legacy PDB SPFILE |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 9.2 | Read | Read | Legacy | Unsupported | Unsupported | Unsupported | Unsupported | Unsupported |
| 10.1 | Read | Read | Legacy | Unsupported | Unsupported | Unsupported | Unsupported | Unsupported |
| 10.2 | Read | Read | Legacy | Read with numeric version | Unsupported | Unsupported | Unsupported | Unsupported |
| 11.1, 11.2 | Read | Read | Legacy | Read | Read | Read | Unsupported | Unsupported |
| 12.1.0.1 | Read | Read | Container | Read | Read | Read | Unsupported | Unsupported |
| 12.1.0.2 | Read | Read | Container | Read | Read | Read | Read | Opt-in root corroboration |
| 12.2.0.1, 18c, 19c | Read | Read | Container | Read | Read | Read | Read | Unsupported |
| 21c, 23ai, 26ai (numeric 23.26) | Read | Read | Container | Read | Read | Read | Root only | Unsupported |

- Database NLS selects PARAMETER AS NAME and VALUE from NLS_DATABASE_PARAMETERS. Database options select PARAMETER and VALUE from V$OPTION. The temporary tablespace projection selects the exact DEFAULT_TEMP_TABLESPACE property from DATABASE_PROPERTIES and adds the executing CON_ID on 12c and later. [Oracle9i NLS_DATABASE_PARAMETERS](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch2453.htm#1317607) · [V$OPTION](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch3127.htm#1119234) · [DATABASE_PROPERTIES](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch2183.htm#1306418)
- [Session authentication](session-authentication.md) uses the six USERENV aliases through SYS.DUAL. The release-aware selector needs 10.2 for the six-attribute projection on 10g. [Oracle 10g Release 2 SYS_CONTEXT](https://docs.oracle.com/cd/B19306_01/server.102/b14200/functions165.htm#i1038176) · [Oracle 26ai SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/SYS_CONTEXT.html)
- ADR entries use a bounded time window with a row limit. The ordering includes the originating timestamp, partition and record ID. Counts use the same view and time boundary and group by the original message type and level. The executing session needs access to V$DIAG_ALERT_EXT. Direct diagnostic SQL in the preceding source audit returned ORA-00942 on 9.2.0.8.0 and 10.2.0.1.0. The current SDK selector rejects both releases before SQL. [Oracle 12.2 V$DIAG_ALERT_EXT](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-DIAG_ALERT_EXT.html) · [Oracle 18c V$DIAG_ALERT_EXT](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/V-DIAG_ALERT_EXT.html)
- [RMAN autobackup](rman-control-file-autobackup.md) uses V$RMAN_CONFIGURATION, restricts the setting name and the executing container, and projects NAME, VALUE, CON_ID and SOURCE_CON_ID. The opt-in SYS.PDB_SPFILE$ reader keeps its exact numeric 12.1.0.2.0 predicate. Later releases need positive corroboration against a known explicit clause before widening the fallback.

## Native execution

SQL*Plus executed the selected statements with local SYSDBA on OPEN READ WRITE primary fixtures. The 12c and newer fixtures used CDB roots. Counts are row counts. A dash indicates no execution. All seven fixtures returned to their original stopped state.

| Numeric version | NLS | Options | Default temp | Authentication | ADR entries | ADR counts | RMAN |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 9.2.0.8.0 | 20 | 47 | 1 | — | — | — | — |
| 10.2.0.1.0 | 20 | 54 | 1 | 1 | — | — | — |
| 11.2.0.2.0 | 20 | 64 | 1 | 1 | 0 | 0 | — |
| 12.1.0.2.0 | 20 | 86 | 1 | 1 | 0 | 0 | 0 |
| 12.2.0.1.0 | 20 | 86 | 1 | 1 | 0 | 0 | 0 |
| 23.9.0.25.07 | 20 | 90 | 1 | 1 | 20 | 2 | 0 |
| 23.26.3.0.0 | 20 | 90 | 1 | 1 | 20 | 3 | 0 |

The Go SDK with the V2 driver completed NLS, options, default temporary tablespace, session authentication, ADR entries and ADR counts on OPEN READ WRITE Autonomous Serverless ADMIN PDBs at 19.33.0.1.0 and 23.26.4.1.0. Authentication returned one row with a SQL NULL proxy user on each. Both ADR queries completed with zero rows on each. The RMAN and legacy PDB SPFILE selectors rejected these PDB cases before SQL because of scope and version, respectively. Both sessions closed.

The lab results qualify exact versions, roles and scopes. The new legacy WSLC cases use SQL*Plus. Go decoding of populated ADR rows on the newly admitted 11g and 12c families remains unqualified. The compatible projection is statically checked on the remaining release families.
