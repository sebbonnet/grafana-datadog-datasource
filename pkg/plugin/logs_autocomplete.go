package plugin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
)

// logsFacetValuesLookback is how far back the logs query editor looks for the values
// it suggests.
const logsFacetValuesLookback = "now-24h"

// logsFacetValuesLimit is the most values the logs query editor suggests for one facet.
const logsFacetValuesLimit = 100

// fetchLogsFacetValues returns the values a logs facet (service, status, a tag such as
// kube_namespace, or an attribute such as @otel.trace_id) took over the last day, most
// frequent first. It asks Datadog's logs aggregate API to group every matching log line
// by the facet, so no value is missed because it is absent from a sample of lines.
// It never returns nil, so the editor always receives a JSON list.
func (d *Datasource) fetchLogsFacetValues(ctx context.Context, facet, apiKey, appKey, site string) ([]string, error) {
	ddCtx, cancel := logsAutocompleteContext(ctx, apiKey, appKey, site)
	defer cancel()

	api := datadogV2.NewLogsApi(datadog.NewAPIClient(datadog.NewConfiguration()))
	resp, r, err := api.AggregateLogs(ddCtx, logsFacetValuesRequest(facet))
	if err != nil {
		return []string{}, fmt.Errorf("failed to fetch values of %s: %w %s", facet, err, responseBody(r))
	}
	return logsFacetValues(resp, facet), nil
}

// logsAttributeSampleSize is how many of the latest log lines the editor reads to learn
// which attribute names exist. Datadog offers no list of attributes to a logs-read key.
// Reading them takes under a second, and the names are then reused (logsFacetNamesTTL).
const logsAttributeSampleSize = 1000

// logsFacetNamesTTL is how long the attribute names are reused: they rarely change.
const logsFacetNamesTTL = 5 * time.Minute

// logsReservedFacets are the facets every log line can be searched by.
var logsReservedFacets = []string{"host", "service", "source", "status"}

// fetchLogsFacetNames returns the names the logs query editor suggests: the reserved
// facets, then every attribute (as @name, nested ones joined with dots, such as
// @otel.trace_id) found in the latest log lines of the last day that match the query
// typed so far, sorted. The names then fit what is being searched, as in Datadog's log
// explorer, and a busy service cannot crowd out the others. If that query fails, being
// incomplete, or matches nothing, it reads the latest lines of all logs instead.
func (d *Datasource) fetchLogsFacetNames(ctx context.Context, query, apiKey, appKey, site string) ([]string, error) {
	names, err := d.listLogsFacetNames(ctx, query, apiKey, appKey, site)
	if query != "*" && (err != nil || len(names) == len(logsReservedFacets)) {
		return d.listLogsFacetNames(ctx, "*", apiKey, appKey, site)
	}
	return names, err
}

// listLogsFacetNames reads the attribute names of the latest lines matching query.
func (d *Datasource) listLogsFacetNames(ctx context.Context, query, apiKey, appKey, site string) ([]string, error) {
	ddCtx, cancel := logsAutocompleteContext(ctx, apiKey, appKey, site)
	defer cancel()

	body := datadogV2.LogsListRequest{
		Filter: &datadogV2.LogsQueryFilter{
			From:  datadog.PtrString(logsFacetValuesLookback),
			To:    datadog.PtrString("now"),
			Query: datadog.PtrString(query),
		},
		Page: &datadogV2.LogsListRequestPage{Limit: datadog.PtrInt32(logsAttributeSampleSize)},
		Sort: datadogV2.LOGSSORT_TIMESTAMP_DESCENDING.Ptr(),
	}
	api := datadogV2.NewLogsApi(datadog.NewAPIClient(datadog.NewConfiguration()))
	resp, r, err := api.ListLogs(ddCtx, *datadogV2.NewListLogsOptionalParameters().WithBody(body))
	if err != nil {
		return logsReservedFacets, fmt.Errorf("failed to fetch log attributes: %w %s", err, responseBody(r))
	}
	return logsFacetNames(resp), nil
}

// logsFieldsQuery is the query whose lines the editor learns attribute names from: the
// request's query parameter, or all logs.
func logsFieldsQuery(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		if q := strings.TrimSpace(u.Query().Get("query")); q != "" {
			return q
		}
	}
	return "*"
}

// logsFacetNames lists the reserved facets, then the sorted attribute names of the lines.
func logsFacetNames(resp datadogV2.LogsListResponse) []string {
	seen := map[string]bool{}
	for _, line := range resp.Data {
		if line.Attributes != nil {
			collectAttributeNames("@", line.Attributes.Attributes, seen)
		}
	}
	attributes := make([]string, 0, len(seen))
	for name := range seen {
		attributes = append(attributes, name)
	}
	sort.Strings(attributes)
	return append(append([]string{}, logsReservedFacets...), attributes...)
}

// collectAttributeNames adds the search name of every leaf attribute: nested objects are
// joined with dots, and a list counts as a leaf.
func collectAttributeNames(prefix string, attributes map[string]interface{}, names map[string]bool) {
	for key, value := range attributes {
		if nested, ok := value.(map[string]interface{}); ok && len(nested) > 0 {
			collectAttributeNames(prefix+key+".", nested, names)
			continue
		}
		names[prefix+key] = true
	}
}

// logsAutocompleteContext carries the Datadog site and keys, with the autocomplete timeout.
func logsAutocompleteContext(ctx context.Context, apiKey, appKey, site string) (context.Context, context.CancelFunc) {
	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	ddCtx := context.WithValue(fetchCtx, datadog.ContextServerVariables, map[string]string{"site": site})
	ddCtx = context.WithValue(ddCtx, datadog.ContextAPIKeys, map[string]datadog.APIKey{
		"apiKeyAuth": {Key: apiKey},
		"appKeyAuth": {Key: appKey},
	})
	return ddCtx, cancel
}

// responseBody is Datadog's error response, for the error message.
func responseBody(r *http.Response) string {
	if r == nil || r.Body == nil {
		return ""
	}
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return ""
	}
	return string(b)
}

// logsFacetValuesRequest builds the aggregate request: a count of the last day's log
// lines, grouped by the facet's values.
func logsFacetValuesRequest(facet string) datadogV2.LogsAggregateRequest {
	return datadogV2.LogsAggregateRequest{
		Compute: []datadogV2.LogsCompute{{Aggregation: datadogV2.LOGSAGGREGATIONFUNCTION_COUNT}},
		Filter: &datadogV2.LogsQueryFilter{
			From:  datadog.PtrString(logsFacetValuesLookback),
			To:    datadog.PtrString("now"),
			Query: datadog.PtrString("*"),
		},
		GroupBy: []datadogV2.LogsGroupBy{{
			Facet: facet,
			Limit: datadog.PtrInt64(logsFacetValuesLimit),
		}},
	}
}

// logsFacetValues lists the facet's values from the aggregate response, in Datadog's
// order (most frequent first), without blanks or repeats.
func logsFacetValues(resp datadogV2.LogsAggregateResponse, facet string) []string {
	values := []string{}
	if resp.Data == nil {
		return values
	}
	seen := map[string]bool{}
	for _, bucket := range resp.Data.Buckets {
		value := fmt.Sprint(bucket.By[facet])
		if bucket.By[facet] == nil || value == "" || seen[value] {
			continue
		}
		seen[value] = true
		values = append(values, value)
	}
	return values
}
