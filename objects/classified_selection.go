package objects

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/classification"
)

// A classified selection narrows an admitted scope. It never substitutes an
// empty list for an explicit allowlist (empty means automatic discovery).
type classifiedSelection struct {
	major                int
	userFlag, objectFlag bool
	excluded             []string
}

func classifySelection(c classification.Context) (*classifiedSelection, error) {
	major, userFlag, objectFlag, err := c.Release()
	if errors.Is(err, classification.ErrUnsupportedVersion) {
		return nil, ErrUnsupportedVersion
	}
	if err != nil {
		return nil, ErrInvalidRequest
	}
	names, err := classification.InternalUserNames(c)
	if err != nil {
		return nil, err
	}
	names = append(names, "PUBLIC")
	if len(names) > MaxStatisticsOwners {
		return nil, ErrInvalidRequest
	}
	return &classifiedSelection{major, userFlag, objectFlag, names}, nil
}

// Both maintenance columns are required to give the six object
// projections identical positive application scope.
func classifiedObjectSelection(c classification.Context) (*classifiedSelection, error) {
	selected, err := classifySelection(c)
	if err != nil {
		return nil, err
	}
	if !selected.userFlag || !selected.objectFlag {
		return nil, ErrUnsupportedVersion
	}
	return selected, nil
}

func binaryKey(expr string) string { return "NLSSORT(" + expr + ", 'NLS_SORT=BINARY')" }

func exactMatch(left, right string) string {
	return left + "=" + right + " AND " + binaryKey(left) + "=" + binaryKey(right)
}

// Keep owner and object predicates inside the source query. Filtering a
// completed count or a ranked sample can hide every admissible row.
func (c *classifiedSelection) ownerPredicate(owner string, args *[]any) string {
	binds := make([]string, len(c.excluded))
	for i, name := range c.excluded {
		*args = append(*args, name)
		binds[i] = binaryKey(":" + strconv.Itoa(len(*args)))
	}
	predicate := binaryKey(owner) + " NOT IN (" + strings.Join(binds, ",") + ")"
	if c.userFlag {
		predicate += " AND EXISTS (SELECT 1 FROM SYS.DBA_USERS u WHERE " + exactMatch("u.USERNAME", owner) + " AND " + binaryKey("u.ORACLE_MAINTAINED") + "=" + binaryKey("'N'") + ")"
	}
	return predicate
}

// Statistics identities use TABLE, PARTITION and SUBPARTITION. Check the
// parent and the selected child, never an unrelated same-name index or view.
func (c *classifiedSelection) statisticsPredicate(args *[]any) string {
	filter := c.ownerPredicate("s.OWNER", args)
	if !c.objectFlag {
		return filter
	}
	object := "EXISTS (SELECT 1 FROM SYS.DBA_OBJECTS o WHERE " + exactMatch("o.OWNER", "s.OWNER") + " AND " + exactMatch("o.OBJECT_NAME", "s.TABLE_NAME") + " AND " + binaryKey("o.ORACLE_MAINTAINED") + "=" + binaryKey("'N'") + " AND "
	return filter + " AND " + object + "o.OBJECT_TYPE='TABLE' AND o.SUBOBJECT_NAME IS NULL)" +
		" AND (s.PARTITION_NAME IS NULL OR " + object + "o.OBJECT_TYPE='TABLE PARTITION' AND " + exactMatch("o.SUBOBJECT_NAME", "s.PARTITION_NAME") + ") )" +
		" AND (s.SUBPARTITION_NAME IS NULL OR " + object + "o.OBJECT_TYPE='TABLE SUBPARTITION' AND " + exactMatch("o.SUBOBJECT_NAME", "s.SUBPARTITION_NAME") + ") )"
}

func (c *classifiedSelection) narrowObjects(p datasetSelection, boundary string) (datasetSelection, error) {
	predicate := c.ownerPredicate("o.OWNER", &p.args) + " AND " + binaryKey("o.ORACLE_MAINTAINED") + "=" + binaryKey("'N'")
	// Fail closed if a future change to the underlying projection moves a
	// clause. Never return the unfiltered statement under classified provenance.
	fields, tail, ok := strings.Cut(p.sql, " FROM DBA_OBJECTS WHERE ")
	if !ok {
		return datasetSelection{}, ErrInvalidRequest
	}
	where, suffix, ok := strings.Cut(tail, boundary)
	if !ok {
		return datasetSelection{}, ErrInvalidRequest
	}
	p.sql = fields + " FROM SYS.DBA_OBJECTS o WHERE (" + where + ") AND " + predicate + boundary + suffix
	p.provenance.Scope = "classified_" + p.provenance.Scope
	p.provenance.OracleMaintainedFilter = true
	p.excludedOwners = slices.Clone(c.excluded)
	return p, nil
}

// selectedOwners admits only explicit application owners. Older sources can
// report exact owner scope, never a positive dictionary maintenance flag.
func selectedOwners(c classification.Context, owners ...string) (*classifiedSelection, error) {
	plan, err := classifySelection(c)
	if err != nil {
		return nil, err
	}
	if len(owners) == 0 {
		return nil, ErrInvalidRequest
	}
	for _, owner := range owners {
		if _, err := QuoteIdentifier(owner); err != nil || slices.Contains(plan.excluded, owner) {
			return nil, ErrInvalidRequest
		}
	}
	return plan, nil
}
