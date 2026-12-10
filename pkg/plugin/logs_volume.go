package plugin

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// logsVolumeStatusLimit is the most statuses the volume graph shows, one series each.
const logsVolumeStatusLimit = 10

// logsVolumeMaxBuckets is the most bars the volume graph shows across its time range.
// Explore can ask for one-second buckets over many minutes, which draws bars too thin to
// read; like Datadog's own log explorer, the plugin then uses coarser buckets.
const logsVolumeMaxBuckets = 120

// logsVolumeSteps are the bucket sizes the volume uses, smallest first.
var logsVolumeSteps = []time.Duration{
	time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second,
	time.Minute, 5 * time.Minute, 10 * time.Minute, 30 * time.Minute,
	time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// executeLogsVolumeQuery answers Explore's logs volume query. It asks Datadog's
// logs aggregate API to count every log line matching the query, per time bucket
// and status, so the graph covers the whole time range whatever the line limit.
// The aggregate API only needs the logs read permission the logs query already uses.
func (d *Datasource) executeLogsVolumeQuery(ctx context.Context, qm *QueryModel, q *backend.DataQuery, logsQuery string, timeRange backend.TimeRange) (data.Frames, error) {
	interval := logsVolumeInterval(q.Interval, timeRange)
	body := logsVolumeRequest(logsQuery, qm.Indexes, timeRange, interval)

	queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	api := datadogV2.NewLogsApi(datadog.NewAPIClient(datadog.NewConfiguration()))
	resp, r, err := api.AggregateLogs(queryCtx, body)
	if err != nil {
		httpStatus := 0
		responseBody := ""
		if r != nil {
			httpStatus = r.StatusCode
			if r.Body != nil {
				b, _ := io.ReadAll(r.Body)
				responseBody = string(b)
			}
		}
		return nil, fmt.Errorf("%s", d.parseDatadogError(err, httpStatus, responseBody))
	}

	return logsVolumeFrames(resp, q.RefID, interval), nil
}

// logsVolumeInterval is the bucket size the volume asks Datadog for and reports to
// Grafana: the smallest of logsVolumeSteps that is at least Grafana's interval and
// gives no more than logsVolumeMaxBuckets bars over the time range.
func logsVolumeInterval(requested time.Duration, timeRange backend.TimeRange) time.Duration {
	minimum := timeRange.To.Sub(timeRange.From) / logsVolumeMaxBuckets
	if requested > minimum {
		minimum = requested
	}
	for _, step := range logsVolumeSteps {
		if step >= minimum {
			return step
		}
	}
	return logsVolumeSteps[len(logsVolumeSteps)-1]
}

// logsVolumeRequest builds the aggregate request: a count of the query's log lines
// per interval, grouped by status.
func logsVolumeRequest(logsQuery string, indexes []string, timeRange backend.TimeRange, interval time.Duration) datadogV2.LogsAggregateRequest {
	compute := datadogV2.LogsCompute{
		Aggregation: datadogV2.LOGSAGGREGATIONFUNCTION_COUNT,
		Type:        datadogV2.LOGSCOMPUTETYPE_TIMESERIES.Ptr(),
	}
	if interval > 0 {
		compute.Interval = datadog.PtrString(fmt.Sprintf("%dms", interval.Milliseconds()))
	}

	search := logsQuery
	if search == "" {
		search = "*"
	}

	return datadogV2.LogsAggregateRequest{
		Compute: []datadogV2.LogsCompute{compute},
		Filter: &datadogV2.LogsQueryFilter{
			From:    datadog.PtrString(fmt.Sprintf("%d", timeRange.From.UnixMilli())),
			To:      datadog.PtrString(fmt.Sprintf("%d", timeRange.To.UnixMilli())),
			Query:   &search,
			Indexes: indexes,
		},
		GroupBy: []datadogV2.LogsGroupBy{{
			Facet: "status",
			Limit: datadog.PtrInt64(logsVolumeStatusLimit),
		}},
	}
}

// logsVolumeFrames turns the aggregate response into one time series per status.
// Each value field is labelled "level" with the status, which is how Explore
// names and colours the volume series (as with Loki's "sum by (level)").
// The time field carries the bucket size, which Grafana uses to size the bars: without
// it a lone bar is drawn far wider than its bucket. With no matching logs it returns a
// single empty series.
func logsVolumeFrames(resp datadogV2.LogsAggregateResponse, refID string, interval time.Duration) data.Frames {
	refID = logsVolumeRefID(refID)
	frames := data.Frames{}

	if resp.Data != nil {
		for _, bucket := range resp.Data.Buckets {
			level := "unknown"
			if status, ok := bucket.By["status"].(string); ok && status != "" {
				level = status
			}

			var times []time.Time
			var counts []float64
			for _, value := range bucket.Computes {
				if value.LogsAggregateBucketValueTimeseries == nil {
					continue
				}
				for _, point := range value.LogsAggregateBucketValueTimeseries.Items {
					if point.Time == nil || point.Value == nil {
						continue
					}
					t, err := time.Parse(time.RFC3339Nano, *point.Time)
					if err != nil {
						continue
					}
					times = append(times, t)
					counts = append(counts, *point.Value)
				}
			}
			frames = append(frames, logsVolumeFrame(refID, level, times, counts, interval))
		}
	}

	if len(frames) == 0 {
		return data.Frames{logsVolumeFrame(refID, "logs", []time.Time{}, []float64{}, interval)}
	}

	sort.SliceStable(frames, func(i, j int) bool {
		return frames[i].Fields[1].Labels["level"] < frames[j].Fields[1].Labels["level"]
	})
	return frames
}

// logsVolumeFrame builds one volume series, sorted by time.
func logsVolumeFrame(refID, level string, times []time.Time, counts []float64, interval time.Duration) *data.Frame {
	order := make([]int, len(times))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return times[order[a]].Before(times[order[b]]) })
	sortedTimes := make([]time.Time, len(times))
	sortedCounts := make([]float64, len(counts))
	for i, o := range order {
		sortedTimes[i] = times[o]
		sortedCounts[i] = counts[o]
	}

	timeField := data.NewField(data.TimeSeriesTimeFieldName, nil, sortedTimes)
	if interval > 0 {
		timeField.Config = &data.FieldConfig{Interval: float64(interval.Milliseconds())}
	}
	frame := data.NewFrame("",
		timeField,
		data.NewField(data.TimeSeriesValueFieldName, data.Labels{"level": level}, sortedCounts),
	)
	frame.RefID = refID
	frame.Meta = &data.FrameMeta{Type: data.FrameTypeTimeSeriesMulti}
	return frame
}

// logsVolumeRefID names a volume frame after the query it counts. Explore already
// sends the volume query as "log-volume-<refId>" and strips that prefix once to find
// the logs query, so the prefix is only added when it is missing.
func logsVolumeRefID(refID string) string {
	if strings.HasPrefix(refID, "log-volume-") {
		return refID
	}
	return "log-volume-" + refID
}
