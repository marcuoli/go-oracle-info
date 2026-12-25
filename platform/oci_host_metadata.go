package platform

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// OCIHostMetadataState distinguishes admission, access and observation outcomes.
type OCIHostMetadataState string

const (
	OCIHostMetadataDisabled    OCIHostMetadataState = "disabled"
	OCIHostMetadataUnsupported OCIHostMetadataState = "unsupported"
	OCIHostMetadataDenied      OCIHostMetadataState = "denied"
	OCIHostMetadataUnavailable OCIHostMetadataState = "unavailable"
	OCIHostMetadataObserved    OCIHostMetadataState = "observed"
)

// OCIHostMetadataRequest opts in for an independently admitted OPEN session.
// InstanceID and ContainerID must come from that same session. Zero CON_ID is
// valid for a non-CDB. The application owns eligibility and session lifetime.
type OCIHostMetadataRequest struct {
	Enabled       bool
	OracleVersion string
	InstanceID    int
	ContainerID   int
	Reference     reference.Reference
}

// OCIHostMetadata is a scoped observation of the executing OCI Compute host.
type OCIHostMetadata struct {
	State       OCIHostMetadataState `json:"state"`
	Region      OCIRegionID          `json:"region,omitempty"`
	Shape       string               `json:"shape,omitempty"`
	InstanceID  int                  `json:"instance_id,omitempty"`
	ContainerID int                  `json:"container_id"`
}

// OCIHostMetadataExecutor is the existing Exec contract for an admitted
// physical session. Its OUT binds carry bounded scalar indexes, not resultsets.
type OCIHostMetadataExecutor interface {
	Exec(context.Context, session.Statement, session.ExecOptions) (sql.Result, error)
}

var (
	ErrOCIHostMetadataScope   = errors.New("invalid OCI host metadata admission or executing scope")
	ErrOCIHostMetadataRead    = errors.New("OCI host metadata execution or evidence failed")
	ErrOCIHostMetadataCleanup = errors.New("OCI host metadata session cleanup failed")
)

var ociHostRegions = func() []string {
	regions := make([]string, 0, len(ociRegions))
	for key := range ociRegions {
		regions = append(regions, string(key))
	}
	slices.Sort(regions)
	return regions
}()

// Use exact Oracle-published shape names. Do not export unrecognized HTTP text.
var ociHostShapes = []string{
	"VM.Optimized3.Flex",
	"VM.Standard.A1.Flex", "VM.Standard.A2.Flex",
	"VM.Standard.A4.Flex", "VM.Standard.A4.Ax.Flex",
	"VM.Standard.E2.1", "VM.Standard.E2.1.Micro", "VM.Standard.E2.2", "VM.Standard.E2.4", "VM.Standard.E2.8",
	"VM.Standard.E3.Flex", "VM.Standard.E4.Flex", "VM.Standard.E5.Flex",
	"VM.Standard.E6.Flex", "VM.Standard.E6.Ax.Flex",
	"VM.Standard3.Flex", "VM.Standard4.Ax.Flex",
}

// ValidOCIHostShape reports exact membership in the reader's reviewed VM shapes.
func ValidOCIHostShape(shape string) bool { return slices.Contains(ociHostShapes, shape) }

// OCIHostMetadataStatement returns the fixed block for an exact app allowlist.
// Call ReadOCIHostMetadata to supply admitted, bounded scalar inputs and outputs.
func OCIHostMetadataStatement() string { return ociHostMetadataBlock }

const ociHostMetadataBlock = `DECLARE
  expected_instance PLS_INTEGER := :instance_id;
  expected_container PLS_INTEGER := :container_id;
  regions VARCHAR2(4000) := :regions;
  shapes VARCHAR2(4000) := :shapes;
  actual_instance PLS_INTEGER;
  actual_container PLS_INTEGER;
  state_code PLS_INTEGER := 1; -- unavailable
  region_id PLS_INTEGER;
  shape_id PLS_INTEGER;
  proxy VARCHAR2(32767);
  exclusions VARCHAR2(32767);
  old_timeout PLS_INTEGER;
  old_response_check BOOLEAN;
  timeout_changed BOOLEAN := FALSE;
  response_check_changed BOOLEAN := FALSE;
  cleanup_failed EXCEPTION;

  PROCEDURE restore_settings IS
    failed BOOLEAN := FALSE;
  BEGIN
    IF response_check_changed THEN
      response_check_changed := FALSE;
      BEGIN
        SYS.UTL_HTTP.SET_RESPONSE_ERROR_CHECK(old_response_check);
      EXCEPTION WHEN OTHERS THEN failed := TRUE;
      END;
    END IF;
    IF timeout_changed THEN
      timeout_changed := FALSE;
      BEGIN
        SYS.UTL_HTTP.SET_TRANSFER_TIMEOUT(old_timeout);
      EXCEPTION WHEN OTHERS THEN failed := TRUE;
      END;
    END IF;
    IF failed THEN RAISE cleanup_failed; END IF;
  END;

  FUNCTION match_index(payload RAW, allowlist VARCHAR2) RETURN PLS_INTEGER IS
    start_pos PLS_INTEGER := 1;
    next_pos PLS_INTEGER;
    item_index PLS_INTEGER := 1;
    candidate RAW(64);
  BEGIN
    IF payload IS NULL THEN RETURN NULL; END IF;
    LOOP
      next_pos := INSTR(allowlist, '|', start_pos);
      IF next_pos = 0 THEN next_pos := LENGTH(allowlist) + 1; END IF;
      candidate := SYS.UTL_RAW.CAST_TO_RAW(SUBSTR(allowlist, start_pos, next_pos - start_pos));
      IF SYS.UTL_RAW.LENGTH(candidate) = SYS.UTL_RAW.LENGTH(payload)
         AND SYS.UTL_RAW.COMPARE(candidate, payload) = 0 THEN
        RETURN item_index;
      END IF;
      EXIT WHEN next_pos > LENGTH(allowlist);
      start_pos := next_pos + 1;
      item_index := item_index + 1;
    END LOOP;
    RETURN NULL;
  END;

  FUNCTION fetch_scalar(url VARCHAR2, allowlist VARCHAR2) RETURN PLS_INTEGER IS
    req SYS.UTL_HTTP.req;
    resp SYS.UTL_HTTP.resp;
    request_open BOOLEAN := FALSE;
    response_open BOOLEAN := FALSE;
    payload RAW(64);
    chunk RAW(65);
    total PLS_INTEGER := 0;
    amount PLS_INTEGER;
    code PLS_INTEGER;
    detail PLS_INTEGER;

    PROCEDURE close_http IS
    BEGIN
      IF response_open THEN
        response_open := FALSE;
        SYS.UTL_HTTP.END_RESPONSE(resp);
      ELSIF request_open THEN
        request_open := FALSE;
        SYS.UTL_HTTP.END_REQUEST(req);
      END IF;
    EXCEPTION WHEN OTHERS THEN RAISE cleanup_failed;
    END;
  BEGIN
    req := SYS.UTL_HTTP.BEGIN_REQUEST(url, 'GET', 'HTTP/1.1');
    request_open := TRUE;
    SYS.UTL_HTTP.SET_FOLLOW_REDIRECT(req, 0);
    SYS.UTL_HTTP.SET_PERSISTENT_CONN_SUPPORT(req, FALSE);
    SYS.UTL_HTTP.SET_COOKIE_SUPPORT(req, FALSE);
    SYS.UTL_HTTP.SET_HEADER(req, 'Authorization', 'Bearer Oracle');
    -- Oracle ends the request when GET_RESPONSE returns, even on exception.
    request_open := FALSE;
    resp := SYS.UTL_HTTP.GET_RESPONSE(req);
    response_open := TRUE;
    IF resp.status_code != 200 THEN
      IF resp.status_code IN (401, 403) THEN state_code := 2; END IF;
      close_http;
      RETURN NULL;
    END IF;
    BEGIN
      LOOP
        SYS.UTL_HTTP.READ_RAW(resp, chunk, 65 - total);
        amount := NVL(SYS.UTL_RAW.LENGTH(chunk), 0);
        IF amount = 0 OR total + amount > 64 THEN
          close_http;
          RETURN NULL;
        END IF;
        IF payload IS NULL THEN payload := chunk;
        ELSE payload := SYS.UTL_RAW.CONCAT(payload, chunk);
        END IF;
        total := total + amount;
      END LOOP;
    EXCEPTION WHEN SYS.UTL_HTTP.END_OF_BODY THEN NULL;
    END;
    close_http;
    RETURN match_index(payload, allowlist);
  EXCEPTION
    WHEN cleanup_failed THEN RAISE;
    WHEN OTHERS THEN
      code := SQLCODE;
      IF code = -29273 THEN
        BEGIN
          detail := SYS.UTL_HTTP.GET_DETAILED_SQLCODE;
        EXCEPTION WHEN OTHERS THEN detail := NULL;
        END;
      END IF;
      close_http;
      IF code IN (-1031, -24247) OR (code = -29273 AND detail IN (-1031, -24247)) THEN
        state_code := 2; -- denied by Oracle privileges or network ACL
      END IF;
      RETURN NULL;
  END;

  PROCEDURE observe IS
  BEGIN
    actual_instance := TO_NUMBER(SYS_CONTEXT('USERENV', 'INSTANCE'));
    actual_container := TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'));
    IF actual_instance IS NULL OR actual_container IS NULL
       OR actual_instance != expected_instance OR actual_container != expected_container THEN
      state_code := 4; -- wrong physical scope; no HTTP
      RETURN;
    END IF;
    SYS.UTL_HTTP.GET_PROXY(proxy, exclusions);
    IF proxy IS NOT NULL THEN RETURN; END IF;
    SYS.UTL_HTTP.GET_TRANSFER_TIMEOUT(old_timeout);
    SYS.UTL_HTTP.GET_RESPONSE_ERROR_CHECK(old_response_check);
    timeout_changed := TRUE;
    SYS.UTL_HTTP.SET_TRANSFER_TIMEOUT(2);
    response_check_changed := TRUE;
    SYS.UTL_HTTP.SET_RESPONSE_ERROR_CHECK(FALSE);
    region_id := fetch_scalar('http://169.254.169.254/opc/v2/instance/canonicalRegionName', regions);
    IF region_id IS NOT NULL THEN
      shape_id := fetch_scalar('http://169.254.169.254/opc/v2/instance/shape', shapes);
      IF shape_id IS NOT NULL THEN state_code := 3; END IF;
    END IF;
  END;
BEGIN
  BEGIN
    observe;
  EXCEPTION
    WHEN cleanup_failed THEN state_code := 5;
    WHEN OTHERS THEN state_code := 1;
  END;
  BEGIN
    restore_settings;
  EXCEPTION WHEN cleanup_failed THEN state_code := 5;
  END;
  :state_code := state_code;
  :region_index := CASE WHEN state_code = 3 THEN region_id ELSE 0 END;
  :shape_index := CASE WHEN state_code = 3 THEN shape_id ELSE 0 END;
END;`

// ReadOCIHostMetadata reports region and shape only from two complete approved
// scalar responses. Any error withholds metadata. On error, the caller should
// retire the physical lease since cancellation can interrupt Oracle cleanup.
func ReadOCIHostMetadata(ctx context.Context, executor OCIHostMetadataExecutor, request OCIHostMetadataRequest) (OCIHostMetadata, error) {
	if !request.Enabled {
		return OCIHostMetadata{State: OCIHostMetadataDisabled}, nil
	}
	major, recognized := oracleversion.LegacyFactMajor(request.OracleVersion)
	if !recognized || major < 12 {
		return OCIHostMetadata{State: OCIHostMetadataUnsupported}, nil
	}
	result := OCIHostMetadata{State: OCIHostMetadataUnavailable}
	if request.InstanceID < 1 || request.InstanceID > 2147483647 ||
		request.ContainerID < 0 || request.ContainerID > 2147483647 || request.Reference.Validate() != nil {
		return result, ErrOCIHostMetadataScope
	}
	value := reflect.ValueOf(executor)
	switch value.Kind() {
	case reflect.Invalid:
		return result, nil
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return result, nil
		}
	}

	bounded, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := bounded.Err(); err != nil {
		return result, err
	}

	var state, region, shape int64
	stmt := session.Statement{
		Reference: request.Reference, Text: OCIHostMetadataStatement(),
		Args: []any{
			request.InstanceID, request.ContainerID,
			strings.Join(ociHostRegions, "|"), strings.Join(ociHostShapes, "|"),
			sql.Out{Dest: &state}, sql.Out{Dest: &region}, sql.Out{Dest: &shape},
		},
	}
	_, err := executor.Exec(bounded, stmt, session.ExecOptions{})
	if stop := bounded.Err(); stop != nil {
		return result, stop
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return result, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return result, context.DeadlineExceeded
		}
		if projection.SourceAccessClass(err) == projection.ErrSourceInaccessible {
			result.State = OCIHostMetadataDenied
		}
		return result, ErrOCIHostMetadataRead
	}
	if state != 3 && (region != 0 || shape != 0) {
		return result, ErrOCIHostMetadataRead
	}
	switch state {
	case 1:
		return result, nil
	case 2:
		result.State = OCIHostMetadataDenied
		return result, nil
	case 3:
		if region < 1 || region > int64(len(ociHostRegions)) || shape < 1 || shape > int64(len(ociHostShapes)) {
			return result, ErrOCIHostMetadataRead
		}
		return OCIHostMetadata{
			State: OCIHostMetadataObserved, Region: OCIRegionID(ociHostRegions[region-1]), Shape: ociHostShapes[shape-1],
			InstanceID: request.InstanceID, ContainerID: request.ContainerID,
		}, nil
	case 4:
		return result, ErrOCIHostMetadataScope
	case 5:
		return result, ErrOCIHostMetadataCleanup
	default:
		return result, ErrOCIHostMetadataRead
	}
}
