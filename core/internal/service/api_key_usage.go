package service

import (
	"context"
	"time"

	"aimemory/internal/app"
)

type APIKeyUsageQuery struct {
	From   *time.Time
	To     *time.Time
	Bucket string
}

const apiKeyUsageCTE = `WITH usage_by_run AS (
	SELECT run_id,
		SUM(input_tokens) AS input_tokens,
		SUM(output_tokens) AS output_tokens,
		SUM(reasoning_tokens) AS reasoning_tokens,
		SUM(cached_tokens) AS cached_tokens,
		SUM(COALESCE(CAST(json_extract(raw_payload, '$.cache_creation_input_tokens') AS INTEGER), 0)) AS cache_creation_tokens,
		SUM(total_tokens) AS total_tokens
	FROM usage_records
	GROUP BY run_id
) `

const apiKeyUsageCallTypeSQL = `CASE
	WHEN COALESCE(r.protocol, '') = 'openai_compatible' THEN 'chat_completions'
	WHEN COALESCE(r.protocol, '') LIKE '%chat_completions' THEN 'chat_completions'
	WHEN COALESCE(r.protocol, '') LIKE '%responses' THEN 'responses'
	WHEN COALESCE(r.protocol, '') = '' THEN 'other'
	ELSE r.protocol
END`

const apiKeyUsageTokenSums = `COALESCE(SUM(COALESCE(u.input_tokens, r.input_tokens, 0)), 0) AS input_tokens,
	COALESCE(SUM(COALESCE(u.output_tokens, r.output_tokens, 0)), 0) AS output_tokens,
	COALESCE(SUM(COALESCE(u.reasoning_tokens, r.reasoning_tokens, 0)), 0) AS reasoning_tokens,
	COALESCE(SUM(COALESCE(u.cached_tokens, r.cached_tokens, 0)), 0) AS cached_tokens,
	COALESCE(SUM(CASE WHEN r.protocol = 'anthropic_messages'
		THEN COALESCE(u.input_tokens, r.input_tokens, 0) + COALESCE(u.cached_tokens, r.cached_tokens, 0) + COALESCE(u.cache_creation_tokens, 0)
		ELSE COALESCE(u.input_tokens, r.input_tokens, 0)
	END), 0) AS total_input_tokens,
	COALESCE(SUM(COALESCE(u.total_tokens, r.total_tokens, COALESCE(u.input_tokens, r.input_tokens, 0) + COALESCE(u.output_tokens, r.output_tokens, 0))), 0) AS total_tokens`

func apiKeyUsageWhere(keyID string, query APIKeyUsageQuery) (string, []any) {
	where := `json_extract(c.metadata, '$.origin') = 'model_proxy'
		AND json_extract(c.metadata, '$.api_key_id') = ?`
	args := []any{keyID}
	if query.From != nil {
		where += ` AND julianday(r.created_at) >= julianday(?)`
		args = append(args, app.Timestamp(*query.From))
	}
	if query.To != nil {
		where += ` AND julianday(r.created_at) <= julianday(?)`
		args = append(args, app.Timestamp(*query.To))
	}
	return where, args
}

// APIKeyUsage returns the token and call dashboard for one model-proxy API key.
// Deleted conversations are included because their usage still represents real
// model calls; the range filter and time buckets use local time.
func (s *Service) APIKeyUsage(ctx context.Context, keyID string, query APIKeyUsageQuery) (*app.APIKeyUsageDetail, error) {
	key, err := s.GetAPIKey(ctx, keyID)
	if err != nil {
		return nil, err
	}
	bucket := query.Bucket
	if bucket != "hour" {
		bucket = "day"
	}
	where, args := apiKeyUsageWhere(keyID, query)
	detail := &app.APIKeyUsageDetail{
		Key: key,
		Range: app.APIKeyUsageRange{
			Bucket: bucket,
		},
		Summary:    app.APIKeyUsageSummary{},
		Series:     []app.APIKeyUsagePoint{},
		ByType:     []app.APIKeyUsageType{},
		ByModel:    []app.APIKeyUsageModel{},
		RecentRuns: []app.APIKeyUsageRun{},
	}
	if query.From != nil {
		value := app.Timestamp(*query.From)
		detail.Range.From = &value
	}
	if query.To != nil {
		value := app.Timestamp(*query.To)
		detail.Range.To = &value
	}

	summaryQuery := apiKeyUsageCTE + `
		SELECT
			COUNT(DISTINCT c.id) AS conversation_count,
			COUNT(DISTINCT r.id) AS run_count,
			COALESCE(SUM(CASE WHEN r.status = 'completed' THEN 1 ELSE 0 END), 0) AS completed_runs,
			COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed_runs,
			COALESCE(SUM(CASE WHEN r.status NOT IN ('completed', 'failed') THEN 1 ELSE 0 END), 0) AS pending_runs,
			` + apiKeyUsageTokenSums + `,
			COALESCE(AVG(r.latency_ms), 0) AS avg_latency_ms,
			MIN(r.created_at) AS first_call_at,
			MAX(r.created_at) AS last_call_at
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		WHERE ` + where
	if err := s.DB().GetContext(ctx, &detail.Summary, summaryQuery, args...); err != nil {
		return nil, err
	}
	if detail.Summary.RunCount > 0 {
		detail.Summary.AvgTokensPerRun = float64(detail.Summary.TotalTokens) / float64(detail.Summary.RunCount)
	}
	detail.Summary.CacheHitRate = cacheHitRate(detail.Summary.CachedTokens, detail.Summary.TotalInputTokens)

	seriesRows := []app.APIKeyUsagePoint{}
	seriesArgs := append([]any{}, args...)
	seriesQuery := apiKeyUsageCTE + `
		SELECT
			strftime(?, r.created_at, 'localtime') AS bucket,
			COUNT(DISTINCT r.id) AS runs,
			COALESCE(SUM(CASE WHEN r.status = 'completed' THEN 1 ELSE 0 END), 0) AS completed,
			COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
			COALESCE(SUM(CASE WHEN r.status NOT IN ('completed', 'failed') THEN 1 ELSE 0 END), 0) AS pending,
			` + apiKeyUsageTokenSums + `
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		WHERE ` + where + `
		GROUP BY bucket
		ORDER BY bucket`
	seriesArgs = append([]any{usageBucketFormat(bucket)}, seriesArgs...)
	if err := s.DB().SelectContext(ctx, &seriesRows, seriesQuery, seriesArgs...); err != nil {
		return nil, err
	}
	detail.Series = fillAPIKeyUsageSeries(seriesRows, detail.Summary, query, bucket)
	for i := range detail.Series {
		detail.Series[i].CacheHitRate = cacheHitRate(detail.Series[i].CachedTokens, detail.Series[i].TotalInputTokens)
	}

	typeQuery := apiKeyUsageCTE + `
		SELECT
			` + apiKeyUsageCallTypeSQL + ` AS call_type,
			COUNT(DISTINCT r.id) AS runs,
			COALESCE(SUM(CASE WHEN r.status = 'completed' THEN 1 ELSE 0 END), 0) AS completed,
			COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
			COALESCE(SUM(CASE WHEN r.status NOT IN ('completed', 'failed') THEN 1 ELSE 0 END), 0) AS pending,
			` + apiKeyUsageTokenSums + `,
			COALESCE(AVG(r.latency_ms), 0) AS avg_latency_ms
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		WHERE ` + where + `
		GROUP BY call_type
		ORDER BY total_tokens DESC, runs DESC`
	if err := s.DB().SelectContext(ctx, &detail.ByType, typeQuery, args...); err != nil {
		return nil, err
	}
	for i := range detail.ByType {
		detail.ByType[i].CacheHitRate = cacheHitRate(detail.ByType[i].CachedTokens, detail.ByType[i].TotalInputTokens)
	}

	modelQuery := apiKeyUsageCTE + `
		SELECT
			COALESCE(r.model_id, '') AS model_id,
			COALESCE(MAX(m.display_name), MAX(m.model_name), MAX(json_extract(r.metadata, '$.model_name')), '') AS model_name,
			COALESCE(r.provider_id, '') AS provider_id,
			COALESCE(MAX(p.name), '') AS provider_name,
			COUNT(DISTINCT r.id) AS runs,
			COALESCE(SUM(CASE WHEN r.status = 'completed' THEN 1 ELSE 0 END), 0) AS completed,
			COALESCE(SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
			COALESCE(SUM(CASE WHEN r.status NOT IN ('completed', 'failed') THEN 1 ELSE 0 END), 0) AS pending,
			` + apiKeyUsageTokenSums + `,
			COALESCE(AVG(r.latency_ms), 0) AS avg_latency_ms
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		LEFT JOIN model_catalog m ON m.id = r.model_id
		LEFT JOIN model_providers p ON p.id = r.provider_id
		WHERE ` + where + `
		GROUP BY r.model_id, r.provider_id
		ORDER BY total_tokens DESC, runs DESC`
	if err := s.DB().SelectContext(ctx, &detail.ByModel, modelQuery, args...); err != nil {
		return nil, err
	}
	for i := range detail.ByModel {
		detail.ByModel[i].CacheHitRate = cacheHitRate(detail.ByModel[i].CachedTokens, detail.ByModel[i].TotalInputTokens)
	}

	recentQuery := apiKeyUsageCTE + `
		SELECT
			r.id,
			COALESCE(r.conversation_id, '') AS conversation_id,
			COALESCE(c.title, '') AS conversation_title,
			r.created_at,
			COALESCE(r.protocol, '') AS protocol,
			` + apiKeyUsageCallTypeSQL + ` AS call_type,
			COALESCE(r.model_id, '') AS model_id,
			COALESCE(m.display_name, m.model_name, json_extract(r.metadata, '$.model_name'), '') AS model_name,
			COALESCE(r.provider_id, '') AS provider_id,
			COALESCE(p.name, '') AS provider_name,
			r.status,
			COALESCE(u.input_tokens, r.input_tokens, 0) AS input_tokens,
			COALESCE(u.output_tokens, r.output_tokens, 0) AS output_tokens,
			COALESCE(u.reasoning_tokens, r.reasoning_tokens, 0) AS reasoning_tokens,
			COALESCE(u.cached_tokens, r.cached_tokens, 0) AS cached_tokens,
			COALESCE(u.total_tokens, r.total_tokens, COALESCE(u.input_tokens, r.input_tokens, 0) + COALESCE(u.output_tokens, r.output_tokens, 0)) AS total_tokens,
			r.latency_ms,
			r.finish_reason,
			r.error
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		LEFT JOIN model_catalog m ON m.id = r.model_id
		LEFT JOIN model_providers p ON p.id = r.provider_id
		WHERE ` + where + `
		ORDER BY r.created_at DESC
		LIMIT 20`
	if err := s.DB().SelectContext(ctx, &detail.RecentRuns, recentQuery, args...); err != nil {
		return nil, err
	}
	return detail, nil
}

func usageBucketFormat(bucket string) string {
	if bucket == "hour" {
		return "%Y-%m-%dT%H:00"
	}
	return "%Y-%m-%d"
}

func cacheHitRate(cachedTokens, totalInputTokens int64) *float64 {
	if totalInputTokens <= 0 {
		return nil
	}
	rate := float64(cachedTokens) / float64(totalInputTokens) * 100
	return &rate
}

func usageBucketLabelFormat(bucket string) string {
	if bucket == "hour" {
		return "2006-01-02T15:00"
	}
	return "2006-01-02"
}

func parseUsageTimestamp(value *string) (time.Time, bool) {
	if value == nil || *value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func usageBucketStart(t time.Time, bucket string) time.Time {
	local := t.In(time.Local)
	if bucket == "hour" {
		return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, local.Location())
	}
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
}

func fillAPIKeyUsageSeries(rows []app.APIKeyUsagePoint, summary app.APIKeyUsageSummary, query APIKeyUsageQuery, bucket string) []app.APIKeyUsagePoint {
	if len(rows) == 0 && query.From == nil && query.To == nil {
		return []app.APIKeyUsagePoint{}
	}
	var start, end time.Time
	hasStart, hasEnd := false, false
	if query.From != nil {
		start = usageBucketStart(*query.From, bucket)
		hasStart = true
	} else if first, ok := parseUsageTimestamp(summary.FirstCallAt); ok {
		start = usageBucketStart(first, bucket)
		hasStart = true
	}
	if query.To != nil {
		end = usageBucketStart(*query.To, bucket)
		hasEnd = true
	} else if last, ok := parseUsageTimestamp(summary.LastCallAt); ok {
		end = usageBucketStart(last, bucket)
		hasEnd = true
	}
	if !hasStart && !hasEnd {
		return []app.APIKeyUsagePoint{}
	}
	if !hasStart {
		start = end
	}
	if !hasEnd {
		end = start
	}
	if end.Before(start) {
		return []app.APIKeyUsagePoint{}
	}

	byBucket := make(map[string]app.APIKeyUsagePoint, len(rows))
	for _, row := range rows {
		byBucket[row.Bucket] = row
	}
	format := usageBucketLabelFormat(bucket)
	out := []app.APIKeyUsagePoint{}
	for current := start; !current.After(end); {
		key := current.Format(format)
		point, ok := byBucket[key]
		if !ok {
			point = app.APIKeyUsagePoint{Bucket: key}
		}
		out = append(out, point)
		if bucket == "hour" {
			current = current.Add(time.Hour)
		} else {
			current = current.AddDate(0, 0, 1)
		}
	}
	return out
}
