# Oracle account and object classification

Use `classification.ClassifyUser` for users and schemas, `ClassifyRole` for
roles and `ClassifyObject` for object ownership. Supply raw `session.Value`
inputs from one endpoint. Retain them separately from the returned class,
reason, catalog version and evidence reference. A missing flag is unknown.
Never reconstruct an unavailable flag as N.

## Context and decisions

Use a separate `classification.Context` for each admitted database and
container. Capture the observed numeric release. Set `Autonomous` only for
independently confirmed Autonomous service on 19.x or 23.26.x. Service model,
location, hardware, RAC and Data Guard role alone establish no exceptions.
`Components` accepts exact usernames with a same-scope reference to verified
installation or upgrade evidence. It is caller evidence, never autodetection.
Keep references suitable for their intended audience.

* Dictionary Y identifies an internal principal. Exact predefined users
  and roles on legacy releases, SYS and SYSTEM on modern releases, confirmed
  component accounts and service-specific exceptions also establish internal
  ownership. A positive exception survives a dictionary N.
* Autonomous accounts and roles use the exact, case-sensitive list shared
  with [grant selection](autonomous-grant-candidates.md), including the user
  `RMAN$CATALOG`. User and role namespaces are separate. A name prefix,
  common-user syntax or generated name is insufficient. Preserve PUBLIC
  separately. Mixed grants keep their existing participant rules.
* A supported modern N without an exception identifies an application
  principal. Unknown flags and legacy catalog misses remain unverified.
  Keep unverified candidates for explicit review.
* An object's own Y or an internal owner establishes an internal object.
  For a modern application owner require object N to establish an application
  object. A NULL or unseen flag cannot verify application status.
* Retain the original classifier and decision inputs for historical replay.
  The existing grants classifiers, V1 decoders, diagnostic inventories and
  unfiltered statistics and object entry points retain their previous scope.

## Query selection and ownership

`classification.UsersStatement` selects USERNAME from SYS.DBA_USERS and
`ObjectsStatement` selects OWNER, OBJECT_NAME, OBJECT_TYPE and SUBOBJECT_NAME
from SYS.DBA_OBJECTS. Both append ORACLE_MAINTAINED only when selected below.
`Names` optionally restricts the username or object name. Objects also requires
one or more exact `Owners`. Bind up to 1,000 values per list with binary
comparison. A nil flag pointer means omitted. A selected SQL NULL retains
a non-nil pointer with `Null` set.

Use `objects.ClassifiedObjectTotalsStatement` and the classified
ObjectInventory, ObjectIdentities, ObjectStatusDetails, InvalidObjects and InvalidDetails
selectors on explicitly admitted owners. This keeps grouped statuses, literal
N/A, SQL NULL, subobject identities and timestamp details in the same scope.
ObjectIdentities preserves SQL NULL object IDs and buffered limits.
ClassifiedInvalidDetailsResult adds explicit filter and completion provenance
to the same timestamp rows. All six selectors bound owner inputs to 128 UTF-8
bytes, independently of database character set and release-specific limits.
These restrict the source before counting or listing. Use
`objects.ClassifiedOldestStatisticsStatement` to apply the same exclusions
before ranking and limiting. The latter checks the table and each relevant
partition or subpartition by exact name and type when flags are available.
These application-only selections require visible N flags where supported.
The legacy sample requires a caller-verified allowlist even after exclusions.
A missing dictionary match cannot establish application status. Keep the raw
inventories for investigating coverage. A complete sample says nothing about
omitted or invisible rows. Preserve the input context alongside the result.

The caller admits an OPEN, same-container reader with appropriate privileges.
`Decode` validates supplied rows and cannot attest SQL execution or transport.
`Read` uses the caller's reference and bounded session result. `Rows` transfers
the native cursor and its iteration, close and budget responsibilities.
`JSON` consumes a separate cursor. A successful empty read is complete.
A denied, cancelled, malformed or over-budget read publishes no partial result.

## Release matrix

Reviewed 2026-12-19. Each row specifies static selection and fixture coverage.
Native execution and driver qualification are separate. No unlisted combination
is qualified by this matrix.

| Numeric family | User flag | Object flag | Classified statistics | Six classified object projections |
| --- | --- | --- | --- | --- |
| 9.2, 10.1, 10.2 | omitted | omitted | unsupported | unsupported |
| 11.1, 11.2 | omitted | omitted | explicit owners | unsupported |
| 12.1.0.1 | omitted | selected | explicit owners | unsupported |
| 12.1.0.2, 12.2, 18.x | selected | selected | automatic or explicit | explicit owners |
| 19.x, 21.x, 23.x including 23.26.x | selected | selected | automatic or explicit | explicit owners |

A major alone, an unspecified 12.1 patch set or brand-only 26ai does not
select SQL. The 12.1 [DBA_USERS](https://docs.oracle.com/database/121/REFRN/GUID-309FCCB2-2E8D-4371-9FC5-7F3B10E2A8C0.htm)
footnote starts the user flag at 12.1.0.2.
[ALL_OBJECTS](https://docs.oracle.com/database/121/REFRN/GUID-AA6DEF8B-F04F-482A-8440-DBCB18F6C976.htm)
documents the object flag separately without that footnote. Selection on
12.1.0.1 remains a documentary judgment pending native evidence. A source
failure never initiates a less restrictive retry.

See [legacy accounts](legacy-predefined-accounts.md), [legacy roles](legacy-predefined-roles.md),
[grant compatibility](classified-grants-compatibility.md), [statistics](oldest-statistics.md),
[19c account management](https://docs.oracle.com/en/database/oracle/oracle-database/19/dbseg/managing-security-for-oracle-database-users.html)
and the Oracle Database Reference for the selected fields.

* 12.2 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/ALL_OBJECTS.html)
* 18 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/ALL_OBJECTS.html)
* 19 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_OBJECTS.html)
* 21 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/ALL_OBJECTS.html)
* 23 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/23/refrn/ALL_OBJECTS.html)
* 26 [DBA_USERS](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_USERS.html) and [ALL_OBJECTS](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_OBJECTS.html)

Oracle redirects the 23 references to the 26 documentation. This does not establish native coverage of either release.
