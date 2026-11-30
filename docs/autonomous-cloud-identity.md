# Autonomous Database Cloud Identity

Use the typed `identity.ReadCloudIdentity` selector with an admitted reader, or
use its caller-owned cursor or bounded JSON companion on an already connected
OPEN Autonomous Database PDB. The SQL intersects the visible row with the
current PDB ID. One row with optional fields set to SQL NULL differs from zero
rows. Connection configuration, selecting an OCI resource and deciding which
features to enable belong to the caller.

The identity columns include the database name, OCIDs, region, deployment type,
workload, availability domain, compute and storage settings, and documented
network and tool metadata. Object and array metadata retain Oracle's returned
JSON text when it fits the SQL projection. Session user, SYSDBA state,
protocol, service and open mode document the scope at query time. Values vary
with service, deployment, settings and access. Treat infrastructure, tenant and
network data as caller-private.

| Oracle release family | SQL selector |
| --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1, 12.2, 18c | Unsupported before SQL. |
| 19c | Initial selector admits only 19.33.0.1.0. Oracle describes the Cloud Identity metadata at the service level. |
| 21c, 23c/23ai, 26ai | Unsupported before SQL until separately qualified. |

An existing read-only observation on 19.33.0.1.0 confirmed the current OPEN PDB
and its Serverless deployment using the `CLOUD_IDENTITY` projection. Each
optional field remains independently nullable. The Resource Principal and
OCI resource views have separate access policies.

[Oracle Serverless tenancy details](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/autonomous-database-support-ocid.html) ·
[Oracle Dedicated tenancy details](https://docs.oracle.com/en/cloud/paas/autonomous-database/dedicated/adbaa/obtain-tenancy-details.html) ·
[Oracle Serverless client errors](https://docs.oracle.com/en/cloud/paas/autonomous-database/serverless/adbsb/v-client-errors.html)


## Serverless application table and partition scans

The separate objects.TableAccessStats reader uses DBA_TABLE_ACCESS_STATS on a
caller-confirmed OPEN Serverless PDB. Its initial numeric release is
19.33.0.1.0. All other releases fail before SQL. Oracle excludes
Oracle-maintained schemas from the DBA view. The source reports counts since
the reporting instance started. It also preserves the owner, table, nullable
partition and reporting instance. Each row includes the connected PDB ID.

The bound is 1,000 rows. An extra sentinel row returns a capacity error in
the typed or bounded JSON read. Raw cursor callers own their iteration and
limits. Do not use this count to fill optimizer statistics or live table
counts. [Oracle scan-count observations](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/scancount-tracking-views.html)
