# Selected certification evidence

## Application definitions

The metadata package captures one exact owner, type, and name selected by the
caller. The supported requests are TABLE, INDEX, CONSTRAINT, REF_CONSTRAINT,
VIEW, PROCEDURE, FUNCTION, PACKAGE_SPEC, PACKAGE_BODY, TYPE_SPEC, and TYPE_BODY.
Use REF_CONSTRAINT for a foreign key. Select package and type specifications
and bodies independently. Editioned definitions resolve in the caller's
connected edition. Callers admit an ordinary application object
and keep the returned unredacted definition in private evidence. A selected
object's text can itself contain literals or references. Capture never executes
that text, opens a database link, or reads a user or database-link definition.
The native CLOB and its Oracle length must agree with the complete UTF-8 result.
A budget or transport error publishes no prefix. Capture inherits existing
session transforms. Tablespace, directory, and trigger capture keep their
existing contracts.

## Profile limits and audit policy configuration

Profile limits select either one effective username-to-profile dictionary
assignment or one named profile. The result preserves the resource type,
resource name, and raw limit. Values such as DEFAULT, UNLIMITED, a named
password function, and SQL NULL remain distinct. This is configured evidence.
It does not establish resource enforcement or the effective inherited value.

Audit facts select exactly one source per request. Traditional statement
configuration and traditional privilege configuration use separate views.
Unified definitions and unified enablement use separate reads and are never
inferred from each other. A unified policy can be selected by one exact bound
name. Definitions include conditions and object identifiers where projected.
As with other raw catalog text, callers handle any sensitive literals as
private evidence. These readers neither collect audit events nor change policy
state. Legacy object audit options and audit-trail records are outside these
selectors.

The buffered audit read overrides the connection's default row ceiling when
the reader supports per-query options. A caller can set a specific row budget.
The byte budget and connection deadline still apply. Native Rows transfers the
cursor to the caller. JSON retains its separate serialization budgets.

## Critical table aggregates

Select one local application table, the exact dictionary names and expected
types of its columns, and one metric. The read checks the endpoint and
connected dictionary through the same caller-owned physical connection before
querying. Synonyms, external and hybrid tables, temporary tables, object columns,
and incompatible dictionary types do not qualify. Deadline and transport
limits remain caller-owned.

- Duplicate-key evidence returns the count of duplicate groups and the total
  rows in those groups. Oracle GROUP BY semantics apply, including grouped SQL
  NULLs and the table's character comparison semantics. Raw keys remain private.
- Monetary evidence gives row count, non-NULL count, and the exact Oracle NUMBER
  sum. A sum with no non-NULL value remains SQL NULL. Units and currency are
  caller-owned.
- Date-range evidence gives exact minima and maxima with whole DATE seconds or
  up to nine fractional timestamp digits. DATE and plain TIMESTAMP are civil
  values. TIMESTAMP WITH TIME ZONE is compared and formatted in UTC. An
  unsupported local-time-zone expression is not coerced.
- Daily or monthly Gregorian buckets use the same civil or UTC basis, shown as
  provenance. An existing group for NULL values remains a separate bucket.
  When a limit would truncate the group set the complete APIs return a
  capacity error.

A historical read binds an approved local SCN and confirms database identity,
incarnation, and container scope before execution. A user PDB also requires its
own current incarnation and begin-resetlogs SCN from V$PDB_INCARNATION.
Capture a local SCN or supply one previously captured for the same endpoint. Never reuse one endpoint's SCN
for the peer. An explicitly current read is statement-consistent and carries
no SCN. Flashback errors, including out-of-retention and changed definitions,
remain Oracle outcomes. A failed historical query does not retry against
current data. The check does not prevent concurrent renames or replace an
application's requirement to admit the intended local table.

## Oracle release selection

| Observed numeric family | Application DDL and profile limits | Audit configuration | Table metric and snapshot selection |
| --- | --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | DBMS_METADATA selected schema types and DBA_PROFILES/DBA_USERS | Traditional statement/privilege. Unified unsupported. | Ordinary visible local tables, optional local AS OF SCN. 9.2 uses database NAME. 10g onward uses DB_UNIQUE_NAME. No container projection. |
| 12.1 | Same bound selectors | Adds unified definitions and enablement using ENABLED_OPT and USER_NAME. INHERITED and entity type are omitted. | Adds current CON_ID, user-PDB GUID and PDB incarnation for historical reads. |
| 12.2, 18c, 19c, 21c | Same bound selectors | Unified definitions add INHERITED. Enablement uses ENABLED_OPTION, ENTITY_NAME and ENTITY_TYPE. Traditional facts remain independent. | Same multitenant projection. Exclude hybrid tables from 19c onward. |
| Numeric 23, including 23.26 for 26ai | Same bound selectors | Unified definitions and enablement. Deprecated traditional views can still report existing settings. | Same multitenant projection, subject to visibility, source access, and Flashback restrictions. |

Static selection and decoding do not establish native compatibility.
Managed ADB and a self-managed PDB can expose different dictionary or
Flashback privileges under their admitted accounts. An absent selected
object, unsupported source, denied read, successful empty read, and failure
remain distinct.

[Oracle9i DBMS_METADATA](https://docs.oracle.com/cd/B10501_01/appdev.920/a96612/d_metad2.htm)
and [Oracle9i SELECT](https://docs.oracle.com/cd/B10501_01/server.920/a96540/statements_103a.htm)
document the historical boundaries. See also the [12.1 policy definitions](https://docs.oracle.com/database/121/REFRN/GUID-D5F941B7-67B9-4936-8B00-8590FBBBF6DB.htm),
[12.1 policy enablement](https://docs.oracle.com/database/121/REFRN/GUID-31A07468-11E0-43AD-9A5D-71B5A5AA03C3.htm),
[19c DBA_PROFILES](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_PROFILES.html),
[19c DBMS_FLASHBACK](https://docs.oracle.com/en/database/oracle/oracle-database/19/arpls/DBMS_FLASHBACK.html),
[12.1 PDB incarnations](https://docs.oracle.com/database/121/REFRN/GUID-1EDD35B1-8D7B-4883-8C58-49006B791EFF.htm),
[19c hybrid table metadata](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_TABLES.html),
and [26ai policy enablement](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/AUDIT_UNIFIED_ENABLED_POLICIES.html).

## Native read-only qualification

| OPEN profile | Selected DDL | Profile and audit | Table metrics |
| --- | --- | --- | --- |
| Oracle 19.3.0.0.0, self-managed PDB, SYSDBA | Complete selected application table, its primary-key constraint, and backing index | 17 assigned profile rows, 2 unified enablement rows, 9 definition rows for one exact policy. Both traditional reads completed empty. | Local Flashback SCN verified duplicate groups, exact sum, date range, and 53 monthly groups against independent queries. |
| Oracle 23.26.4.1.0, Autonomous PDB, non-SYSDBA administrator | Complete corresponding selected SOE table, constraint, and index | 18 assigned profile rows, 14 unified enablement rows, 1 definition row for one exact policy. Both deprecated traditional views completed empty. | Independent local Flashback SCN verified all four metrics and 53 monthly groups. |

The unrestricted unified definition reads completed with 2,345 self-managed rows and
3,321 Autonomous rows, matching independent Oracle counts. On both fixtures an
explicitly requested 2,000-row budget returned a capacity error with zero
partial definitions. Application definitions remained private. The querying
sessions observed zero opened links before and after the checks, preserved the
approved inputs, and all closed.

Both same-PDB historical reads verified the current PDB incarnation and
begin-resetlogs SCN against an independent V$PDB_INCARNATION query, then
matched all four aggregates against independent reads at the local SCN.
A mismatched PDB incarnation was rejected before table metadata or data SQL.
The admitted tables reported non-hybrid metadata. No live hybrid table or
fixture change was used for the negative selector regression.

The view/package specification and foreign-key DDL paths, other releases,
other accounts and container scopes, timestamp/time-zone native cases, and
a native expired SCN remain unqualified. Static tests cover version selection,
typed and NULL values, snapshot scope, source failure, and bucket overflow.
