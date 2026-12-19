# Optimizer statistics facts

The [statistics API](api-reference.md#statistics) reads from an already admitted
Oracle session. Each family provides statement selection, buffered decoding,
and borrowed rows and bounded JSON. Select families independently so a restricted
view or package call leaves other successful observations usable.

| Family | Oracle source and scope |
| --- | --- |
| Global preferences | `DBMS_STATS.GET_PARAM` on 10g, `DBMS_STATS.GET_PREFS` from 11g. An empty name list selects the reviewed defaults for the numeric release. An explicit list selects an exact subset. Oracle returns configured preference text, which can be SQL NULL. |
| Explicit table preferences | `DBA_TAB_STAT_PREFS` with a required exact owner and an optional exact table. Zero rows means no visible explicit rows for that selection. The reader reports Oracle's stored value and does not calculate effective table preferences. |
| Automatic collection | `DBA_SCHEDULER_JOBS` for `SYS.GATHER_STATS_JOB` on 10g. `DBA_AUTOTASK_CLIENT` for the exact optimizer-statistics client from 11g. The 10g layout includes `ENABLED` and `STATE`. The later layout includes `STATUS`. |
| Automatic execution history | `DBA_AUTO_STAT_EXECUTIONS`. The caller supplies an explicit UTC window (inclusive start and exclusive end, both at second precision), row limit and optional origin. The API returns the latest matching rows within that selection, with exact numeric text, UTC timestamps and SQL NULLs. |
| High-frequency preferences | `DBMS_STATS.GET_PREFS` for `AUTO_TASK_STATUS`, `AUTO_TASK_INTERVAL` and `AUTO_TASK_MAX_RUN_TIME`. Use a verified Autonomous or Exadata deployment, or explicitly request HighFrequencyObservationOnly for a read without an eligibility claim. Oracle documents both interval and maximum run time in seconds. |

The modern selectors project the executing session's container ID. That ID
identifies where the query ran. It carries no claim about the RAC member or
container that ran a historical task, root-to-PDB inheritance or fleet coverage.
A complete result means the selected cursor completed within its bounds. A
history result remains a bounded sample. SQL NULL, successful empty results,
unsupported release or scope, inaccessible sources and other failures stay distinct.

## SQL compatibility

SQL selection and decoder tests cover the families listed below. The lab table
records native Oracle execution through the typed Go reader independently. For
other release, role or container combinations, native SQL and driver
qualification remain open.

| Numeric release | Global preferences | Table preferences | Collection control | Execution history | High frequency |
| --- | --- | --- | --- | --- | --- |
| 9.2 | Unsupported | Unsupported | Unsupported | Unsupported | Unsupported |
| 10.1 / 10.2 | GET_PARAM, six names | Unsupported | SYS.GATHER_STATS_JOB | Unsupported | Unsupported |
| 11.1 / 11.2 | GET_PREFS, ten names | DBA_TAB_STAT_PREFS | DBA_AUTOTASK_CLIENT | Unsupported | Unsupported |
| 12.1 | GET_PREFS, ten names | DBA_TAB_STAT_PREFS | DBA_AUTOTASK_CLIENT | Unsupported | Unsupported |
| 12.2 / 18 | GET_PREFS, twenty names | DBA_TAB_STAT_PREFS | DBA_AUTOTASK_CLIENT | Unsupported | Unsupported |
| 19 | GET_PREFS, twenty names | Same view, documented privilege boundary at 19.28 | DBA_AUTOTASK_CLIENT | DBA_AUTO_STAT_EXECUTIONS | Verified deployment or explicit observation |
| 21 | GET_PREFS, twenty names | DBA_TAB_STAT_PREFS | DBA_AUTOTASK_CLIENT | DBA_AUTO_STAT_EXECUTIONS | Verified deployment or explicit observation |
| 23, including 23.26 builds branded 26ai | GET_PREFS, twenty names | DBA_TAB_STAT_PREFS | DBA_AUTOTASK_CLIENT | DBA_AUTO_STAT_EXECUTIONS | Verified deployment or explicit observation |

HighFrequencyObservationOnly retains its own provenance and never confirms a
deployment, license or running task. The zero value still rejects the request.
A caller can pass one name per request to retain other settings when one fails.
The same bounded SELECT, allowlist and container checks apply to either mode.
The version matrix covers static selection. The observation mode has fixture
coverage only, including 19.28 and 23.26. Live execution by release, login,
container and driver remains unqualified. The existing native results below
apply to the verified deployment path only.

Unsupported selectors return before issuing fact SQL. The supported 10g
`GET_PARAM` keys are `CASCADE`, `DEGREE`, `ESTIMATE_PERCENT`,
`GRANULARITY`, `METHOD_OPT` and `NO_INVALIDATE`. The 11g selection also
includes `AUTOSTATS_TARGET`, `INCREMENTAL`, `PUBLISH` and `STALE_PERCENT`.
The reviewed 12.2+ additions are listed in the source. Although the Oracle API
reference lists `WAIT_TIME_TO_UPDATE_STATUS`, both tested 19c environments
returned ORA-20001 for that key. The SDK excludes it from selection. At 19.28
Oracle documents additional privilege requirements for `DBA_TAB_STAT_PREFS`.
An admitted login can still encounter an Oracle access error. The SDK preserves
the failure and does not retry with a different privilege or scope.

## Read-only qualification

Go 1.27.4, Windows/amd64, default V2 session driver. All three profiles were
verified OPEN READ WRITE in their current PDB before the reads.

| Observed numeric release and login | Global | Explicit table | Collection | Last 30 days, bounded | High frequency |
| --- | ---: | ---: | ---: | ---: | --- |
| 19.3.0.0.0 conventional RAC, SYSDBA | 20 | 0 | 1 | 25 | Unsupported scope |
| 19.33.0.1.0 Autonomous OLTP, ADMIN | 20 | 0 | 1 | 0 | 3 |
| 23.26.1.0.0 conventional 26ai, SYSTEM | 20 | 0 | 1 | 22 | Unsupported scope |

All table observations were successful empty results on the selected exact
owner. Positive table rows and legacy layouts have fixture coverage only.
Root, mounted, non-CDB, Exadata high-frequency and older
installations were outside this native run. Borrowed cursor and JSON lifecycle
checks use test fixtures. The native run exercised the same selectors through
the SDK's typed buffered readers.

## Oracle references

- [10.1 DBMS_STATS](https://docs.oracle.com/cd/B14117_01/appdev.101/b10802/d_stats.htm) and [10.2 DBMS_STATS](https://docs.oracle.com/cd/B19306_01/appdev.102/b14258/d_stats.htm)
- [11.1 DBMS_STATS](https://docs.oracle.com/cd/B28359_01/appdev.111/b28419/d_stats.htm), [11.2 DBMS_STATS](https://docs.oracle.com/cd/E11882_01/appdev.112/e40758/d_stats.htm) and [the 11g job transition](https://docs.oracle.com/cd/E15586_01/install.1111/e15838/upgrade_em.htm)
- [12.1 DBMS_STATS](https://docs.oracle.com/database/121/ARPLS/d_stats.htm), [12.2 DBMS_STATS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/arpls/DBMS_STATS.html), [18 DBMS_STATS](https://docs.oracle.com/en/database/oracle/oracle-database/18/arpls/DBMS_STATS.html), [19 DBMS_STATS](https://docs.oracle.com/en/database/oracle/oracle-database/19/arpls/DBMS_STATS.html), [21 DBMS_STATS](https://docs.oracle.com/en/database/oracle/oracle-database/21/arpls/DBMS_STATS.html) and [26ai DBMS_STATS](https://docs.oracle.com/en/database/oracle/oracle-database/26/arpls/DBMS_STATS.html)
- [Table preferences](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_TAB_STAT_PREFS.html), [automatic task clients](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_AUTOTASK_CLIENT.html) and [automatic execution history](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_AUTO_STAT_EXECUTIONS.html)
- [Optimizer statistics and high-frequency collection](https://docs.oracle.com/en/database/oracle/oracle-database/19/tgsql/gathering-optimizer-statistics.html)
