# Resource Manager CPU and caging observations

`containers.ResourceCPUSamples` observes `GV$RSRCPDBMETRIC`. It retains the
reporting `INST_ID`, the view's `CON_ID`, the observer's `SOURCE_CON_ID`, civil
begin and end times, `INTSIZE_CSEC`, `PLAN_NAME`, `NUM_CPUS` and
`PLAN_SEQUENCE` (Oracle `SEQUENCE#`). Dates are whole-second Gregorian civil
values without a timezone. The interval size is in hundredths of a second.
Counts and sequence are exact decimal text or SQL NULL. Both CPU selectors
require a row CON_ID of at least 1. The root reads Oracle-visible container
rows, while the current-container selector admits only the connected
container's samples. Whole-CDB CON_ID 0 rows are outside the CPU sample
projection. The caging history reader separately retains permitted CON_ID 0
rows.

`containers.ResourcePlanCagingHistory` observes `GV$RSRC_PLAN_HISTORY` on the
same caller-admitted scope. It retains the reporting instance, plan sequence,
ID, name, start and end and raw `INSTANCE_CAGING`. Oracle uses an end time of
NULL for a current history entry. Modern queries select global `CON_ID=0` rows
and rows from the observer's own container, preserving the two IDs separately.
On 11g the two fields are absent from the result. A PDB can legitimately see no
global history on its existing lease.

Oracle describes a caged sample's `NUM_CPUS` as the interval's `CPU_COUNT` and
an uncaged sample's count as CPUs in the system. A history flag of `ON` or
`OFF` is explicit. SQL NULL, an unrecognized flag, absent matching history
and a denied read leave caging unestablished. A container-local history row
identifies its recorded scope.

Oracle resets the plan sequence on each instance restart. Relating a sample to
history requires the same database, member, startup generation and sequence,
with applicable container scope and interval dates. The caller can independently
observe member startup using `instances.ReadMemberStartup` on an admitted
handle. A matching number alone cannot establish continuity between reads.
The SDK retains raw evidence and leaves correlation, current configuration
and connection ownership to the caller.

## Release and access coverage

| Numeric family | CPU sample selection | Caging selection |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1 | Unsupported | Unsupported |
| 11.2.0.1 or unknown 11.2 patch set | Unsupported | Unsupported |
| 11.2.0.2 through 11.2.0.4 | Unsupported | Non-CDB with container columns omitted |
| 12.1.0.1 and 12.1.0.2 | Unsupported | Root, connected container or non-CDB |
| 12.2.0.1, 18c and 19c | Root or connected container | Root, connected container or non-CDB |
| 21c, numeric 23c/23ai and 26ai | Root or connected container | Root or connected container |

Oracle documents the caging flag beginning in 11.2.0.2 in the
[11.2 history reference](https://docs.oracle.com/cd/E11882_01/server.112/e40402/dynviews_2161.htm).
The [11.1 history](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_2152.htm)
and [10.2 history](https://docs.oracle.com/cd/B19306_01/server.102/b14237/dynviews_2069.htm)
lack the flag. The [12.1 history reference](https://docs.oracle.com/database/121/REFRN/GUID-05D2B9CA-FAB0-4B97-8AFB-193EF974420C.htm)
includes the container field. The CPU projection begins with the documented
[12.2 metric](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-RSRCPDBMETRIC.html).
The selections were also reviewed against 18c, 19c, 21c, 23c and 26ai references.
Read the [19c metric](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-RSRCPDBMETRIC.html),
[19c history](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-RSRC_PLAN_HISTORY.html),
[26ai metric](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-RSRCPDBMETRIC.html)
and [26ai history](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-RSRC_PLAN_HISTORY.html)
for the interval and plan contracts.

The caller supplies an eligible OPEN handle with required view visibility.
Privileges, role, deployment and container visibility determine the accessible
rows. Successful empty, unavailable and failed reads are distinct. Complete
describes transport of the visible result. Selector and decoder fixtures cover
the matrix statically.

## Native read-only qualification

Both readers completed on each directly connected SYSTEM session using
go-oracle-session v0.28.0 with default V2. All four sessions were on OPEN
READ WRITE primaries, reporting instance 1. The PDBs were also READ WRITE.

| Observed release | Connected container | CPU sample rows | Caging history rows |
| --- | --- | ---: | ---: |
| 19.32.0.0.0 | CDB$ROOT (1) | 2 | 9 |
| 19.32.0.0.0 | PDB (3) | 1 | 5 |
| 23.26.1.0.0 (26ai) | CDB$ROOT (1) | 2 | 9 |
| 23.26.1.0.0 (26ai) | PDB (3) | 1 | 5 |

Each root CPU read returned rows for container IDs 1 and 3. Each direct PDB
read returned its own container ID in both views. Each root history returned
observer-local rows. All observed CPU rows reported `NUM_CPUS=32`, and all
visible history flags were `OFF`. These are independent observations from the
sample and history sources. Native `ON`, global history rows, RAC member
coverage and other version/account combinations remain unqualified.

The existing `ResourceSamples` and `ResourceUsage` projections retain their
schemas and behavior. Both additive readers use read-only SELECT statements.
