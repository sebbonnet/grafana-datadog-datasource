package plugin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// datadogLogEvent is shaped like one entry of a Datadog logs search response for a
// Kubernetes application log sent over OTLP.
func datadogLogEvent() map[string]interface{} {
	return map[string]interface{}{
		"id": "AZ1",
		"attributes": map[string]interface{}{
			"timestamp": "2026-12-09T14:54:35.396Z",
			"message":   "Checkout completed",
			"status":    "info",
			"service":   "java-checkout",
			"tags": []interface{}{
				"env:k3d-proof",
				"kube_namespace:observability-proof",
				"service:java-checkout",
				"source:otlp_log_ingestion",
			},
			"attributes": map[string]interface{}{
				"k8s": map[string]interface{}{
					"pod": map[string]interface{}{"name": "java-checkout-85dcd9fd8b-brxk8"},
				},
				"otel":        map[string]interface{}{"trace_id": "60f359a38a6c6f3da9478a0d12032109"},
				"level_value": float64(20000),
			},
			"trace_id": "12197869904497680649",
		},
	}
}

// labelsOf returns the labels Grafana receives for datadogLogEvent in the logs frame.
func labelsOf(t *testing.T, format string) map[string]interface{} {
	t.Helper()
	parser := NewLogsResponseParser(&Datasource{JSONData: &MyDataSourceOptions{LabelsFormat: format}})

	entries, err := parser.convertDataArrayToLogEntries([]map[string]interface{}{datadogLogEvent()})

	require.NoError(t, err)
	frames := parser.createLogsDataFrames(entries, "A", "service:java-checkout")
	require.Len(t, frames, 1)
	labelsField, _ := frames[0].FieldByName("labels")
	require.NotNil(t, labelsField)
	require.Equal(t, 1, labelsField.Len())
	var labels map[string]interface{}
	require.NoError(t, json.Unmarshal(labelsField.At(0).(json.RawMessage), &labels))
	return labels
}

func TestFlatLabelsNameEachValueAsDatadogSearchDoes(t *testing.T) {
	labels := labelsOf(t, LabelsFormatFlat)

	assert.Equal(t, map[string]interface{}{
		"service":        "java-checkout",
		"env":            "k3d-proof",
		"kube_namespace": "observability-proof",
		"source":         "otlp_log_ingestion",
		"@k8s.pod.name":  "java-checkout-85dcd9fd8b-brxk8",
		"@otel.trace_id": "60f359a38a6c6f3da9478a0d12032109",
		"@level_value":   "20000",
		"trace_id":       "12197869904497680649",
	}, labels)
}

func TestLabelsStayNestedUnlessFlatIsChosen(t *testing.T) {
	for _, format := range []string{"", LabelsFormatNested} {
		labels := labelsOf(t, format)

		assert.Equal(t, "java-checkout", labels["service"], "format %q", format)
		assert.IsType(t, map[string]interface{}{}, labels["tags"], "format %q", format)
		assert.IsType(t, map[string]interface{}{}, labels["attributes"], "format %q", format)
		assert.NotContains(t, labels, "@k8s.pod.name", "format %q", format)
	}
}

// fieldsOf returns the value of each field Grafana receives for datadogLogEvent in the
// logs frame, apart from the standard logs fields.
func fieldsOf(t *testing.T, format string) map[string]interface{} {
	t.Helper()
	parser := NewLogsResponseParser(&Datasource{JSONData: &MyDataSourceOptions{LabelsFormat: format}})

	entries, err := parser.convertDataArrayToLogEntries([]map[string]interface{}{datadogLogEvent()})

	require.NoError(t, err)
	frames := parser.createLogsDataFrames(entries, "A", "service:java-checkout")
	require.Len(t, frames, 1)
	fields := map[string]interface{}{}
	for _, field := range frames[0].Fields {
		switch field.Name {
		case "timestamp", "body", "severity", "id", "labels":
			continue
		}
		value := field.At(0)
		if s, ok := value.(*string); ok && s != nil {
			value = *s
		}
		fields[field.Name] = value
	}
	return fields
}

func TestFlatFieldsAreNamedLikeFlatLabels(t *testing.T) {
	// Given a data source set to Flat
	// When Grafana receives a log line
	fields := fieldsOf(t, LabelsFormatFlat)
	labels := labelsOf(t, LabelsFormatFlat)

	// Then each value is a field named as Datadog search names it, the same as its label,
	// so the table's columns and the Tempo link use names like @otel.trace_id
	assert.Equal(t, "60f359a38a6c6f3da9478a0d12032109", fields["@otel.trace_id"])
	assert.Equal(t, "observability-proof", fields["kube_namespace"])
	for name, value := range labels {
		assert.Equal(t, value, fields[name], "field %q", name)
	}

	// And there are no attributes. or tags. fields repeating the same values
	for name := range fields {
		assert.NotRegexp(t, `^(attributes|tags)\.`, name)
	}
}

func TestFieldsKeepTheirNamesUnlessFlatIsChosen(t *testing.T) {
	for _, format := range []string{"", LabelsFormatNested} {
		// Given a data source left at Nested
		// When Grafana receives a log line
		fields := fieldsOf(t, format)

		// Then the fields keep the names dashboards and links may already use
		assert.Equal(t, "60f359a38a6c6f3da9478a0d12032109", fields["attributes.otel.trace_id"], "format %q", format)
		assert.Equal(t, "observability-proof", fields["tags.kube_namespace"], "format %q", format)
		assert.NotContains(t, fields, "@otel.trace_id", "format %q", format)
	}
}
