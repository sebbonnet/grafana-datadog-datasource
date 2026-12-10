# Datasource Configuration

## Creating a Datadog Datasource

To use the Grafana Datadog datasource plugin, you need to create a datasource instance in Grafana with the correct settings.

### Web UI Setup

1. Go to **Connections > Data Sources** in Grafana
2. Click **Create data source**
3. Search for and select **Datadog**
4. Configure the following:

| Field | Value | Notes |
|-------|-------|-------|
| **Name** | Any name | e.g., "Datadog", "Datadog Prod" |
| **Site** | `datadoghq.com` or `datadoghq.eu` | Depends on your Datadog account region |
| **API Key** | Your Datadog API key | Available at https://app.datadoghq.com/account/settings#api |
| **App Key** | Your Datadog App key | Available at https://app.datadoghq.com/account/settings#api |
| **Log labels** | `Nested` (default) or `Flat` | How log metadata is named in log details and the table, see [Log labels](#log-labels) |

**Important:** Do NOT set a URL - leave it blank. This plugin uses backend-only communication.

### API Setup (Programmatic)

```bash
curl -X POST http://localhost:3000/api/datasources \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Datadog",
    "type": "wasilak-datadog-datasource",
    "access": "backend",
    "jsonData": {
      "site": "datadoghq.com"
    },
    "secureJsonData": {
      "apiKey": "YOUR_DATADOG_API_KEY",
      "appKey": "YOUR_DATADOG_APP_KEY"
    }
  }'
```

**Key Requirements:**
- `access` MUST be set to `"backend"` for this plugin
- Leave `url` field empty (don't include it)
- `jsonData.site` can be `datadoghq.com` (US) or `datadoghq.eu` (EU)
- `secureJsonData.apiKey` and `secureJsonData.appKey` must be valid Datadog credentials

### Getting Your Datadog Credentials

1. Log in to your Datadog account
2. Go to [Organization Settings > API Keys](https://app.datadoghq.com/organization/settings/api_keys)
3. Copy your **API Key** and **App Key**
4. Paste them into the Grafana datasource configuration

**For Logs Support:** Ensure your API key has the `logs_read_data` scope enabled:
1. In Datadog, go to [Organization Settings > API Keys](https://app.datadoghq.com/organization/settings/api_keys)
2. Click on your API key
3. Under "Scopes", ensure `logs_read_data` is checked
4. Save the changes

Without the `logs_read_data` scope, you'll only be able to query metrics.

### Log labels

**Nested** (the default) shows a log's tags and attributes as two nested objects, `tags` and `attributes`, in log details, and as fields named `tags.<key>` and `attributes.<path>`, such as `attributes.k8s.pod.name`.

**Flat** shows each tag and attribute once, as a label and a field of the same name, named as Datadog search names it:

| Datadog value | Label and field |
|---------------|-------|
| Reserved attribute | `service`, `source`, `host`, `env`, `version` |
| Tag `kube_namespace:observability-proof` | `kube_namespace` |
| Custom attribute `k8s.pod.name` | `@k8s.pod.name` |
| Other top-level field | its own name, e.g. `trace_id` |

With **Flat**, every value has its own row in log details and its own column in the table, and filtering on it adds a valid Datadog search term to the query, such as `@k8s.pod.name:checkout-7d9f`.

In the table view, Grafana makes a column from each label and from each field, so with **Flat** each tag and attribute appears twice, the second time with ` 1` added (`@container`, `@container 1`). Both are kept on purpose: log details and the common labels are built from labels, while data links and correlations need fields. Hide the repeated columns in the table's column selector.

Switching to **Flat** renames the fields: anything that refers to a field by name, such as a dashboard transformation or a correlation, must use the Flat name, for example `@otel.trace_id` rather than `attributes.otel.trace_id`.

To provision it, set `jsonData.labelsFormat` to `flat`:

```yaml
jsonData:
  site: datadoghq.eu
  labelsFormat: flat
```

### Testing the Connection

After creating the datasource, click **Save & Test** to verify:
- ✓ "Connected to Datadog" message appears
- ✓ Health check passes
- ✓ Autocomplete endpoints are accessible

### Troubleshooting

**Error: "Bad Gateway" or "502"**
- Ensure `access` is set to `"backend"`
- Ensure URL field is empty
- Check that API and App keys are valid

**Error: "Missing API key" or "Invalid credentials"**
- Verify API and App keys are correctly entered
- Check that keys haven't been rotated in Datadog
- Ensure you're using the correct Datadog site (US vs EU)

**Autocomplete not working**
- Verify the datasource health check passes
- Check browser console for API errors
- Ensure datasource UID is passed correctly to the query editor hook

## Architecture Note

This plugin uses a **backend-only architecture**:
- All API credentials are handled securely by the Grafana backend
- Frontend autocomplete suggestions are fetched via `GET /api/datasources/uid/{uid}/resources/autocomplete/*`
- No direct API calls from the browser
- All communication is proxied through the Go plugin backend
