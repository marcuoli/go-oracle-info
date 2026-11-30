# Autonomous Database grant candidates

Use the opt-in object and column grant APIs on a caller-admitted direct
Autonomous Database PDB. The caller supplies a numeric Oracle release and
establishes the scope on the query's existing lease. The selectors do not
infer Autonomous Database from a connection string, service name, account
name or Oracle version. Admission does not assert a Serverless or Dedicated
deployment model. The existing classified object, column, PUBLIC and role
membership APIs keep their original projections and selection.

| Request | Participants used for selection |
| --- | --- |
| Named grant | Recorded grantor and grantee. The owner remains available as context. |
| Exact PUBLIC grant | Owner and recorded grantor. PUBLIC remains a special grantee. |

A row stays eligible if at least one qualifying participant is classified as
application or unknown. It is excluded only if both qualifying participants
are positively classified as platform. Both directions between application and
platform principals remain visible. Unresolved grantors and unseen grantee
catalog entries remain candidates. The latter carry kind UNKNOWN and a SQL NULL
grantee maintenance flag. PUBLIC is selected explicitly through Names and keeps
its own kind and a SQL NULL grantee flag. Byte-exact owner and grantee filters
use bind variables. Oracle's GRANT ANY OBJECT PRIVILEGE behavior can record
the object owner as GRANTOR. The dictionary cannot identify the executor in
that case.

The recorded raw OWNER_ORACLE_MAINTAINED, GRANTOR_ORACLE_MAINTAINED and
GRANTEE_ORACLE_MAINTAINED flags remain nullable and unchanged. Positive raw
Y marks a known user or role as platform. The documented provider-provisioned
identities USER ADMIN, USER GGADMIN, and ROLE DS$ASSESSMENT_ROLE also classify
as platform when the raw flag is N or NULL. Data Safe provisions its role on
registration. The exact kind and case are required. Other known users or
roles with N classify as application. NULL, missing identities, and unfamiliar
flags remain unknown when no positive identity rule applies.

Use ClassifyAutonomousPrincipal and RetainAutonomousGrant for sealed evidence.
Supply the exact principal kind and name with its observed flag. Keep the
original dictionaries and role edges for other analyses. DBA_ROLE_PRIVS has no
grantor column. The classifier does not infer one, filter the role graph,
evaluate transitive or effective permissions, or classify readiness.

The statement, decoder, owned Read, native Rows and bounded JSON entry points
use the same scope, connected_container_dba_autonomous_grant_candidates.
Provenance retains the selected source and exact Owners and Names. A complete
empty result records an empty candidate selection visible on that lease.

## Release and scope qualification

| Numeric release | Candidate selector |
| --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | Unsupported before SQL |
| 12.1, 12.2, 18c, 21c | Unsupported before SQL |
| 19c | Documented dictionary columns. Native qualification covers the admitted 19.33.0.1.0 OLTP PDB below. |
| Numeric 23c, 23ai and 26ai | Same static dictionary projection for caller-admitted Autonomous scope. Native qualification remains separate. |

Oracle Database Reference documents the same object/column grant and principal
maintenance fields on the selected 19c and 26ai families. The gate uses numeric
19 or 23 with a five-part release, regardless of the product branding. Static
tests cover selection and the unsupported branches. A valid SQL projection
does not qualify another account, grant visibility, deployment placement or a
non-Autonomous database.

A read-only Oracle 19.33.0.1.0 OLTP connection as ADMIN observed an open
read-write PDB, CON_ID 62, reporting member 1. The deployment model was
unverified. The complete native named object selection returned 366
candidates. There were 29 positively application-related tuples and 337
unresolved candidates. All 37 unresolved grantor observations in the earlier
named selection remained visible. The left catalog join exposed 300
additional unresolved candidates. The PUBLIC object selection returned 18
positive tuples and 28 unresolved candidates. Both column selections
completed empty. The positive tuples matched independent saved evidence, and
the appended raw flags, including SQL NULL, agreed with the Oracle principal
catalogs. The approved fixture remained unchanged. No native 23/26ai
Autonomous, broader account/placement or RAC/PDB-fleet coverage is asserted.
- [ADB database versions](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/autonomous-provision.html)
- [Serverless ADMIN](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/autonomous-admin-user-roles.html)
- [Dedicated ADMIN](https://docs.oracle.com/en/cloud/paas/autonomous-database/dedicated/adbaa/access-control-within-autonomous-ai-database-on-dedicated.html)
- [GoldenGate provisioned account](https://docs.oracle.com/en/database/goldengate/core/26/coredoc/establish-ogg-creds-adb.html)
- [Data Safe provisioned role](https://docs.oracle.com/en-us/iaas/data-safe/doc/user-assessment-overview.html)
- [Oracle 19c object grants](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_TAB_PRIVS.html)
- [Oracle 19c column grants](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_COL_PRIVS.html)
- [Oracle 26ai object grants](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_TAB_PRIVS.html)
- [Oracle 26ai column grants](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_COL_PRIVS.html)
- [Oracle SQL GRANT](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/GRANT.html)
