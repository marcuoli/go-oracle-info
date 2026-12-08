# SQL-traced sessions

`performance.ReadTracedSessions` reports current rows from `V$SESSION` whose
`SQL_TRACE` flag is `ENABLED`. It runs a single SELECT on the caller-admitted
connection. Results include reporting instance, SID, SERIAL#, nullable username
and the status flags for waits and bind tracing. These flags describe collection
settings. The read retrieves no SQL text, bind values, file paths or trace
contents.

In an admitted CDB root, the result covers Oracle-visible rows on the connected
instance. In a directly connected PDB it only admits rows from that PDB. From
12.1 onward, the raw row `CON_ID` and the observer's `SOURCE_CON_ID` identify
their respective scopes. A non-CDB observer has ID 0. Both container fields are
omitted on older supported releases.

The observation is point in time and local to one member. The caller owns
admission and RAC coverage, including independently verifying the reporting
scope for an empty result. An empty completed read is distinct from a denied,
unsupported or failed read. Global trace configurations, database events and
historical traces describe separate evidence.

| Numeric release | Documented selector | Static checks | Native qualification |
| --- | --- | --- | --- |
| [9.2](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch3171.htm), [10.1](https://docs.oracle.com/cd/B13789_01/server.101/b10755/dynviews_2073.htm) | Unsupported, no fact query | Yes | Outside this contract |
| [10.2](https://docs.oracle.com/cd/B19306_01/server.102/b14237/dynviews_2088.htm), [11.1](https://docs.oracle.com/cd/B28359_01/server.111/b28320/dynviews_3016.htm), [11.2](https://docs.oracle.com/cd/E11882_01/server.112/e40402/dynviews_3016.htm) | Session trace flags, instance and session identity | Yes | Pending |
| [12.1](https://docs.oracle.com/database/121/REFRN/GUID-28E2DC75-E157-4C0A-94AB-117C205789B9.htm), [12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-SESSION.html), [18](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/V-SESSION.html), [19](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-SESSION.html) | Adds row and observer container identity | Yes | 19.32 root and direct PDB, see below |
| [21](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/V-SESSION.html), [numeric 23 including 26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-SESSION.html) | Same projection, CDB visibility | Yes | 23.26.1 root and direct PDB, see below |

The static checks cover selector and result contracts. Native qualification
used ordinary
SYSTEM with default V2 on four independently admitted OPEN READ WRITE
Oracle sessions:

| Observed version | Container | Instance | Enabled rows |
| --- | --- | ---: | ---: |
| 19.32.0.0.0 | CDB$ROOT (1) | 1 | 0 |
| 19.32.0.0.0 | GG19 (3) | 1 | 0 |
| 23.26.1.0.0 (26ai) | CDB$ROOT (1) | 1 | 0 |
| 23.26.1.0.0 (26ai) | GG26 (3) | 1 | 0 |

All four received complete empty results. The admitted instance and container
were verified independently on the same connection before and after the read.
No trace was enabled during verification. A native positive trace observation,
RAC member coverage and other privilege and release combinations remain
unqualified.
