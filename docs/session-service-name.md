# Executing-session service name

Issue #237 exposes the service name reported by the executing session. The
source is `SYS_CONTEXT('USERENV','SERVICE_NAME')` from `DUAL`, with the alias
`SERVICE_NAME`. The caller supplies an independently observed numeric Oracle
release and an admitted handle. The fact executes a single query.

`identity.SessionServiceNameStatement` and `DecodeSessionServiceName` support
callers already executing reviewed SQL. `ReadSessionServiceName` uses the
caller's complete bounded reader. `SessionServiceNameRows` returns the caller's
native cursor. `SessionServiceNameJSON` independently consumes a bounded cursor.
All paths preserve original text and SQL NULL. A successful empty result and a
row containing SQL NULL are distinct. Multiple rows fail decoding and JSON
validation. The provenance scope is `executing_session_service_name`.

This value describes the executing session. Listener registration, reachability
and the configured route require their own evidence. Clusterware and Oracle
Restart registration and ZDM deployment type remain operator-supplied facts.

## Release selection and qualification

Oracle references checked on 2026-11-29. The same `DUAL` projection is selected
from 10.1 onward for reviewed numeric families. Oracle AI Database 26ai uses its
observed numeric 23 release.

| Numeric family | Oracle reference and static selection | Native SQL and driver qualification |
| --- | --- | --- |
| 9.2 | Unsupported before SQL. Oracle's documented context list omits the attribute. [9.2](https://docs.oracle.com/cd/A97385_01/server.920/a96540/functions122a.htm) | Outside selection. |
| 10.1, 10.2 | Select the attribute. Static cases cover 10.1.0.5.0, 10.2.0.1.0 and 10.2.0.5.0. [10.1](https://docs.oracle.com/cd/B13789_01/server.101/b10759/functions150.htm) [10.2](https://docs.oracle.com/cd/B19306_01/server.102/b14200/functions165.htm) | Unexecuted. |
| 11.1, 11.2 | Same projection. Static cases cover 11.1.0.7.0 and 11.2.0.4.0. [11.1](https://docs.oracle.com/cd/B28359_01/server.111/b28286/functions172.htm) [11.2](https://docs.oracle.com/cd/E11882_01/server.112/e41084/functions184.htm) | 11.2.0.2.0 returned a value through local SQL*Plus as SYSDBA on a READ WRITE non-CDB, primary, member 1. Network driver qualification remains pending for this fixture. |
| 12.1, 12.2 | Same projection. Static cases cover 12.1.0.1.0, 12.1.0.2.0 and 12.2.0.1.0. [12.1](https://docs.oracle.com/database/121/SQLRF/functions199.htm) [12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/sqlrf/SYS_CONTEXT.html) | Unexecuted. |
| 18 | Same projection. Static case 18.4.0.0.0. [18](https://docs.oracle.com/en/database/oracle/oracle-database/18/sqlrf/SYS_CONTEXT.html) | Unexecuted. |
| 19 | Same projection. Static cases 19.3.0.0.0 and 19.33.0.1.0. [19](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_CONTEXT.html) | 19.32.0.0.0 READ WRITE PDB as SYSTEM, primary, member 1. Independent Oracle SQL and released go-oracle-session v0.25.1 V2 agreed. Candidate borrowed rows, bounded JSON and owned Read matched. |
| 21 | Same projection. Static case 21.3.0.0.0. [21](https://docs.oracle.com/en/database/oracle/oracle-database/21/sqlrf/SYS_CONTEXT.html) | Unexecuted. |
| 23c, 23ai, 26ai | Same projection. Static cases 23.2.0.0.0, 23.9.0.25.07 and 23.26.4.0.0. [23](https://docs.oracle.com/en/database/oracle/oracle-database/23/sqlrf/SYS_CONTEXT.html) [26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/SYS_CONTEXT.html) | 23.26.1.0.0 READ WRITE PDB as SYSTEM, primary, member 1. Independent Oracle SQL and released go-oracle-session v0.25.1 V2 agreed. Candidate borrowed rows, bounded JSON and owned Read matched. |

The caller admits the intended login, database state, container and executing
member before issuing the fact. Non-CDB, CDB root, PDB, OPEN, MOUNT, RAC and
account or privilege variants require their own native evidence.
